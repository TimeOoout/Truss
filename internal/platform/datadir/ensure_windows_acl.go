//go:build windows

// 本文件（ensure_windows_acl.go）：Windows dataDir ACL / 完整性标签自保（010/012）。
//
// 关键约束（实测）：
//   - 低权限/DSH 沙箱令牌创建目录时，新目录会继承工作区的 Everyone DENY DC；而该令牌没有
//     WRITE_DAC，事后无法修旧目录。因此新建 dataDir 必须在 CreateDirectory 时带保护 SD。
//   - DSH 使用 restricted token；保护 DACL 除当前用户、SYSTEM、Administrators 外，还必须包含
//     当前令牌的登录 SID 与 restricted capability SID，否则后续连 DSH 自己都写不进（或删不掉）。
//   - 完整性标签用 SDDL 的 S:(ML;OICI;NW;;;LW)，让 Low 完整性宿主也能写；Medium 进程仍可写
//     Low 对象。
//   - 已存在 dataDir 做只读 ACL 审计（保护 DACL、无拒绝 ACE、必要主体有完整权限、Low 标签），
//     仅在需要时递归修复；修复范围严格限制在 dataDir 树内，跳过 node_modules/.venv 等外部大目录。
//
// truss: v2.7.4-alpha

package datadir

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// labelAceType 是 SYSTEM_MANDATORY_LABEL_ACE_TYPE。
	labelAceType = 0x11
	// fileAllAccess 是 FILE_ALL_ACCESS（STANDARD_RIGHTS_REQUIRED | SYNCHRONIZE | 0x1FF）。
	fileAllAccess = 0x001F01FF
)

// repairSkipDirs 是递归修复时跳过的大型/外部依赖目录（它们不是 Truss 自己的状态目录，
// 父目录修好后新内容仍可正常继承；遍历它们只会拖慢启动）。
var repairSkipDirs = map[string]bool{
	"node_modules": true,
	".pnpm":        true,
	".venv":        true,
	"__pycache__":  true,
	".git":         true,
	// 工具链/构建临时目录体积大且父目录保护后会继承干净 ACL，跳过递归修复。
	".toolchain": true,
	".temp":      true,
}

// ensureWindowsACL 创建带保护 SD 的 dataDir，或审计/修复已存在的 dataDir。
// 创建成功或已有目录无需修复时 repaired=false；只有真正重写了已有目录权限才为 true。
func ensureWindowsACL(dataDir string) (bool, error) {
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return false, fmt.Errorf("解析数据目录失败: %w", err)
	}
	if isVolumeRoot(abs) {
		return false, fmt.Errorf("拒绝把文件系统根目录当数据目录修改 ACL: %s", abs)
	}
	if err := rejectUnsafeDataDir(abs); err != nil {
		return false, err
	}
	info, lerr := os.Lstat(abs)
	if lerr == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			// 不跟随符号链接/junction 去改目标 ACL；交给后续 probe 判断可用性。
			return false, nil
		}
		if !info.IsDir() {
			return false, fmt.Errorf("数据目录路径不是目录: %s", abs)
		}
		repaired, issue, aerr := auditAndRepair(abs)
		if aerr == nil {
			return repaired, nil
		}
		// 拒绝 ACE 会实际挡住删除/移动（012）；当前令牌修不了时必须清晰报错，
		// 不能因为 probe 碰巧通过就静默继续。其余问题（未保护/缺标签）在目录仍可用时
		// 允许 best-effort 回退，避免普通用户自建目录被误判为不可用。
		if issue.hard || probe(abs) != nil {
			return repaired, aerr
		}
		return false, nil
	}
	if !errors.Is(lerr, os.ErrNotExist) {
		return false, fmt.Errorf("检查数据目录失败: %w", lerr)
	}
	if parent := filepath.Dir(abs); parent != abs {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return false, fmt.Errorf("创建数据目录的父目录失败: %w", err)
		}
	}
	sd, err := buildDataDirSD(abs)
	if err != nil {
		return false, fmt.Errorf("构造数据目录权限描述失败: %w", err)
	}
	if err := createProtectedDir(abs, sd); err != nil {
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			repaired, issue, aerr := auditAndRepair(abs)
			if aerr == nil {
				return repaired, nil
			}
			if issue.hard || probe(abs) != nil {
				return repaired, aerr
			}
			return false, nil
		}
		return false, fmt.Errorf("创建带保护权限的数据目录失败: %w", err)
	}
	return false, nil
}

