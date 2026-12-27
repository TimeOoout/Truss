// Package capability 是宿主侧的能力网关：插件要做的"越界操作"都在这里执行。
//
// 插件自己从不直接碰文件系统与网络——exec 插件通过 HTTP、wasm 插件通过
// 宿主 import，最终都落到这个包。这样"谁在什么时候读了什么"才有单一事实来源。
//
// 本文件（capability.go）：宿主能力网关：策略校验、数据目录内的文件操作，
// 以及 wasm 句柄式只读打开的宿主端校验与单插件资源配额。
//
// truss: v2.3.0-alpha
package capability

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// Name 是能力名，与 manifest.capabilities.requires 的取值一一对应。
type Name string

const (
	Read  Name = "fs.read"
	Write Name = "fs.write"
	Stat  Name = "fs.stat"
	List  Name = "fs.list"

	// 工作区 / 运行共享区（workspace: / run: 逻辑根）的能力。
	// 与 fs.* 分开授权：插件可声明只读共享区，而没有私有数据写权限。
	WorkspaceRead  Name = "workspace.read"
	WorkspaceWrite Name = "workspace.write"

	// PluginCall 允许插件通过宿主代理调用其声明依赖边上的另一个插件工具（可选能力，M22）。
	PluginCall Name = "plugin.call"

	// MaxPluginCallDepth 限制插件→插件→…的嵌套调用深度，防声明环逃逸后的无限递归。
	MaxPluginCallDepth = 3

	// 事件总线能力（可选，M22）：发布 / 订阅需要分别声明。
	BusPublish   Name = "bus.publish"
	BusSubscribe Name = "bus.subscribe"

	// 项目根（project:）与单次运行根（run:）的能力。
	ProjectRead  Name = "project.read"
	ProjectWrite Name = "project.write"
	RunRead      Name = "run.read"
	RunWrite     Name = "run.write"
)

// ErrDenied 表示插件没有声明该能力。调用方据此返回结构化拒绝，而不是 500。
var ErrDenied = errors.New("capability: 能力未声明")

// ErrQuota 表示资源配额超限。所有配额都是宿主常量，插件不能通过清单或参数放宽。
var ErrQuota = errors.New("capability: 资源配额超限")

// wasm 句柄式 FS 与能力读写的资源配额（宿主执行）。
const (
	// MaxOpenHandlesPerPlugin 是单个插件同时持有的 wasm 只读句柄数上限。
	MaxOpenHandlesPerPlugin = 32
	// MaxReadBytesPerCall 是 wasm 单次句柄读取请求的字节上限（运行时在分配缓冲区前检查）。
	MaxReadBytesPerCall = 1 << 20
	// MaxReadBytesPerPlugin 是单个插件在当前 Host 生命周期内的总读取字节上限。
	MaxReadBytesPerPlugin int64 = 64 << 20
	// MaxWriteBytesPerPlugin 是单个插件在当前 Host 生命周期内的总写入字节上限。
	MaxWriteBytesPerPlugin int64 = 64 << 20
)

// maxIOSize 是单次读写的上限。插件是不可信代码，
// 不能让它一次读走/写入一个 GB 级文件。
const maxIOSize = 16 << 20

// Policy 记录每个插件声明了哪些能力，以及当前项目/工作区的权限白名单。
type Policy struct {
	// declared[插件名] = 能力集合
	declared map[string]map[Name]bool

	// allowlist 是调用方传入的能力白名单；nil 表示没有配置（不额外限制）。
	// 生产 runtime 仅由项目 permissions 计算（workspace 已按 0082 解绑；CR-360）。
	allowlist map[Name]bool

	// approvals 是 M32 运行时权限审批管理器；nil 表示未启用。
	approvals *ApprovalManager
}

// PolicyOption 是可选的策略配置。
type PolicyOption func(*Policy)

// WithAllowlist 设置调用方计算的能力白名单；nil 不限制、非 nil 空列表全拒绝。
func WithAllowlist(caps []string) PolicyOption {
	return func(p *Policy) {
		if caps == nil {
			p.allowlist = nil // 未配置：不额外限制
			return
		}
		m := make(map[Name]bool, len(caps))
		for _, c := range caps {
			if s := strings.TrimSpace(c); s != "" {
				m[Name(s)] = true
			}
		}
		p.allowlist = m // 非 nil 空切片 = 全拒绝
	}
}

