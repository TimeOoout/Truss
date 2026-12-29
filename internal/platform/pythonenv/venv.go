// 本文件（venv.go）：M11 Python 依赖自检与每插件 venv（pip/uv）。
//
// 声明 manifest.declared.python = {requiresPython, dependencies}：
//   - requiresPython 用简单版本约束在启动前检查；
//   - dependencies 非空时在 <data>/.venv/<name>-<version> 创建独立 venv（以插件名+版本隔离），
//     用 pip（或可用时的 uv）安装 requirements 文件里的项，随后 `venvPy -m pip check` 自检；
//   - venv 里写 .truss-venv.json 记录 Python 版本 + requirements 哈希；一致时跳过重建但每次启动仍做 pip check；
//   - embeddable Python 不含 venv/pip：创建失败时返回明确错误，提示用完整 Python + TRUSS_PYTHON。
//
// truss: v2.7.4-alpha
package pythonenv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	trussruntime "github.com/TimeOoout/truss/internal/platform/runtime"
)

type pythonVenvStamp struct {
	PythonVersion string `json:"pythonVersion"`
	Requirements  string `json:"requirements"`
}

func pythonVenvDir(dataRoot, name, version string) string {
	return filepath.Join(dataRoot, ".venv", name+"-"+version)
}

func pythonVenvPython(dir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(dir, "Scripts", "python.exe")
	}
	return filepath.Join(dir, "bin", "python")
}

func requirementsHash(deps []string) string {
	d := append([]string(nil), deps...)
	sort.Strings(d)
	sum := sha256.Sum256([]byte(strings.Join(d, "\n")))
	return hex.EncodeToString(sum[:])
}

func parsePythonVersion(s string) ([3]int, error) {
	var v [3]int
	parts := strings.Split(strings.TrimSpace(s), ".")
	if len(parts) < 1 || len(parts) > 3 {
		return v, fmt.Errorf("版本号 %q 必须形如 X、X.Y 或 X.Y.Z", s)
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, fmt.Errorf("版本号 %q 含非数字段", s)
		}
		v[i] = n
	}
	return v, nil
}

func comparePythonVersion(a, b [3]int) int {
	for i := 0; i < 3; i++ {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	return 0
}

// pythonVersionSatisfies 检查简单约束（>=,<=,==,!=,>,< 与 ~=），逗号是 AND。
func pythonVersionSatisfies(have string, constraint string) (bool, error) {
	hv, err := parsePythonVersion(have)
	if err != nil {
		return false, err
	}
	constraint = strings.TrimSpace(constraint)
	if constraint == "" {
		return true, nil
	}
	for _, clause := range strings.Split(constraint, ",") {
		clause = strings.TrimSpace(clause)
		if clause == "" {
			continue
		}
		op := ""
		for _, cand := range []string{">=", "<=", "==", "!=", "~=", ">", "<"} {
			if strings.HasPrefix(clause, cand) {
				op = cand
				break
			}
		}
		if op == "" {
			op = "=="
		}
		sv, err := parsePythonVersion(strings.TrimSpace(strings.TrimPrefix(clause, op)))
		if err != nil {
			return false, err
		}
		cmp := comparePythonVersion(hv, sv)
		ok := false
		switch op {
		case ">=":
			ok = cmp >= 0
		case "<=":
			ok = cmp <= 0
		case "==":
			ok = cmp == 0
		case "!=":
			ok = cmp != 0
		case ">":
			ok = cmp > 0
		case "<":
			ok = cmp < 0
		case "~=":
			// ~=X.Y 表示 >=X.Y,<X+1；~=X.Y.Z 表示 >=X.Y.Z,<X.Y+1
			upper := sv
			if strings.Count(strings.TrimSpace(strings.TrimPrefix(clause, op)), ".") >= 2 {
				upper[1]++
				upper[2] = 0
			} else {
				upper[0]++
				upper[1], upper[2] = 0, 0
			}
			ok = cmp >= 0 && comparePythonVersion(hv, upper) < 0
		}
		if !ok {
			return false, nil
		}
	}
	return true, nil
}

func runPythonCommand(ctx context.Context, timeout time.Duration, bin string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, bin, args...)
	trussruntime.HideConsole(cmd)
	out, err := cmd.CombinedOutput()
	s := strings.TrimSpace(string(out))
	if err != nil {
		if errors.Is(cctx.Err(), context.DeadlineExceeded) {
			return s, fmt.Errorf("命令超时（%s）: %v", timeout, err)
		}
		return s, fmt.Errorf("%v: %s", err, s)
	}
	return s, nil
}