func isVolumeRoot(abs string) bool {
	clean := filepath.Clean(abs)
	return clean == string(filepath.Separator) || filepath.Dir(clean) == clean
}

// rejectUnsafeDataDir 防止把 exe 安装目录、项目根或工作区根误当 dataDir 重写 ACL。
func rejectUnsafeDataDir(abs string) error {
	if exe, err := os.Executable(); err == nil {
		if exeDir, derr := filepath.Abs(filepath.Dir(exe)); derr == nil && strings.EqualFold(filepath.Clean(exeDir), filepath.Clean(abs)) {
			return fmt.Errorf("拒绝修改 exe 所在目录的 ACL（dataDir=%s）；请使用 exe 同级的 .truss 或独立数据目录", abs)
		}
	}
	for _, marker := range []string{"truss.project", ".git", "project.json"} {
		if _, err := os.Stat(filepath.Join(abs, marker)); err == nil {
			return fmt.Errorf("数据目录 %s 下存在 %s，看起来是项目/工作区根；拒绝修改其 ACL，请改用独立数据目录", abs, marker)
		}
	}
	return nil
}

// auditIssue 描述一次 ACL 审计发现的问题；hard 表示必须修复（如拒绝 ACE）。
type auditIssue struct {
	why  string
	hard bool
}

// auditAndRepair 审计 dataDir 与已知状态子目录；需要时递归修复整棵树。
func auditAndRepair(abs string) (bool, auditIssue, error) {
	issue, err := auditWindowsDataDir(abs)
	if err != nil {
		return false, auditIssue{}, err
	}
	if issue.why == "" {
		return false, auditIssue{}, nil
	}
	if err := repairWindowsTree(abs); err != nil {
		return false, issue, fmt.Errorf("数据目录权限审计未通过（%s），且修复失败: %w", issue.why, err)
	}
	return true, auditIssue{}, nil
}

// auditWindowsDataDir 只读检查根与 Truss 已知状态子目录。
func auditWindowsDataDir(abs string) (auditIssue, error) {
	required, err := requiredDataDirSIDs(abs)
	if err != nil {
		return auditIssue{}, fmt.Errorf("读取当前令牌主体失败: %w", err)
	}
	paths := []string{abs}
	for _, name := range []string{"projects", ".log", ".plugin", ".data", "runs", "dsh-hooks"} {
		p := filepath.Join(abs, name)
		if st, serr := os.Lstat(p); serr == nil && st.IsDir() && st.Mode()&os.ModeSymlink == 0 {
			paths = append(paths, p)
		}
	}
	for _, p := range paths {
		issue, aerr := auditOneDir(p, required)
		if aerr != nil {
			return auditIssue{}, fmt.Errorf("检查 %s 的 ACL 失败: %w", p, aerr)
		}
		if issue.why != "" {
			return issue, nil
		}
	}
	return auditIssue{}, nil
}

// auditOneDir 检查单个目录：保护 DACL、无拒绝 ACE、必要主体有完整权限、Low 标签。
func auditOneDir(path string, required []*windows.SID) (auditIssue, error) {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.LABEL_SECURITY_INFORMATION)
	if err != nil {
		return auditIssue{}, err
	}
	control, _, err := sd.Control()
	if err != nil {
		return auditIssue{}, err
	}
	var reasons []string
	hard := false
	addReason := func(s string, mustFix bool) {
		reasons = append(reasons, s)
		hard = hard || mustFix
	}
	if control&windows.SE_DACL_PROTECTED == 0 {
		addReason("DACL 未保护（继承 ACL 仍生效）", false)
	}
	dacl, _, derr := sd.DACL()
	if derr != nil {
		addReason("无法读取 DACL", false)
	} else {
		allowed := map[string]bool{}
		for i := 0; i < int(dacl.AceCount); i++ {
			var ace *windows.ACCESS_ALLOWED_ACE
			if err := windows.GetAce(dacl, uint32(i), &ace); err != nil {
				return auditIssue{}, err
			}
			switch ace.Header.AceType {
			case windows.ACCESS_DENIED_ACE_TYPE:
				addReason("DACL 包含拒绝 ACE", true)
			case windows.ACCESS_ALLOWED_ACE_TYPE:
				sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
				if hasFullAccess(ace.Mask) {
					allowed[sid.String()] = true
				}
			}
		}
		for _, want := range required {
			if !allowed[want.String()] {
				addReason("DACL 缺少完整权限: "+want.String(), false)
			}
		}
	}
	if !hasLowLabel(sd) {
		addReason("缺少 Low 完整性标签", false)
	}
	if len(reasons) == 0 {
		return auditIssue{}, nil
	}
	return auditIssue{why: strings.Join(reasons, "; "), hard: hard}, nil
}