// WithApprovals 接入 M32 运行时审批 grants（只绕过 allowlist，不能绕过 manifest 声明）。
func WithApprovals(m *ApprovalManager) PolicyOption {
	return func(p *Policy) { p.approvals = m }
}

// NewPolicy 从一批清单构建策略。
func NewPolicy(ms []*manifest.Manifest, opts ...PolicyOption) *Policy {
	p := &Policy{declared: make(map[string]map[Name]bool, len(ms))}
	for _, m := range ms {
		set := make(map[Name]bool, len(m.Declared.Capabilities.Requires))
		for _, c := range m.Declared.Capabilities.Requires {
			set[Name(c)] = true
		}
		p.declared[manifest.PluginID(m)] = set
	}
	for _, o := range opts {
		o(p)
	}
	return p
}

// Allow 检查插件是否声明了某个能力，并且该能力在当前权限白名单内（如配置了白名单）。
func (p *Policy) Allow(plugin string, c Name) error {
	return p.allow(plugin, c, "")
}

func (p *Policy) allow(plugin string, c Name, runID string) error {
	if !p.declared[plugin][c] {
		return fmt.Errorf("%w: 插件 %q 未声明 %q", ErrDenied, plugin, c)
	}
	if p.allowlist != nil && !p.allowlist[c] && !(p.approvals != nil && p.approvals.Allow(plugin, string(c), runID)) {
		return fmt.Errorf("%w: 能力 %q 不在当前 permissions 白名单内", ErrDenied, c)
	}
	return nil
}

func (p *Policy) checkOnly(plugin string, c Name, runID string) error {
	if !p.declared[plugin][c] {
		return fmt.Errorf("%w: 插件 %q 未声明 %q", ErrDenied, plugin, c)
	}
	if p.allowlist != nil && !p.allowlist[c] && !(p.approvals != nil && p.approvals.Check(plugin, string(c), runID)) {
		return fmt.Errorf("%w: 能力 %q 不在当前 permissions 白名单内", ErrDenied, c)
	}
	return nil
}

func (p *Policy) consumeApproved(plugin string, c Name, runID string) bool {
	if p.allowlist != nil && !p.allowlist[c] && p.approvals != nil {
		return p.approvals.Consume(plugin, string(c), runID)
	}
	return true
}

// Declared 表示插件 manifest 是否声明了某能力（审批申请只能针对已声明能力）。
func (p *Policy) Declared(plugin string, c Name) bool {
	return p.declared[plugin][c]
}

// Host 执行能力调用。
//
// dataRoot 给出每个插件的可写根目录（plugins/<dir>/data）。
// 所有路径都被限制在这个根内——这是唯一能强制的隔离手段（见 devnote 0009）。
type Host struct {
	policy   *Policy
	dataRoot func(plugin string) (string, error)

	// workspaceRoot 是 workspace: 逻辑根的物理根（工作区共享区）。空表示未配置。
	workspaceRoot string

	// projectRoot / runRoot 可在运行期切换（并发 workflow 运行期间 fail closed）；rootsMu 保护。
	rootsMu     sync.RWMutex
	projectRoot string

	// runRoot 是当前 run: 逻辑根的物理根（runs/workflows/<run-id>/）；由工作流运行期设置。
	runRoot string
	// runID 是当前唯一活动 workflow run 的 id（与 runRoot 同步；并发多个 run 时为空）。
	runID string

	// quotaMu 保护按插件累计的句柄数与读写字节（生命周期 = 当前 Host）。
	quotaMu sync.Mutex
	usage   map[string]*pluginUsage
}

// pluginUsage 是单个插件在当前 Host 内的资源用量。
type pluginUsage struct {
	openHandles int
	readBytes   int64
	writeBytes  int64
}

// HostOption 是能力网关的可选配置。
type HostOption func(*Host)

// WithWorkspaceRoot 设置 workspace: 逻辑根的物理根（工作区共享区目录）。
func WithWorkspaceRoot(dir string) HostOption {
	return func(h *Host) { h.workspaceRoot = dir }
}

