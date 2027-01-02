// 本文件（gitbase.go）：git 基线解析（baselineRef / 最新 accepted CR / 根提交）与未评审改动采集。
//
// 基线算法（decision-gate 与 review-gate 共用，0116 §4.8 的落地口径）：
//  1. 项目根必须就是 git 仓库根（否则 REV-002：建议在仓库根运行或把项目放进独立 git 仓库根）；
//  2. guards.review.baselineRef 非空时必须解析为提交/标签/引用（commit/tag/ref 均可），且是 HEAD 的祖先；
//  3. 同时取 .codereview/*/round.json 中最新 accepted CR 的 headCommit（按 date/roundId 排序）。
//     CR 的 baseCommit/headCommit 只接受 7–40 位 hex 的固定提交哈希（短 SHA 可接受），拒绝 HEAD/分支/tag/
//     HEAD~0 等符号引用——否则基线会随引用漂移并让后续提交绕过门禁；无效时 REV-002，绝不静默回退到更早的 accepted CR；
//  4. 二者同时存在时选“较新（后代）”的提交作为基线——新 accepted CR 后基线随之前移，
//     较旧的 baselineRef 不会让已评审改动重新变成未评审；二者历史分叉则 REV-002；
//  5. 二者都没有时用 git 根提交（git rev-list --max-parents=0 HEAD）；无 HEAD/多个根/非 git 报 REV-002。
//
// 未评审改动 = git diff --numstat -z <baseline>（含已暂存/未暂存）+ git status --porcelain
// --untracked-files=all -z 的未跟踪文件（忽略项不列入）。重命名同时保留旧/新路径；行数按增删合计，
// 未跟踪文件按新增行数计（二进制按 0 行，与 git 的 - 口径一致）。
//
// truss: v2.7.12-alpha

package processgate

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// gitResult 是一次 git 只读调用的结果；exitCode 非 0 表示 git 自身报告失败（不是启动失败）。
type gitResult struct {
	stdout   []byte
	stderr   []byte
	exitCode int
}

// runGit 执行只读 git 命令；err 仅表示启动失败或上下文取消/超时。
// GIT_OPTIONAL_LOCKS=0 避免门禁在校验时抢写 index.lock；GIT_TERMINAL_PROMPT=0 避免交互阻塞。
func runGit(ctx context.Context, root string, args ...string) (gitResult, error) {
	if err := ctx.Err(); err != nil {
		return gitResult{}, err
	}
	full := append([]string{"-C", root, "-c", "core.quotepath=false"}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
	err := cmd.Run()
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return gitResult{}, cerr
		}
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return gitResult{stdout: out.Bytes(), stderr: errb.Bytes(), exitCode: ee.ExitCode()}, nil
		}
		return gitResult{stdout: out.Bytes(), stderr: errb.Bytes()}, fmt.Errorf("执行 git 失败: %w", err)
	}
	return gitResult{stdout: out.Bytes(), stderr: errb.Bytes()}, nil
}

// gitFailureDetail 提取 git 失败时的可诊断文本。
func gitFailureDetail(res gitResult) string {
	msg := strings.TrimSpace(string(res.stderr))
	if msg == "" {
		msg = strings.TrimSpace(string(res.stdout))
	}
	if msg == "" {
		msg = fmt.Sprintf("exit code %d", res.exitCode)
	}
	return msg
}

// gitExecError 把 runGit 的启动/上下文错误转成 REV-002（上下文错误原样返回）。
func gitExecError(err error) error {
	if err == nil {
		return nil
	}
	if isContextError(err) {
		return err
	}
	return &gateError{
		RuleID:   ruleREV002,
		Path:     ".git",
		Message:  fmt.Sprintf("无法执行 git：%v；framework 门禁依赖本地 git 历史", err),
		FixSteps: gitFixSteps(),
	}
}