// pythonEnvWithTemp 把 TEMP/TMP/TMPDIR 指到一个可写目录：受限宿主里继承的临时目录可能让 ensurepip/pip 写失败。
func pythonEnvWithTemp(tmpDir string) []string {
	out := make([]string, 0, len(os.Environ())+3)
	for _, kv := range os.Environ() {
		k := strings.ToUpper(strings.SplitN(kv, "=", 2)[0])
		if k == "TEMP" || k == "TMP" || k == "TMPDIR" || k == "TRUSS_INSECURE" || k == "TRUSS_HOST_TOKEN" || k == "TRUSS_HOST_ADDR" || k == "TRUSS_PLUGIN_CONFIG" {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "TEMP="+tmpDir, "TMP="+tmpDir, "TMPDIR="+tmpDir, "UV_CACHE_DIR="+tmpDir)
}

func runPythonCommandWithTemp(ctx context.Context, timeout time.Duration, tmpDir, bin string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, bin, args...)
	cmd.Env = pythonEnvWithTemp(tmpDir)
	trussruntime.HideConsole(cmd)
	out, err := cmd.CombinedOutput()
	s := strings.TrimSpace(string(out))
	if err != nil {
		if errors.Is(cctx.Err(), context.DeadlineExceeded) {
			return s, fmt.Errorf("命令超时（%s）: %v", timeout, err)
		}
		return s, fmt.Errorf("%v: %s", err, s)
	}
	return s, nil
}

func pythonVersion(ctx context.Context, bin string) (string, error) {
	out, err := runPythonCommand(ctx, 20*time.Second, bin, "-c", "import sys; print('%d.%d.%d' % sys.version_info[:3])")
	if err != nil {
		return "", fmt.Errorf("读取 Python 版本失败: %w", err)
	}
	return strings.TrimSpace(out), nil
}

func checkPythonVersion(ctx context.Context, bin, constraint string) (string, error) {
	ver, err := pythonVersion(ctx, bin)
	if err != nil {
		return "", err
	}
	ok, err := pythonVersionSatisfies(ver, constraint)
	if err != nil {
		return ver, fmt.Errorf("requiresPython 约束 %q 非法: %w", constraint, err)
	}
	if !ok {
		return ver, fmt.Errorf("Python 版本 %s 不满足 requiresPython %q", ver, constraint)
	}
	return ver, nil
}

func findUV() string {
	// 只在显式设置 TRUSS_UV 时用 uv；PATH 里碰巧装了 uv 不自动切换（其缓存/解释器探测在受限环境可能不可用），
	// 默认用 base Python 的 pip --python 安装，行为更可预测。
	return strings.TrimSpace(os.Getenv("TRUSS_UV"))
}

// venvPipCheck 用 base 的 pip --python（或 uv pip check）检查 venv 的依赖一致性。
func venvPipCheck(ctx context.Context, base, venvPy, tmpDir string) error {
	if uv := findUV(); uv != "" {
		if out, err := runPythonCommandWithTemp(ctx, 90*time.Second, tmpDir, uv, "pip", "check", "--python", venvPy); err != nil {
			return fmt.Errorf("%v\n%s", err, out)
		}
		return nil
	}
	if out, err := runPythonCommandWithTemp(ctx, 90*time.Second, tmpDir, base, "-m", "pip", "--python", venvPy, "check"); err != nil {
		return fmt.Errorf("%v\n%s", err, out)
	}
	return nil
}