func hasFullAccess(mask windows.ACCESS_MASK) bool {
	return mask&windows.GENERIC_ALL != 0 || mask&fileAllAccess == fileAllAccess
}

func hasLowLabel(sd *windows.SECURITY_DESCRIPTOR) bool {
	low, err := windows.CreateWellKnownSid(windows.WinLowLabelSid)
	if err != nil {
		return false
	}
	sacl, _, err := sd.SACL()
	if err != nil || sacl == nil {
		return false
	}
	for i := 0; i < int(sacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(sacl, uint32(i), &ace); err != nil {
			continue
		}
		if ace.Header.AceType != labelAceType {
			continue
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if sid.Equals(low) {
			return true
		}
	}
	return false
}

// requiredDataDirSIDs 返回保护 DACL 所需主体：当前用户（首位）、登录 SID、SYSTEM、
// Administrators、当前 restricted token 的 capability SID，以及父目录/现有 dataDir
// 上已经存在的 capability SID（Everyone 不加入）。
func requiredDataDirSIDs(path string) ([]*windows.SID, error) {
	tok := windows.GetCurrentProcessToken()
	user, err := tok.GetTokenUser()
	if err != nil {
		return nil, err
	}
	if user.User.Sid == nil {
		return nil, errors.New("当前令牌没有用户 SID")
	}
	seen := map[string]bool{}
	out := make([]*windows.SID, 0, 8)
	add := func(sid *windows.SID) {
		if sid == nil || sid.IsWellKnown(windows.WinWorldSid) {
			return
		}
		key := sid.String()
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, sid)
	}
	userCopy, err := user.User.Sid.Copy()
	if err != nil {
		return nil, err
	}
	add(userCopy)
	extras := make([]*windows.SID, 0, 8)
	if groups, gerr := tok.GetTokenGroups(); gerr == nil {
		for _, g := range groups.AllGroups() {
			if g.Sid != nil && g.Attributes&windows.SE_GROUP_LOGON_ID != 0 {
				if c, cerr := g.Sid.Copy(); cerr == nil {
					extras = append(extras, c)
				}
			}
		}
	}
	if s, serr := windows.CreateWellKnownSid(windows.WinLocalSystemSid); serr == nil {
		extras = append(extras, s)
	}
	if s, serr := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid); serr == nil {
		extras = append(extras, s)
	}
	restricted, rerr := restrictedTokenSIDs(tok)
	if rerr != nil {
		return nil, rerr
	}
	extras = append(extras, restricted...)
	// 普通终端创建/修复 dataDir 时保留父目录或现有 dataDir 上的 sandbox capability SID，
	// 否则之后 DSH 受限令牌可能失去访问权限。
	for _, dir := range []string{path, filepath.Dir(path)} {
		extras = append(extras, capabilitySIDsFromDir(dir)...)
	}
	sort.SliceStable(extras, func(i, j int) bool { return extras[i].String() < extras[j].String() })
	for _, s := range extras {
		add(s)
	}
	return out, nil
}

// capabilitySIDsFromDir 读取目录 DACL 中的 allow ACE，收集 capability SID
// （S-1-4-* / S-1-15-3-*）。读取失败时静默返回 nil（父目录可能不存在/无读权限）。
func capabilitySIDsFromDir(dir string) []*windows.SID {
	if strings.TrimSpace(dir) == "" {
		return nil
	}
	sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return nil
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return nil
	}
	var out []*windows.SID
	for i := 0; i < int(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, uint32(i), &ace); err != nil {
			continue
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			continue
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if !isCapabilitySID(sid.String()) {
			continue
		}
		if c, cerr := sid.Copy(); cerr == nil {
			out = append(out, c)
		}
	}
	return out
}