// checkGitRepo 确认项目根就是 git 仓库根（门禁假定项目根 == 仓库顶层）。
func checkGitRepo(ctx context.Context, root string) error {
	res, err := runGit(ctx, root, "rev-parse", "--show-toplevel")
	if err != nil {
		return gitExecError(err)
	}
	if res.exitCode != 0 {
		return &gateError{
			RuleID:   ruleREV002,
			Path:     ".git",
			Message:  fmt.Sprintf("项目根 %s 不是 git 仓库（git rev-parse --show-toplevel 失败：%s）；framework 门禁依赖 git 历史", root, gitFailureDetail(res)),
			FixSteps: gitFixSteps(),
		}
	}
	prefixRes, err := runGit(ctx, root, "rev-parse", "--show-prefix")
	if err != nil {
		return gitExecError(err)
	}
	if prefixRes.exitCode != 0 {
		return &gateError{
			RuleID:   ruleREV002,
			Path:     ".git",
			Message:  fmt.Sprintf("无法确认项目根是否为 git 仓库根（git rev-parse --show-prefix 失败：%s）", gitFailureDetail(prefixRes)),
			FixSteps: gitFixSteps(),
		}
	}
	if prefix := strings.TrimSpace(string(prefixRes.stdout)); prefix != "" {
		toplevel := strings.TrimSpace(string(res.stdout))
		return &gateError{
			RuleID:  ruleREV002,
			Path:    ".git",
			Message: fmt.Sprintf("项目根 %s 不是 git 仓库根（仓库顶层为 %s，项目位于子目录 %s）；门禁假定项目根即仓库根", root, toplevel, strings.TrimSuffix(prefix, "/")),
			FixSteps: []string{
				"在 git 仓库根运行 Truss 项目（项目根 = git 仓库根），或把项目移到独立 git 仓库根并提交基线",
				"重跑 truss run -workflow default .",
			},
		}
	}
	return nil
}

// resolveHead 解析当前 HEAD 提交；空仓库（没有提交）时返回可操作的 REV-002。
func resolveHead(ctx context.Context, root string) (string, error) {
	res, err := runGit(ctx, root, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil {
		return "", gitExecError(err)
	}
	if res.exitCode != 0 {
		return "", &gateError{
			RuleID:  ruleREV002,
			Path:    ".git",
			Message: "仓库还没有任何提交（HEAD 不存在），无法计算未评审改动基线",
			FixSteps: []string{
				"先建立基线提交：git add -A && git commit -m \"baseline\"（或设置 guards.review.baselineRef 指向已有提交）",
				"重跑 truss run -workflow default .",
			},
		}
	}
	head := strings.TrimSpace(string(res.stdout))
	if head == "" {
		return "", &gateError{
			RuleID:  ruleREV002,
			Path:    ".git",
			Message: "git rev-parse HEAD 返回空提交，无法计算未评审改动基线",
			FixSteps: []string{
				"检查 git 仓库历史（git log）并建立基线提交",
				"重跑 truss run -workflow default .",
			},
		}
	}
	return head, nil
}

// resolveCommit 把任意 commit/tag/ref 表达式解析为完整提交哈希；found=false 表示无法解析（不报基础设施错误）。
// 仅用于 guards.review.baselineRef（规格允许 tag/ref）；accepted CR 的 baseCommit/headCommit 必须走
// resolveFixedCommit 的固定哈希校验。
func resolveCommit(ctx context.Context, root, spec string) (string, bool, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" || strings.HasPrefix(spec, "-") || strings.ContainsAny(spec, " \t\r\n\x00") {
		return "", false, nil
	}
	res, err := runGit(ctx, root, "rev-parse", "--verify", "--quiet", spec+"^{commit}")
	if err != nil {
		return "", false, gitExecError(err)
	}
	if res.exitCode != 0 {
		return "", false, nil
	}
	sha := strings.TrimSpace(string(res.stdout))
	if sha == "" {
		return "", false, nil
	}
	return sha, true, nil
}

// fixedCommitHashRE 是 accepted CR baseCommit/headCommit 的唯一允许格式：7–40 位十六进制固定提交哈希
// （允许短 SHA；拒绝 HEAD、分支、tag、HEAD~0、refs/... 等符号引用与任意 rev 表达式）。
var fixedCommitHashRE = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)