// WithProjectRoot 设置 project: 逻辑根的物理根（项目根）。
func WithProjectRoot(dir string) HostOption {
	return func(h *Host) { h.rootsMu.Lock(); h.projectRoot = dir; h.rootsMu.Unlock() }
}

// WithRunRoot 设置 run: 逻辑根的物理根（本次运行目录）。
func WithRunRoot(dir string) HostOption {
	return func(h *Host) { h.rootsMu.Lock(); h.runRoot = dir; h.rootsMu.Unlock() }
}

// SetRunRoot 在运行期切换当前 run: 逻辑根；传空字符串表示没有活动运行/并发运行不可用。
func (h *Host) SetRunRoot(dir string) {
	h.rootsMu.Lock()
	h.runRoot = dir
	h.rootsMu.Unlock()
}

// SetRunID 设置当前唯一活动 run 的 id；空字符串表示没有/并发多个 run。
func (h *Host) SetRunID(id string) {
	h.rootsMu.Lock()
	h.runID = id
	h.rootsMu.Unlock()
}

func (h *Host) currentRunID() string {
	h.rootsMu.RLock()
	defer h.rootsMu.RUnlock()
	return h.runID
}

// SetProjectRoot 在运行期切换 project: 逻辑根；传空字符串表示并发运行期间不可用。
func (h *Host) SetProjectRoot(dir string) {
	h.rootsMu.Lock()
	h.projectRoot = dir
	h.rootsMu.Unlock()
}

