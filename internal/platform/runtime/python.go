// 本文件（python.go）：Python 脚本插件运行时（M11 第一版，基于 Exec 子进程 + stdlib HTTP SDK）。
//
// 机制：manifest mode=python、runtime.command=<脚本文件名>；宿主找用户 Python 解释器（TRUSS_PYTHON 或 PATH 的
// python3/python），以 `python <脚本> <runtime.args...>` 启动子进程。脚本必须向 stdout 打印 TRUSS_ADDR=<host:port>
// 并实现 /health 与 /call（Python SDK 的 serve() 做了这件事）；其余（令牌/能力/插件调用）与 exec 相同。
// venv/依赖安装与自检在 app.python_venv（M11）；解释器查找会实际试跑候选以跳过 Windows Store alias。
//
// truss: v2.7.4-alpha
package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// PythonCommand 返回用于启动 Python 插件的解释器路径。
// 优先级：TRUSS_PYTHON 环境变量 > PATH 中的 python3 / python / py（Windows 的 py 加 -3）。
func PythonCommand() (string, []string, error) {
	if v := strings.TrimSpace(os.Getenv("TRUSS_PYTHON")); v != "" {
		return v, pythonPreArgs(v), nil
	}
	if p, err := PythonOnPath(); err == nil {
		return p, pythonPreArgs(p), nil
	}
	if p, err := exec.LookPath("py"); err == nil {
		return p, []string{"-3"}, nil
	}
	return "", nil, errors.New("runtime: 找不到 Python 解释器（设置 TRUSS_PYTHON 或 PATH 中的 python）")
}

// PythonOnPath 只在 PATH 查找 python3/python（不含 TRUSS_PYTHON、不含 py 启动器）。
// 找到后实际试跑 `-c import sys`：Windows 的 Microsoft Store alias 会让 LookPath 成功但执行失败，
// 直接返回它会让宿主误以为已有 Python 而跳过自动下载。
func PythonOnPath() (string, error) {
	// 不只取 LookPath 的第一个命中：PATH 上 python3 可能是坏别名，继续试其它同名/后面的 python。
	for _, p := range pythonPathCandidates() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		probe := exec.CommandContext(ctx, p, "-c", "import sys; sys.exit(0)")
		HideConsole(probe)
		err := probe.Run()
		cancel()
		if err == nil {
			return p, nil
		}
	}
	return "", errors.New("runtime: PATH 中没有可用的 python3/python")
}

func pythonPathCandidates() []string {
	dirs := filepath.SplitList(os.Getenv("PATH"))
	exts := []string{""}
	if runtime.GOOS == "windows" {
		for _, e := range filepath.SplitList(os.Getenv("PATHEXT")) {
			if e != "" {
				exts = append(exts, strings.ToLower(e))
			}
		}
		if len(exts) == 1 {
			exts = append(exts, ".exe")
		}
	}
	seen := map[string]bool{}
	var out []string
	for _, name := range []string{"python3", "python"} {
		for _, dir := range dirs {
			if strings.TrimSpace(dir) == "" {
				continue
			}
			for _, ext := range exts {
				p := filepath.Join(dir, name+ext)
				key := strings.ToLower(p)
				if seen[key] {
					continue
				}
				seen[key] = true
				if st, err := os.Stat(p); err == nil && !st.IsDir() {
					out = append(out, p)
				}
			}
		}
	}
	return out
}

func pythonPreArgs(interp string) []string {
	base := strings.ToLower(filepath.Base(interp))
	if base == "py" || base == "py.exe" {
		return []string{"-3"}
	}
	return nil
}

// NewPythonFromManifest 构造 Python 脚本插件运行时。返回的 Exec 子进程工作目录为插件目录，
// 因此 runtime.command 只需是插件目录内的脚本文件名（manifest M-005 的 bare-command 限制）。
func NewPythonFromManifest(m *manifest.Manifest, opts ...ExecOption) (*Exec, error) {
	return NewPythonFromManifestWithInterpreter(m, "", opts...)
}

// NewPythonFromManifestWithInterpreter 用指定解释器构造 Python 运行时；interpreter 为空时按
// TRUSS_PYTHON > PATH python3/python > py -3 的顺序查找。
func NewPythonFromManifestWithInterpreter(m *manifest.Manifest, interpreter string, opts ...ExecOption) (*Exec, error) {
	if m.Declared.Mode != manifest.ModePython {
		return nil, fmt.Errorf("runtime: 清单模式是 %q，不是 python", m.Declared.Mode)
	}
	script := strings.TrimSpace(m.Declared.Runtime.Command)
	if script == "" {
		return nil, errors.New("runtime: python 插件缺少 runtime.command（脚本文件名）")
	}
	if script != filepath.Base(script) || strings.Contains(script, "..") || strings.ContainsAny(script, "/\\") {
		return nil, errors.New("runtime: python 脚本名必须是插件目录内的纯文件名")
	}
	var py string
	var preArgs []string
	if strings.TrimSpace(interpreter) != "" {
		py = strings.TrimSpace(interpreter)
		if !filepath.IsAbs(py) {
			if lp, lerr := exec.LookPath(py); lerr == nil {
				py = lp
			}
		}
		preArgs = pythonPreArgs(py)
	} else {
		var err error
		py, preArgs, err = PythonCommand()
		if err != nil {
			return nil, err
		}
	}
	args := append([]string{}, preArgs...)
	// 通过 runpy 启动脚本：把脚本所在目录放进 sys.path（embeddable Python 的 ._pth 会忽略 PYTHONPATH 且不自动加脚本目录，
	// 否则 zip 里的 truss_sdk.py 无法 import）；sys.argv 恢复为 [脚本, runtime.args...]。
	const launcher = "import runpy,sys,os; sys.path.insert(0,os.path.dirname(os.path.abspath(sys.argv[1]))); sys.argv=sys.argv[1:]; runpy.run_path(sys.argv[0], run_name='__main__')"
	args = append(args, "-c", launcher, script)
	args = append(args, m.Declared.Runtime.Args...)
	opts = append(opts, WithExternalCommand()) // 解释器在 PATH/TRUSS_PYTHON，允许位于插件目录外
	e, err := NewExec(py, args, opts...)
	if err != nil {
		return nil, err
	}
	if ms := m.Declared.Runtime.Health.TimeoutMs; ms > 0 {
		e.healthTimeout = time.Duration(ms) * time.Millisecond
	}
	e.healthType = m.Declared.Runtime.Health.Type
	e.healthTool = m.Declared.Runtime.Health.Tool
	e.env = append(e.env,
		"TRUSS_PLUGIN_NAME="+m.Declared.Name,
		"TRUSS_PLUGIN_VERSION="+m.Declared.Version,
	)
	return e, nil
}

var _ = filepath.Separator