// resolveFixedCommit 严格解析 accepted CR 的 baseCommit/headCommit：先校验 7–40 位 hex 固定哈希，再用
// git rev-parse --verify <sha>^{commit} 解析为完整提交。sha 为空且 reason 非空表示解析失败（格式非法或
// 仓库中不存在该提交）；err 仅用于 git 基础设施失败或上下文取消。
func resolveFixedCommit(ctx context.Context, root, spec string) (sha, reason string, err error) {
	raw := strings.TrimSpace(spec)
	if raw == "" {
		return "", "为空", nil
	}
	if !fixedCommitHashRE.MatchString(raw) {
		return "", "不是固定提交哈希（需 7–40 位 hex 短/完整 SHA，不接受 HEAD/分支/tag/HEAD~0 等符号引用）", nil
	}
	res, rerr := runGit(ctx, root, "rev-parse", "--verify", "--quiet", strings.ToLower(raw)+"^{commit}")
	if rerr != nil {
		return "", "", gitExecError(rerr)
	}
	if res.exitCode != 0 {
		return "", "无法解析为提交（仓库中不存在该提交的完整对象或它不是一个 commit）", nil
	}
	out := strings.TrimSpace(string(res.stdout))
	if out == "" {
		return "", "无法解析为提交（仓库中不存在该提交的完整对象或它不是一个 commit）", nil
	}
	// rev-parse 会优先把恰好同名的分支/tag 当作 ref 解析；只有解析结果以输入哈希为前缀时，
	// 才能确认输入确实指向这个固定提交（排除 7–40 位 hex 名称的 ref 随引用移动）。
	if !strings.HasPrefix(strings.ToLower(out), strings.ToLower(raw)) {
		return "", fmt.Sprintf("不是可确认的 7–40 位 hex 固定提交哈希（不接受 HEAD/分支/tag/HEAD~0 等符号引用）：解析结果 %s 与输入 %q 不是前缀关系，该 hex 字符串可能命中同名分支/tag", shortSHA(out), raw), nil
	}
	return out, "", nil
}

// isAncestor 报告 a 是否为 b 的祖先（a == b 也算）。
func isAncestor(ctx context.Context, root, a, b string) (bool, error) {
	res, err := runGit(ctx, root, "merge-base", "--is-ancestor", a, b)
	if err != nil {
		return false, gitExecError(err)
	}
	switch res.exitCode {
	case 0:
		return true, nil
	case 1:
		return false, nil
	default:
		return false, &gateError{
			RuleID:   ruleREV002,
			Path:     ".git",
			Message:  fmt.Sprintf("git merge-base --is-ancestor %s %s 失败：%s", shortSHA(a), shortSHA(b), gitFailureDetail(res)),
			FixSteps: gitFixSteps(),
		}
	}
}

// rootCommits 返回 HEAD 历史中的根提交（git rev-list --max-parents=0 HEAD）。
func rootCommits(ctx context.Context, root, head string) ([]string, error) {
	res, err := runGit(ctx, root, "rev-list", "--max-parents=0", head)
	if err != nil {
		return nil, gitExecError(err)
	}
	if res.exitCode != 0 {
		return nil, &gateError{
			RuleID:   ruleREV002,
			Path:     ".git",
			Message:  fmt.Sprintf("git rev-list --max-parents=0 HEAD 失败：%s", gitFailureDetail(res)),
			FixSteps: gitFixSteps(),
		}
	}
	roots := make([]string, 0, 1)
	for _, line := range strings.Split(string(res.stdout), "\n") {
		if s := strings.TrimSpace(line); s != "" {
			roots = append(roots, s)
		}
	}
	sort.Strings(roots)
	return roots, nil
}

