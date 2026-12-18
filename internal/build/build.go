// 本文件（build.go）：调用 Go 工具链编译插件，再把产物交给 assemble 打包。
//
// 用 exec.Command 而不是链接 go/build 包：工具链可能是下载来的，路径由调用方决定；编译前清掉 GOROOT，避免配错标准库。
//
// truss: v2.0.0-alpha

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

	// WorkRoot 是编译临时目录的父目录；为空时用系统临时目录。
	// 在受限环境（%TEMP% 不可写）里必须显式指定。
	WorkRoot string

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
	workRoot := opts.WorkRoot
	if workRoot != "" {
		// 必须绝对化：go build 的 -o 是相对 cmd.Dir（插件源码目录）解析的，
		// 相对路径会让产物落到源码目录里，随后按 cwd 读又找不到。
		if abs, absErr := filepath.Abs(workRoot); absErr == nil {
			workRoot = abs
		}
		if err := os.MkdirAll(workRoot, 0o755); err != nil {
			return Result{}, fmt.Errorf("build: 创建临时目录失败: %w", err)
		}
	}
	tmp, err := os.MkdirTemp(workRoot, "truss-build-*")
	if err != nil {
		return Result{}, fmt.Errorf("build: 创建临时目录失败: %w", err)
	}
	defer os.RemoveAll(tmp)

	artifact := filepath.Join(tmp, artifactName(opts.Target))

	// wasm 目标在上面的入口检查里已经被拒绝，这里只剩 exec 路径（CR-089）。
	args := []string{"build", "-trimpath", "-buildvcs=false", "-o", artifact, "."}

	cmd := exec.CommandContext(ctx, goBin, args...)
	cmd.Dir = opts.Dir
	cmd.Env = append(envFor(goBin), "GOOS="+runtime.GOOS, "GOARCH="+runtime.GOARCH)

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

	// 构建期是唯一能看到源码的时机：把用到的能力扫出来写进 observed（CR-067）。
	caps, scanErr := ScanCapabilities(opts.Dir)
	if scanErr != nil {
		caps = nil // 扫描失败保持"未扫描"，Gate 会标 unverified
	}
	manifestJSON, archive, err := AssembleWith(metaRaw, data, opts.Target, toolchain, caps)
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