func isCapabilitySID(s string) bool {
	return strings.HasPrefix(s, "S-1-4-") || strings.HasPrefix(s, "S-1-15-3-")
}

// restrictedTokenSIDs 读取当前令牌的 restricted SID 列表（普通令牌为空）。
func restrictedTokenSIDs(tok windows.Token) ([]*windows.SID, error) {
	var needed uint32
	err := windows.GetTokenInformation(tok, windows.TokenRestrictedSids, nil, 0, &needed)
	if err != nil && !errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) {
		return nil, err
	}
	if needed == 0 {
		return nil, nil
	}
	buf := make([]byte, needed)
	if err := windows.GetTokenInformation(tok, windows.TokenRestrictedSids, &buf[0], needed, &needed); err != nil {
		return nil, err
	}
	groups := (*windows.Tokengroups)(unsafe.Pointer(&buf[0]))
	var out []*windows.SID
	for _, g := range groups.AllGroups() {
		if g.Sid == nil {
			continue
		}
		c, cerr := g.Sid.Copy()
		if cerr != nil {
			continue
		}
		out = append(out, c)
	}
	return out, nil
}

// buildDataDirSD 构造目录用保护 DACL + Low 完整性标签的 SD（owner 为当前用户）。
func buildDataDirSD(path string) (*windows.SECURITY_DESCRIPTOR, error) {
	return buildDataSD(path, true)
}

// buildDataFileSD 构造文件用保护 DACL + Low 完整性标签的 SD（无继承标志）。
func buildDataFileSD(path string) (*windows.SECURITY_DESCRIPTOR, error) {
	return buildDataSD(path, false)
}

func buildDataSD(path string, isDir bool) (*windows.SECURITY_DESCRIPTOR, error) {
	req, err := requiredDataDirSIDs(path)
	if err != nil {
		return nil, err
	}
	inherit := ""
	if isDir {
		inherit = "OICI"
	}
	var b strings.Builder
	b.WriteString("O:")
	b.WriteString(req[0].String())
	b.WriteString("D:P")
	for _, sid := range req {
		b.WriteString("(A;")
		b.WriteString(inherit)
		b.WriteString(";FA;;;")
		b.WriteString(sid.String())
		b.WriteByte(')')
	}
	b.WriteString("S:(ML;")
	b.WriteString(inherit)
	b.WriteString(";NW;;;LW)")
	sd, err := windows.SecurityDescriptorFromString(b.String())
	if err != nil {
		return nil, fmt.Errorf("SDDL 非法: %w", err)
	}
	return sd, nil
}

func createProtectedDir(path string, sd *windows.SECURITY_DESCRIPTOR) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	sa := windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: sd,
	}
	return windows.CreateDirectory(p, &sa)
}

func applyDataDirSD(path string, sd *windows.SECURITY_DESCRIPTOR) error {
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	// DACL 与完整性标签分开设置：普通/非提升令牌通常只有 WRITE_DAC（owner 隐式），
	// 没有 WRITE_OWNER；合并设置会因标签失败把已经能修的 DACL 也一起回滚。
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, dacl, nil); err != nil {
		return err
	}
	if hasLowLabelOnPath(path) {
		return nil
	}
	sacl, _, err := sd.SACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.LABEL_SECURITY_INFORMATION, nil, nil, nil, sacl)
}

func hasLowLabelOnPath(path string) bool {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.LABEL_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	return hasLowLabel(sd)
}

// repairWindowsTree 递归修复 dataDir 树；根失败直接返回，子项失败继续 best-effort。
func repairWindowsTree(root string) error {
	dirSD, err := buildDataDirSD(root)
	if err != nil {
		return err
	}
	fileSD, err := buildDataFileSD(root)
	if err != nil {
		return err
	}
	if err := applyDataDirSD(root, dirSD); err != nil {
		return fmt.Errorf("%s: %w", root, err)
	}
	var firstErr error
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("%s: %w", p, walkErr)
			}
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if p == root {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() && repairSkipDirs[d.Name()] {
			return fs.SkipDir
		}
		sd := fileSD
		if d.IsDir() {
			sd = dirSD
		}
		if aerr := applyDataDirSD(p, sd); aerr != nil && firstErr == nil {
			firstErr = fmt.Errorf("%s: %w", p, aerr)
		}
		return nil
	})
	return firstErr
}