// gitShowFile 读取 <commit>:<relPath> 的内容；exists=false 表示该提交中没有这个路径。
func gitShowFile(ctx context.Context, root, commit, relPath string) ([]byte, bool, error) {
	res, err := runGit(ctx, root, "show", commit+":"+relPath)
	if err != nil {
		return nil, false, gitExecError(err)
	}
	if res.exitCode == 0 {
		return res.stdout, true, nil
	}
	// 区分“基线中尚未存在该文件”和真正的 git 失败。
	check, cerr := runGit(ctx, root, "cat-file", "-e", commit+":"+relPath)
	if cerr != nil {
		return nil, false, gitExecError(cerr)
	}
	if check.exitCode != 0 {
		return nil, false, nil
	}
	return nil, false, &gateError{
		RuleID:   ruleREV002,
		Path:     ".git",
		Message:  fmt.Sprintf("git show %s:%s 失败：%s", shortSHA(commit), relPath, gitFailureDetail(res)),
		FixSteps: gitFixSteps(),
	}
}

// baselineInfo 是解析后的基线及来源信息。
type baselineInfo struct {
	Commit           string
	Source           string // baselineRef / latestAcceptedCR / rootCommit
	Ref              string // 原始 guards.review.baselineRef（可能为空）
	Head             string
	LatestAcceptedCR *crRecord
}

// resolveBaseline 实现文件头注释中的共享基线算法。任何无法确定基线的状态都返回 REV-002。
// 即使失败也尽量返回已解析的部分信息（Head/Ref/LatestAcceptedCR），供报告展示。
func resolveBaseline(ctx context.Context, root string, cfg *gateConfig) (*baselineInfo, error) {
	info := &baselineInfo{Ref: cfg.baselineRef}
	if err := ctx.Err(); err != nil {
		return info, err
	}
	if err := checkGitRepo(ctx, root); err != nil {
		return info, err
	}
	head, err := resolveHead(ctx, root)
	if err != nil {
		return info, err
	}
	info.Head = head
	recs, err := loadCRRecords(ctx, root)
	if err != nil {
		return info, err
	}
	latest := latestAcceptedCR(recs)
	info.LatestAcceptedCR = latest

	refCommit := ""
	if cfg.baselineRef != "" {
		sha, ok, rerr := resolveCommit(ctx, root, cfg.baselineRef)
		if rerr != nil {
			return info, rerr
		}
		if !ok {
			return info, &gateError{
				RuleID:   ruleREV002,
				Path:     "truss.project/architecture.json",
				Message:  fmt.Sprintf("guards.review.baselineRef %q 无法解析为提交或标签", cfg.baselineRef),
				FixSteps: baselineRefFixSteps(),
			}
		}
		anc, aerr := isAncestor(ctx, root, sha, head)
		if aerr != nil {
			return info, aerr
		}
		if !anc {
			return info, &gateError{
				RuleID:   ruleREV002,
				Path:     "truss.project/architecture.json",
				Message:  fmt.Sprintf("guards.review.baselineRef %q（%s）不是当前 HEAD 的祖先（HEAD %s）", cfg.baselineRef, shortSHA(sha), shortSHA(head)),
				FixSteps: baselineRefFixSteps(),
			}
		}
		refCommit = sha
	}

	crHead := ""
	if latest != nil {
		rawHead := strings.TrimSpace(latest.Round.HeadCommit)
		if rawHead == "" {
			return info, &gateError{
				RuleID:   ruleREV002,
				Path:     latest.Path,
				Message:  fmt.Sprintf("最新 accepted CR %s 的 headCommit 为空，无法确定基线（不静默回退到更早轮次）", latest.displayID()),
				FixSteps: crHeadFixSteps(),
			}
		}
		sha, reason, rerr := resolveFixedCommit(ctx, root, rawHead)
		if rerr != nil {
			return info, rerr
		}
		if sha == "" {
			return info, &gateError{
				RuleID:   ruleREV002,
				Path:     latest.Path,
				Message:  fmt.Sprintf("最新 accepted CR %s 的 headCommit %q %s；不静默回退到更早轮次", latest.displayID(), rawHead, reason),
				FixSteps: crHeadFixSteps(),
			}
		}
		anc, aerr := isAncestor(ctx, root, sha, head)
		if aerr != nil {
			return info, aerr
		}
		if !anc {
			return info, &gateError{
				RuleID:   ruleREV002,
				Path:     latest.Path,
				Message:  fmt.Sprintf("最新 accepted CR %s 的 headCommit %q（%s）不是当前 HEAD 的祖先（HEAD %s）；评审提交尚未合入或历史已改写", latest.displayID(), rawHead, shortSHA(sha), shortSHA(head)),
				FixSteps: crHeadFixSteps(),
			}
		}
		crHead = sha
	}

	switch {
	case refCommit != "" && crHead != "":
		if refCommit == crHead {
			info.Commit, info.Source = refCommit, baselineSourceBaselineRef
			break
		}
		refAnc, aerr := isAncestor(ctx, root, refCommit, crHead)
		if aerr != nil {
			return info, aerr
		}
		if refAnc {
			// baselineRef 较旧：最新 accepted CR 更新，基线前移到 CR head（已评审改动不再重复触发）。
			info.Commit, info.Source = crHead, baselineSourceLatestAcceptedCR
			break
		}
		crAnc, aerr := isAncestor(ctx, root, crHead, refCommit)
		if aerr != nil {
			return info, aerr
		}
		if crAnc {
			info.Commit, info.Source = refCommit, baselineSourceBaselineRef
			break
		}
		return info, &gateError{
			RuleID:   ruleREV002,
			Path:     ".codereview",
			Message:  fmt.Sprintf("guards.review.baselineRef %q（%s）与最新 accepted CR %s 的 headCommit（%s）在历史分叉，无法确定较新基线", cfg.baselineRef, shortSHA(refCommit), latest.displayID(), shortSHA(crHead)),
			FixSteps: baselineRefFixSteps(),
		}
	case refCommit != "":
		info.Commit, info.Source = refCommit, baselineSourceBaselineRef
	case crHead != "":
		info.Commit, info.Source = crHead, baselineSourceLatestAcceptedCR
	default:
		roots, rerr := rootCommits(ctx, root, head)
		if rerr != nil {
			return info, rerr
		}
		if len(roots) == 0 {
			return info, &gateError{
				RuleID:  ruleREV002,
				Path:    ".git",
				Message: "git rev-list --max-parents=0 HEAD 没有返回根提交，无法确定基线",
				FixSteps: []string{
					"检查 git 仓库历史；提交基线或在 guards.review.baselineRef 显式指定基线提交/tag",
					"重跑 truss run -workflow default .",
				},
			}
		}
		if len(roots) > 1 {
			return info, &gateError{
				RuleID:  ruleREV002,
				Path:    ".git",
				Message: fmt.Sprintf("HEAD 历史中有多个根提交（%s），无法自动确定基线", strings.Join(shortSHAs(roots), "、")),
				FixSteps: []string{
					"整理为单一根提交历史（合并/变基），或在 truss.project/architecture.json 的 guards.review.baselineRef 显式指定基线提交/tag",
					"重跑 truss run -workflow default .",
				},
			}
		}
		info.Commit, info.Source = roots[0], baselineSourceRootCommit
	}
	return info, nil
}