// NewHost 构造能力网关。
func NewHost(p *Policy, dataRoot func(string) (string, error), opts ...HostOption) *Host {
	h := &Host{policy: p, dataRoot: dataRoot, usage: make(map[string]*pluginUsage)}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

// usageLocked 取某插件的用量记录；调用方必须持有 quotaMu。
func (h *Host) usageLocked(plugin string) *pluginUsage {
	if h.usage == nil {
		h.usage = make(map[string]*pluginUsage)
	}
	u := h.usage[plugin]
	if u == nil {
		u = &pluginUsage{}
		h.usage[plugin] = u
	}
	return u
}

// ResetUsage 清零读写累计（保留 openHandles）；plugin 为空表示所有插件。用于每次 run/open 的新配额窗口。
func (h *Host) ResetUsage(plugin string) {
	h.quotaMu.Lock()
	defer h.quotaMu.Unlock()
	for name, u := range h.usage {
		if plugin == "" || name == plugin {
			u.readBytes = 0
			u.writeBytes = 0
		}
	}
}

// chargeRead 累计实际读取字节；超过单插件总读取上限时返回 ErrQuota。
func (h *Host) chargeRead(plugin string, n int64) error {
	if n <= 0 {
		return nil
	}
	h.quotaMu.Lock()
	defer h.quotaMu.Unlock()
	u := h.usageLocked(plugin)
	if n > MaxReadBytesPerPlugin-u.readBytes {
		return fmt.Errorf("%w: 插件 %q 总读取字节超过上限 %d（已读 %d，本次 %d）",
			ErrQuota, plugin, MaxReadBytesPerPlugin, u.readBytes, n)
	}
	u.readBytes += n
	return nil
}

// chargeWrite 预占写入字节；超过单插件总写入上限时返回 ErrQuota。
func (h *Host) chargeWrite(plugin string, n int64) error {
	if n <= 0 {
		return nil
	}
	h.quotaMu.Lock()
	defer h.quotaMu.Unlock()
	u := h.usageLocked(plugin)
	if n > MaxWriteBytesPerPlugin-u.writeBytes {
		return fmt.Errorf("%w: 插件 %q 总写入字节超过上限 %d（已写 %d，本次 %d）",
			ErrQuota, plugin, MaxWriteBytesPerPlugin, u.writeBytes, n)
	}
	u.writeBytes += n
	return nil
}

// refundWrite 在写入失败时退回预占的字节；只在 Host.Write 内部调用。
func (h *Host) refundWrite(plugin string, n int64) {
	if n <= 0 {
		return
	}
	h.quotaMu.Lock()
	defer h.quotaMu.Unlock()
	u := h.usageLocked(plugin)
	u.writeBytes -= n
	if u.writeBytes < 0 {
		u.writeBytes = 0
	}
}

// acquireHandle 预占一个打开句柄名额；超过单插件句柄上限时返回 ErrQuota。
func (h *Host) acquireHandle(plugin string) error {
	h.quotaMu.Lock()
	defer h.quotaMu.Unlock()
	u := h.usageLocked(plugin)
	if u.openHandles >= MaxOpenHandlesPerPlugin {
		return fmt.Errorf("%w: 插件 %q 同时打开句柄数超过上限 %d",
			ErrQuota, plugin, MaxOpenHandlesPerPlugin)
	}
	u.openHandles++
	return nil
}

// releaseHandle 释放一个打开句柄名额；由 OpenedFile.Close 的 once 保证恰好一次。
func (h *Host) releaseHandle(plugin string) {
	h.quotaMu.Lock()
	defer h.quotaMu.Unlock()
	u := h.usageLocked(plugin)
	u.openHandles--
	if u.openHandles < 0 {
		u.openHandles = 0
	}
}

// Allow 暴露策略检查（供 plugin.call 等非文件能力使用）。
func (h *Host) Allow(plugin string, c Name) error {
	return h.policy.allow(plugin, c, h.currentRunID())
}

// splitRoot 拆出逻辑根前缀（plugin:/workspace:/project:/run:），缺省为 plugin:。
func splitRoot(path string) (root, rel string) {
	for _, name := range []string{"plugin", "workspace", "project", "run"} {
		if strings.HasPrefix(path, name+":") {
			return name, strings.TrimPrefix(path, name+":")
		}
	}
	return "plugin", path
}

// capForRoot 返回某个逻辑根上某操作需要的能力名。
func capForRoot(root string, op Name) (Name, error) {
	switch root {
	case "plugin":
		return op, nil
	case "workspace":
		switch op {
		case Read, Stat, List:
			return WorkspaceRead, nil
		case Write:
			return WorkspaceWrite, nil
		}
	case "project":
		switch op {
		case Read, Stat, List:
			return ProjectRead, nil
		case Write:
			return ProjectWrite, nil
		}
	case "run":
		switch op {
		case Read, Stat, List:
			return RunRead, nil
		case Write:
			return RunWrite, nil
		}
	}
	return "", fmt.Errorf("capability: 逻辑根 %q 不支持操作 %q", root, op)
}

// rootFor 返回逻辑根的物理路径。
func (h *Host) rootFor(plugin, root string) (string, error) {
	switch root {
	case "plugin":
		r, err := h.dataRoot(plugin)
		if err != nil {
			return "", err
		}
		return filepath.Clean(r), nil
	case "workspace":
		if strings.TrimSpace(h.workspaceRoot) == "" {
			return "", errors.New("capability: 工作区未配置，无法使用 workspace: 逻辑根")
		}
		return filepath.Clean(h.workspaceRoot), nil
	case "project":
		h.rootsMu.RLock()
		pr := h.projectRoot
		h.rootsMu.RUnlock()
		if strings.TrimSpace(pr) == "" {
			return "", errors.New("capability: 项目根未配置或并发运行期间不可用，无法使用 project: 逻辑根")
		}
		return filepath.Clean(pr), nil
	case "run":
		h.rootsMu.RLock()
		r := h.runRoot
		h.rootsMu.RUnlock()
		if strings.TrimSpace(r) == "" {
			return "", errors.New("capability: 当前没有活动运行或并发运行期间不可用，无法使用 run: 逻辑根")
		}
		return filepath.Clean(r), nil
	}
	return "", fmt.Errorf("capability: 未知逻辑根 %q", root)
}

// resolveIn 把相对路径解析到指定根内，拒绝绝对路径与 .. 逃逸。
func resolveIn(root, rel string) (string, error) {
	if strings.TrimSpace(rel) == "" {
		return "", errors.New("capability: 路径不能为空")
	}
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, `\\`) {
		return "", fmt.Errorf("capability: 不接受绝对路径 %q", rel)
	}
	full := filepath.Join(root, filepath.Clean(rel))
	if full != root && !strings.HasPrefix(full, root+string(os.PathSeparator)) {
		return "", fmt.Errorf("capability: 路径越界 %q", rel)
	}
	return full, nil
}