// preparePythonRuntime 执行 Python 版本检查并在声明了 dependencies 时保证每插件 venv 已就绪。
// 返回实际用于启动插件的解释器（无依赖时就是 base）。
func (c Config) PrepareRuntime(ctx context.Context, name string, m *manifest.Manifest, base string) (string, error) {
	spec := m.Declared.Python
	constraint := ""
	if spec != nil {
		constraint = spec.RequiresPython
	}
	ver, err := checkPythonVersion(ctx, base, constraint)
	if err != nil {
		return "", err
	}
	if spec == nil || len(spec.Dependencies) == 0 {
		return base, nil
	}
	for _, dep := range spec.Dependencies {
		d := strings.TrimSpace(dep)
		if d == "" || strings.HasPrefix(d, "-") || strings.ContainsAny(d, "\r\n") {
			return "", fmt.Errorf("python.dependencies 含非法项 %q（不允许空项、换行或 pip 选项）", dep)
		}
	}
	dataRoot := c.DataRoot
	if dataRoot == "" {
		dataRoot = "."
	}
	venvDir := pythonVenvDir(dataRoot, name, m.Declared.Version)
	// 上次在 rename(old→.old) 后崩溃：入口自愈，把 .old 恢复成正式 venv。
	if _, err := os.Stat(venvDir); os.IsNotExist(err) {
		if _, oerr := os.Stat(venvDir + ".old"); oerr == nil {
			if rerr := os.Rename(venvDir+".old", venvDir); rerr != nil {
				return "", fmt.Errorf("恢复上次崩溃残留的 .old venv 失败: %w", rerr)
			}
		}
	} else if _, oerr := os.Stat(venvDir + ".old"); oerr == nil {
		// 上次已成功切换到新 venv 但没来得及删 .old：清理旧环境。
		if rerr := os.RemoveAll(venvDir + ".old"); rerr != nil {
			return "", fmt.Errorf("清理旧 venv .old 失败: %w", rerr)
		}
	}
	venvPy := pythonVenvPython(venvDir)
	reqHash := requirementsHash(spec.Dependencies)
	stampPath := filepath.Join(venvDir, ".truss-venv.json")
	want := pythonVenvStamp{PythonVersion: ver, Requirements: reqHash}

	// 已存在且 stamp 一致：仍做 pip check 自检；自检失败则重建。
	if _, statErr := os.Stat(venvPy); statErr == nil {
		raw, rerr := os.ReadFile(stampPath)
		var old pythonVenvStamp
		if rerr == nil && json.Unmarshal(raw, &old) == nil && old == want {
			if cerr := venvPipCheck(ctx, base, venvPy, filepath.Join(filepath.Dir(venvDir), ".tmp")); cerr == nil {
				return venvPy, nil
			}
		}
	}

	// 新 venv 先建在 .new 目录，全部成功后再替换旧 venv：pip/网络/自检失败不破坏已有可用环境。
	newDir := venvDir + ".new"
	stampPath = filepath.Join(newDir, ".truss-venv.json")
	venvPy = pythonVenvPython(newDir)
	if err := os.RemoveAll(newDir); err != nil {
		return "", fmt.Errorf("清理旧 venv 临时目录失败: %w", err)
	}
	defer os.RemoveAll(newDir)
	if err := os.MkdirAll(filepath.Dir(venvDir), 0o755); err != nil {
		return "", err
	}
	tmpDir := filepath.Join(filepath.Dir(venvDir), ".tmp")
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		return "", err
	}
	if out, err := runPythonCommandWithTemp(ctx, 2*time.Minute, tmpDir, base, "-m", "venv", "--without-pip", newDir); err != nil {
		return "", fmt.Errorf("创建 Python venv 失败（%v）；需要带 venv/pip 的完整 Python，请设置 TRUSS_PYTHON（embeddable 包不含 venv/pip）: %s", err, out)
	}
	if _, err := os.Stat(venvPy); err != nil {
		return "", fmt.Errorf("venv 创建后找不到解释器 %s", venvPy)
	}

	// 写 requirements 临时文件（放在 venv 的 .tmp 下，避免宿主受限 TEMP 里子进程读不到）。
	reqPath := filepath.Join(tmpDir, "requirements.txt")
	if err := os.WriteFile(reqPath, []byte(strings.Join(spec.Dependencies, "\n")+"\n"), 0o644); err != nil {
		return "", err
	}
	defer os.Remove(reqPath)

	// 优先 TRUSS_UV / PATH 的 uv；否则用 base 解释器的 pip --python 安装进 venv（venv 用 --without-pip 创建，
	// 不依赖 ensurepip；embeddable 无 venv 仍会在上一步给出明确错误）。
	if uv := findUV(); uv != "" {
		if out, err := runPythonCommandWithTemp(ctx, 10*time.Minute, tmpDir, uv, "pip", "install", "--python", venvPy, "-r", reqPath); err != nil {
			return "", fmt.Errorf("uv 安装 Python 依赖失败: %w\n%s", err, out)
		}
	} else {
		if out, err := runPythonCommandWithTemp(ctx, 10*time.Minute, tmpDir, base, "-m", "pip", "--python", venvPy, "install", "--disable-pip-version-check", "--no-input", "-r", reqPath); err != nil {
			return "", fmt.Errorf("pip 安装 Python 依赖失败: %w\n%s", err, out)
		}
	}
	if err := venvPipCheck(ctx, base, venvPy, tmpDir); err != nil {
		return "", fmt.Errorf("Python 依赖自检（pip check）失败: %w", err)
	}
	raw, _ := json.Marshal(want)
	if err := os.WriteFile(stampPath, raw, 0o644); err != nil {
		return "", fmt.Errorf("写 venv stamp 失败: %w", err)
	}
	// 原子替换：旧 venv 先 rename 到 .old；若新目录 rename 失败则恢复旧目录。
	if _, statErr := os.Stat(venvDir); statErr == nil {
		oldDir := venvDir + ".old"
		_ = os.RemoveAll(oldDir)
		if err := os.Rename(venvDir, oldDir); err != nil {
			return "", fmt.Errorf("切换 venv 失败（保留旧环境）: %w", err)
		}
		if err := os.Rename(newDir, venvDir); err != nil {
			if rbErr := os.Rename(oldDir, venvDir); rbErr != nil {
				return "", fmt.Errorf("切换 venv 失败且恢复旧环境失败: 新目录错误 %v / 恢复错误 %v", err, rbErr)
			}
			return "", fmt.Errorf("切换 venv 失败（已恢复旧环境）: %w", err)
		}
		_ = os.RemoveAll(oldDir)
	} else if err := os.Rename(newDir, venvDir); err != nil {
		return "", fmt.Errorf("落盘 venv 失败: %w", err)
	}
	return pythonVenvPython(venvDir), nil
}