func shortSHAs(list []string) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		out = append(out, shortSHA(s))
	}
	return out
}

// changeUnit 是一个 diff 条目或未跟踪文件：重命名时 paths 同时保留旧/新路径；lines 为增删合计。
type changeUnit struct {
	paths  []string
	lines  int
	status string // R / M / ??（仅用于诊断）
}

// changeScope 是未评审改动范围及其大改阈值统计口径。
type changeScope struct {
	units         []changeUnit
	allPaths      []string // 排序去重的未评审改动路径（重命名含旧/新），用于敏感/决策路径与 devnote 关联检测
	allPathSet    map[string]bool
	untracked     []string // 排序的未跟踪文件
	reviewPaths   []string // 排除 excludePaths 后参与阈值统计的路径
	reviewLines   int      // 排除 excludePaths 后的增删行数
	totalLines    int      // 全部未评审改动的增删行数（含排除路径）
	excludedPaths []string // 命中 excludePaths 的路径
}

// normalizeRepoPath 统一 git 路径分隔符并去掉 ./ 前缀。
func normalizeRepoPath(p string) string {
	s := strings.ReplaceAll(p, "\\", "/")
	for strings.HasPrefix(s, "./") {
		s = s[2:]
	}
	return s
}

// collectChanges 计算 baseline..工作树 的未评审改动（含已暂存/未暂存 + 未跟踪文件）。
func collectChanges(ctx context.Context, root, baseline string) (*changeScope, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	diffRes, err := runGit(ctx, root, "diff", "--no-ext-diff", "--no-textconv", "--no-color", "-M", "--numstat", "-z", baseline)
	if err != nil {
		return nil, gitExecError(err)
	}
	if diffRes.exitCode != 0 {
		return nil, &gateError{
			RuleID:   ruleREV002,
			Path:     ".git",
			Message:  fmt.Sprintf("git diff --numstat %s 失败：%s", shortSHA(baseline), gitFailureDetail(diffRes)),
			FixSteps: gitFixSteps(),
		}
	}
	units, perr := parseNumstatZ(diffRes.stdout)
	if perr != nil {
		return nil, &gateError{
			RuleID:   ruleREV002,
			Path:     ".git",
			Message:  fmt.Sprintf("解析 git diff --numstat -z 输出失败：%v", perr),
			FixSteps: gitFixSteps(),
		}
	}

	statusRes, err := runGit(ctx, root, "status", "--porcelain", "--untracked-files=all", "-z")
	if err != nil {
		return nil, gitExecError(err)
	}
	if statusRes.exitCode != 0 {
		return nil, &gateError{
			RuleID:   ruleREV002,
			Path:     ".git",
			Message:  fmt.Sprintf("git status --porcelain --untracked-files=all -z 失败：%s", gitFailureDetail(statusRes)),
			FixSteps: gitFixSteps(),
		}
	}
	untracked, perr := parsePorcelainUntracked(statusRes.stdout)
	if perr != nil {
		return nil, &gateError{
			RuleID:   ruleREV002,
			Path:     ".git",
			Message:  fmt.Sprintf("解析 git status --porcelain -z 输出失败：%v", perr),
			FixSteps: gitFixSteps(),
		}
	}
	for _, p := range untracked {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		units = append(units, changeUnit{
			paths:  []string{p},
			lines:  countUntrackedLines(filepath.Join(root, filepath.FromSlash(p))),
			status: "??",
		})
	}
	return buildChangeScope(units, untracked), nil
}