// prepare 按逻辑根解析路径并检查对应能力（返回物理根与完整路径）。
func (h *Host) prepare(plugin, path string, op Name) (root, full string, err error) {
	rootName, rel := splitRoot(path)
	req, err := capForRoot(rootName, op)
	if err != nil {
		return "", "", err
	}
	runID := h.currentRunID()
	if err := h.policy.checkOnly(plugin, req, runID); err != nil {
		return "", "", err
	}
	root, err = h.rootFor(plugin, rootName)
	if err != nil {
		return "", "", err
	}
	full, err = resolveIn(root, rel)
	if err != nil {
		return "", "", err
	}
	// CR-307：根与路径校验通过后才消费一次性 grant，非法路径不再吃掉授权。
	// CR-366：Consume 的返回值必须检查；并发请求只有一个能消费 once grant。
	if !h.policy.consumeApproved(plugin, req, runID) {
		return "", "", fmt.Errorf("%w: 能力 %q 的一次性审批授权已失效", ErrDenied, req)
	}
	return root, full, nil
}

// checkAncestor 检查最近的已存在祖先目录是否仍在根内。
//
// 写入新文件时目标还不存在，EvalSymlinks 无从解析；但父目录可能是
// junction / 符号链接，必须先解析它。
func (h *Host) checkAncestor(root, dir string) error {
	for {
		if _, err := os.Lstat(dir); err == nil {
			return h.checkReal(root, dir)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}
		dir = parent
	}
}

// Read 读逻辑根下的文件（缺省为 plugin: 插件数据目录；workspace: 需 workspace.read）。
func (h *Host) Read(plugin, path string) ([]byte, error) {
	root, full, err := h.prepare(plugin, path, Read)
	if err != nil {
		return nil, err
	}
	if err := h.checkReal(root, full); err != nil {
		return nil, err
	}

	fi, err := os.Stat(full)
	if err != nil {
		return nil, err
	}
	if fi.Size() > maxIOSize {
		return nil, fmt.Errorf("capability: 文件超过 %d 字节上限", maxIOSize)
	}
	b, err := os.ReadFile(full)
	if err != nil {
		return nil, err
	}
	if err := h.chargeRead(plugin, int64(len(b))); err != nil {
		return nil, err
	}
	return b, nil
}

// Write 写逻辑根下的文件（缺省为 plugin: 插件数据目录；workspace: 需 workspace.write）。
func (h *Host) Write(plugin, path string, data []byte) error {
	root, full, err := h.prepare(plugin, path, Write)
	if err != nil {
		return err
	}
	if len(data) > maxIOSize {
		return fmt.Errorf("capability: 写入超过 %d 字节上限", maxIOSize)
	}
	// 建目录之前先检查已存在的最近祖先：否则 MkdirAll 会顺着 junction 在外部建目录。
	if err := h.checkAncestor(root, filepath.Dir(full)); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	// 目录建好之后再查一次：父目录本身可能就是链接；
	// 目标文件若是符号链接，也要在这里被拦住（CR-055）。
	if err := h.checkReal(root, filepath.Dir(full)); err != nil {
		return err
	}
	if err := h.checkReal(root, full); err != nil {
		return err
	}
	// 检查与写入之间存在 TOCTOU 窗口（审计 B4）：exec 插件与宿主同用户，
	// 无法靠标准库消除；这里只保证"检查时刻合法"，不是内核级强制。
	// 真正的强制隔离由 wasm 运行时承担（M10）。
	if err := h.chargeWrite(plugin, int64(len(data))); err != nil {
		return err
	}
	if err := os.WriteFile(full, data, 0o644); err != nil {
		h.refundWrite(plugin, int64(len(data)))
		return err
	}
	return nil
}

// OpenedFile 是一个由 Host 校验并打开的只读文件句柄（wasm 句柄表持有它）。
// ReadAt 会按实际读出的字节累计单插件总读取配额；Close 释放单插件句柄名额。
type OpenedFile struct {
	file   *os.File
	host   *Host
	plugin string
	path   string

	closeOnce sync.Once
	closeErr  error
}

// Path 返回打开时的逻辑路径（用于审计，不是物理路径）。
func (f *OpenedFile) Path() string { return f.path }

