// 本文件（build.go）：调用 Go 工具链编译插件，再把产物交给 assemble 打包。
//
// 用 exec.Command 而不是链接 go/build 包：工具链可能是下载来的，路径由调用方决定；编译前清掉 GOROOT，避免配错标准库。
//
// truss: v1.0.9-beta.5

package build

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Options 是一次构建的输入。
type Options struct {
	// Dir 是源码目录，必须包含 plugin.json 与 main 包。
	Dir string

	// Target 是 wasm 或 exec。
	Target string

	// OutDir 是插件包输出目录，默认与 Dir 同级。
	OutDir string

	// GoBinary 是 go 命令路径。空值表示用 PATH 里的 go。
	// M7 的第二部分会换成"框架下载并校验过的工具链"。
	GoBinary string
}

// Result 是一次构建的结果。
type Result struct {
	ArchivePath  string // 生成的插件包路径
	ManifestPath string // 生成的清单路径（解包后使用）
	Hash         string // 产物 sha256
}

// Build 调用工具链编译，再合成插件包。
func Build(ctx context.Context, opts Options) (Result, error) {
	if opts.Dir == "" {
		return Result{}, fmt.Errorf("build: 缺少源码目录")
	}
	// wasm 目标暂时不可用：sdk.Serve 的 wasip1 实现属于 M10。
	// 明确拒绝，而不是让用户编译出一个"能装但跑不起来"的插件。
	if opts.Target == TargetWASM {
		return Result{}, fmt.Errorf("build: wasm 目标暂不可用（sdk 的 wasip1 支持在 M10 提供），请使用 --target=exec")
	}
	goBin := opts.GoBinary
	if goBin == "" {
		goBin = "go"
	}

	metaRaw, err := os.ReadFile(filepath.Join(opts.Dir, "plugin.json"))
	if err != nil {
		return Result{}, fmt.Errorf("build: 读取 plugin.json 失败: %w", err)
	}

	// 产物先落到临时目录：编译失败时不会在用户目录里留下半个文件。
	tmp, err := os.MkdirTemp("", "truss-build-*")
	if err != nil {
		return Result{}, fmt.Errorf("build: 创建临时目录失败: %w", err)
	}
	defer os.RemoveAll(tmp)

	artifact := filepath.Join(tmp, artifactName(opts.Target))

	args := []string{"build", "-trimpath", "-o", artifact}
	if opts.Target == TargetWASM {
		// WASI 目标：无 cgo，纯静态模块。
		args = append(args, ".")
	} else {
		args = append(args, ".")
	}

	cmd := exec.CommandContext(ctx, goBin, args...)
	cmd.Dir = opts.Dir
	cmd.Env = envFor(goBin)
	if opts.Target == TargetWASM {
		cmd.Env = append(cmd.Env, "GOOS=wasip1", "GOARCH=wasm")
	} else {
		cmd.Env = append(cmd.Env, "GOOS="+runtime.GOOS, "GOARCH="+runtime.GOARCH)
	}

	if out, err := cmd.CombinedOutput(); err != nil {
		return Result{}, fmt.Errorf("build: 编译失败: %v\n%s", err, strings.TrimSpace(string(out)))
	}

	data, err := os.ReadFile(artifact)
	if err != nil {
		return Result{}, fmt.Errorf("build: 读取产物失败: %w", err)
	}

	toolchain := "go"
	if out, err := exec.CommandContext(ctx, goBin, "env", "GOVERSION").Output(); err == nil {
		toolchain = strings.TrimSpace(string(out))
	}

	manifestJSON, archive, err := Assemble(metaRaw, data, opts.Target, toolchain)
	if err != nil {
		return Result{}, err
	}

	outDir := opts.OutDir
	if outDir == "" {
		outDir = opts.Dir
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return Result{}, fmt.Errorf("build: 创建输出目录失败: %w", err)
	}

	// 不带参数时 opts.Dir 是 "."：Base(".") + Ext(".") 会把名字削成空，
	// 产物变成 "-exec.zip"（CR-078）。先转成绝对路径再取文件名。
	dirForName := opts.Dir
	if abs, err := filepath.Abs(dirForName); err == nil {
		dirForName = abs
	}
	base := strings.TrimSuffix(filepath.Base(dirForName), filepath.Ext(dirForName))
	if base == "" || base == "." || base == string(os.PathSeparator) {
		base = "plugin"
	}
	archivePath := filepath.Join(outDir, base+"-"+opts.Target+".zip")
	if err := os.WriteFile(archivePath, archive, 0o644); err != nil {
		return Result{}, fmt.Errorf("build: 写插件包失败: %w", err)
	}

	manifestPath := filepath.Join(outDir, base+"-manifest.json")
	if err := os.WriteFile(manifestPath, manifestJSON, 0o644); err != nil {
		return Result{}, fmt.Errorf("build: 写清单失败: %w", err)
	}

	sum, err := sha256Hex(data)
	if err != nil {
		return Result{}, err
	}

	return Result{ArchivePath: archivePath, ManifestPath: manifestPath, Hash: sum}, nil
}

func artifactName(target string) string {
	if target == TargetWASM {
		return "plugin.wasm"
	}
	return "plugin.exe"
}

func sha256Hex(b []byte) (string, error) {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// envFor 构造子进程环境。
//
// 用托管工具链时必须清掉 GOROOT 等变量：它们会指向另一份 Go，
// 让下载下来的 go 用错标准库，报错信息还会完全误导。
func envFor(goBin string) []string {
	env := make([]string, 0, len(os.Environ())+3)
	for _, kv := range os.Environ() {
		// 只清 GOROOT：它一定指向"另一份 Go"，留着会让下载的 go 用错标准库。
		// GOPATH/GOCACHE 等反而要保留——它们通常已被用户配置到可写目录，
		// 清掉会让 go 回退到 %USERPROFILE%，在受限环境里直接写失败。
		if strings.HasPrefix(kv, "GOROOT=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "CGO_ENABLED=0")
}