// buildChangeScope 汇总路径集合并按排除集计算阈值统计；不修改 units。
func buildChangeScope(units []changeUnit, untracked []string) *changeScope {
	sc := &changeScope{units: units, allPathSet: map[string]bool{}, untracked: append([]string(nil), untracked...)}
	allSet := map[string]bool{}
	for _, u := range units {
		sc.totalLines += u.lines
		for _, p := range u.paths {
			allSet[p] = true
		}
	}
	sc.allPaths = sortedKeys(allSet)
	for _, p := range sc.allPaths {
		sc.allPathSet[p] = true
	}
	return sc
}

// applyExcludes 按 guards.review.excludePaths 计算阈值统计：仅当条目的任一（重命名：旧/新）路径
// 未被排除时才把该条目的行数计入 reviewLines；未排除的路径计入 reviewPaths。
func (sc *changeScope) applyExcludes(exclude []compiledGlob) {
	reviewSet := map[string]bool{}
	excludedSet := map[string]bool{}
	reviewLines := 0
	for _, u := range sc.units {
		reviewed := false
		for _, p := range u.paths {
			if _, excluded := matchesAny(exclude, p); excluded {
				excludedSet[p] = true
			} else {
				reviewSet[p] = true
				reviewed = true
			}
		}
		if reviewed {
			reviewLines += u.lines
		}
	}
	sc.reviewPaths = sortedKeys(reviewSet)
	sc.excludedPaths = sortedKeys(excludedSet)
	sc.reviewLines = reviewLines
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// parseNumstatZ 解析 `git diff --numstat -z`：
//
//	普通条目：`added<TAB>deleted<TAB>path<NUL>`
//	重命名：  `added<TAB>deleted<TAB><NUL>old<NUL>new<NUL>`
func parseNumstatZ(stdout []byte) ([]changeUnit, error) {
	tokens := strings.Split(string(stdout), "\x00")
	units := make([]changeUnit, 0, len(tokens)/2)
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if tok == "" {
			continue
		}
		parts := strings.SplitN(tok, "\t", 3)
		if len(parts) != 3 {
			return nil, fmt.Errorf("numstat 条目字段数不足：%q", tok)
		}
		added, aerr := parseNumstatCount(parts[0])
		deleted, derr := parseNumstatCount(parts[1])
		if aerr != nil || derr != nil {
			return nil, fmt.Errorf("numstat 行数非法：%q", tok)
		}
		path := parts[2]
		if path == "" {
			if i+2 >= len(tokens) {
				return nil, fmt.Errorf("重命名条目缺少旧/新路径")
			}
			oldPath := normalizeRepoPath(tokens[i+1])
			newPath := normalizeRepoPath(tokens[i+2])
			i += 2
			if oldPath == "" || newPath == "" {
				return nil, fmt.Errorf("重命名条目缺少旧/新路径")
			}
			units = append(units, changeUnit{paths: []string{oldPath, newPath}, lines: added + deleted, status: "R"})
			continue
		}
		p := normalizeRepoPath(path)
		if p == "" {
			return nil, fmt.Errorf("numstat 路径为空")
		}
		units = append(units, changeUnit{paths: []string{p}, lines: added + deleted, status: "M"})
	}
	return units, nil
}