// OpenFile 按既有逻辑根能力/白名单/路径校验打开只读普通文件（wasm fs.open 的宿主入口）。
// 旧的整文件 Read 不受影响；这里不读文件内容，文件大小也不受 maxIOSize 限制。
func (h *Host) OpenFile(plugin, path, mode string) (*OpenedFile, error) {
	if mode != "r" {
		return nil, fmt.Errorf("capability: fs.open 仅支持只读模式 \"r\"（收到 %q）", mode)
	}
	root, full, err := h.prepare(plugin, path, Read)
	if err != nil {
		return nil, err
	}
	if err := h.checkReal(root, full); err != nil {
		return nil, err
	}
	fi, err := os.Stat(full)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("capability: fs.open 只支持普通文件: %q", path)
	}
	if err := h.acquireHandle(plugin); err != nil {
		return nil, err
	}
	f, err := os.Open(full)
	if err != nil {
		h.releaseHandle(plugin)
		return nil, err
	}
	return &OpenedFile{file: f, host: h, plugin: plugin, path: path}, nil
}

// ReadAt 从 offset 读取最多 len(p) 字节；调用方负责用常规方式处理 io.EOF。
func (f *OpenedFile) ReadAt(p []byte, off int64) (int, error) {
	n, err := f.file.ReadAt(p, off)
	if n > 0 {
		if qerr := f.host.chargeRead(f.plugin, int64(n)); qerr != nil {
			return 0, qerr
		}
	}
	return n, err
}

// Close 关闭底层文件并释放句柄名额；重复调用返回首次关闭结果。
func (f *OpenedFile) Close() error {
	f.closeOnce.Do(func() {
		f.closeErr = f.file.Close()
		f.host.releaseHandle(f.plugin)
	})
	return f.closeErr
}

// checkReal 逐段确认 full 仍在 root 内（拒绝符号链接 / junction 逃逸）。
//
// 只做字符串前缀检查挡不住 `data/link -> /etc`：路径本身合法，
// 解析之后才跑出根目录。
func (h *Host) checkReal(root, full string) error {
	if root == "" {
		return errors.New("capability: 根目录为空")
	}
	// 逐段检查：任何一级是符号链接 / junction 都拒绝。
	//
	// 不用 EvalSymlinks 判：Windows 上 ERROR_PATH_NOT_FOUND 会被映射成
	// fs.ErrNotExist，junction 恰好走"不存在就放行"的分支（验收实测）。
	rel, err := filepath.Rel(root, full)
	// 只有"真的往上走"才算越界；`..hidden.txt` 这种文件名是合法的（CR-055）。
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("capability: 路径不在允许的根目录内: %q", full)
	}

	cur := root
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil {
			if os.IsNotExist(err) {
				return nil // 尾部还不存在，前面的段都已确认过
			}
			return fmt.Errorf("capability: 无法检查 %q: %w", cur, err)
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("capability: 路径经过符号链接 %q", cur)
		}
		// Windows 的 junction 不是 ModeSymlink，只能问 Win32 的重解析点属性。
		if rp, err := hasReparsePoint(cur); err != nil {
			return fmt.Errorf("capability: 无法检查 %q 的重解析点: %w", cur, err)
		} else if rp {
			return fmt.Errorf("capability: 路径经过重解析点（junction / symlink）%q", cur)
		}
	}
	return nil
}

// Stat 返回文件信息（workspace: 需 workspace.read）。
func (h *Host) Stat(plugin, path string) (os.FileInfo, error) {
	root, full, err := h.prepare(plugin, path, Stat)
	if err != nil {
		return nil, err
	}
	if err := h.checkReal(root, full); err != nil {
		return nil, err
	}
	return os.Stat(full)
}

// List 列出目录（workspace: 需 workspace.read）。
func (h *Host) List(plugin, path string) ([]os.DirEntry, error) {
	root, full, err := h.prepare(plugin, path, List)
	if err != nil {
		return nil, err
	}
	if err := h.checkReal(root, full); err != nil {
		return nil, err
	}
	return os.ReadDir(full)
}

// HasReparsePoint 导出给 twc_apply 等同类写入守卫复用（Windows junction 检查）。
func HasReparsePoint(path string) (bool, error) { return hasReparsePoint(path) }
