// 本文件（build.go）：`truss build` 子命令。
//
// 做成子命令而不是第二个 exe：产物只有一个二进制；托管工具链取不到时退回 PATH，保证“能用”优先于“必须走托管”。
//
// truss: v2.6.1-alpha

package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/internal/platform/build"
	"github.com/TimeOoout/truss/internal/platform/toolchain"
)

// runBuild 实现 `truss build` 子命令。
func runBuild(args []string) int {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	target := fs.String("target", build.TargetExec, "构建目标：exec、wasm 或 python")
	out := fs.String("out", "", "输出目录（默认 .truss/.temp）")
	work := fs.String("work", "", "编译临时目录（默认 .truss/.temp/.work）")
	goBin := fs.String("go", "", "go 命令路径（仅 exec/wasm；默认用托管工具链，取不到则退回 PATH）")
	dataDir := fs.String("data", "", "Truss 数据目录（默认 defaultDataDir；托管 Go 工具链位于 <data>/.toolchain）")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	dir := fs.Arg(0)
	if dir == "" {
		dir = "."
	}

	if *out == "" {
		*out = filepath.Join(".", ".truss", ".temp")
	}
	if *work == "" {
		*work = filepath.Join(".", ".truss", ".temp", ".work")
	}
	resolvedDataDir := effectiveDataDir(*dataDir)

	// Ctrl+C 要能中断下载/编译：把信号接进 ctx（CR-089）。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	// 只有 Go 目标（exec/wasm）才需要 Go 工具链；python 目标直接打包，
	// 不能因为“顺手准备 Go”触发托管下载。
	if buildTargetNeedsGo(*target) && *goBin == "" {
		if managed, err := managedGo(ctx, resolvedDataDir); err == nil {
			*goBin = managed
		} else {
			fmt.Fprintln(os.Stderr, "提示: 托管工具链不可用，改用 PATH 中的 go（"+err.Error()+"）")
			*goBin = "go"
		}
	}

	res, err := build.Build(ctx, build.Options{
		Dir:      dir,
		Target:   *target,
		OutDir:   *out,
		GoBinary: *goBin,
		WorkRoot: *work,
	})
	if err != nil {
		// Build 的错误已经带 "build:" 前缀，别叠成 "truss build: build: ..."（CR-089）。
		msg := err.Error()
		if !strings.HasPrefix(msg, "build:") {
			msg = "truss build: " + msg
		}
		fmt.Fprintln(os.Stderr, msg)
		return 1
	}

	fmt.Printf("插件包: %s\n", res.ArchivePath)
	fmt.Printf("清单:   %s\n", res.ManifestPath)
	fmt.Printf("产物:   sha256 %s\n", res.Hash)
	return 0
}

// buildTargetNeedsGo 只对真正调用 Go 编译器的目标返回 true。
func buildTargetNeedsGo(target string) bool {
	return target == build.TargetExec || target == build.TargetWASM
}

// managedGoRoot：TRUSS_TOOLCHAIN_DIR 显式覆盖 > <data>/.toolchain。
// 与宿主 app 的 toolchainRoot 一致，不再依赖 cwd。
func managedGoRoot(dataDir string) string {
	if root := strings.TrimSpace(os.Getenv("TRUSS_TOOLCHAIN_DIR")); root != "" {
		return root
	}
	return filepath.Join(dataDir, ".toolchain")
}

// managedGo 尝试用框架托管的工具链（<data>/.toolchain）。
func managedGo(ctx context.Context, dataDir string) (string, error) {
	goos, goarch := toolchain.HostOSArch()
	a, err := toolchain.Pinned(goos, goarch)
	if err != nil {
		return "", err
	}

	root := managedGoRoot(dataDir)
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	return toolchain.Ensure(ctx, root, a, nil)
}