func parseNumstatCount(s string) (int, error) {
	if s == "-" {
		return 0, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("非法行数 %q", s)
	}
	return n, nil
}

// parsePorcelainUntracked 解析 `git status --porcelain --untracked-files=all -z` 中 `??` 条目。
// 重命名/复制条目后面还有一个原路径字段，需要一并跳过。
func parsePorcelainUntracked(stdout []byte) ([]string, error) {
	fields := strings.Split(string(stdout), "\x00")
	seen := map[string]bool{}
	for i := 0; i < len(fields); i++ {
		e := fields[i]
		if e == "" {
			continue
		}
		if len(e) < 3 || e[2] != ' ' {
			return nil, fmt.Errorf("porcelain 条目格式非法：%q", e)
		}
		xy := e[:2]
		p := normalizeRepoPath(e[3:])
		if strings.ContainsAny(xy, "RC") {
			i++
			if i >= len(fields) || fields[i] == "" {
				return nil, fmt.Errorf("porcelain 重命名条目缺少原路径：%q", e)
			}
		}
		if xy == "??" {
			if p == "" {
				return nil, fmt.Errorf("porcelain 未跟踪路径为空")
			}
			seen[p] = true
		}
	}
	return sortedKeys(seen), nil
}

// countUntrackedLines 统计未跟踪文件的新增行数（与 git 的“未跟踪文件整体视为新增”一致）。
// 非普通文件或二进制（前 8000 字节含 NUL）按 0 行计；读取失败不阻塞门禁（按 0 行、仍计文件数）。
func countUntrackedLines(path string) int {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return 0
	}
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 32*1024)
	buf := make([]byte, 32*1024)
	lines := 0
	total := 0
	checkedBinary := false
	probed := 0
	last := byte(0)
	any := false
	for {
		n, rerr := r.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			if !checkedBinary {
				probe := chunk
				if remaining := 8000 - probed; len(probe) > remaining {
					probe = probe[:remaining]
				}
				if bytes.IndexByte(probe, 0) >= 0 {
					return 0
				}
				probed += len(probe)
				if probed >= 8000 {
					checkedBinary = true
				}
			}
			lines += bytes.Count(chunk, []byte{'\n'})
			last = chunk[n-1]
			any = true
			total += n
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				break
			}
			return 0
		}
	}
	if !any || total == 0 {
		return 0
	}
	if last != '\n' {
		lines++
	}
	return lines
}
