package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/TimeOoout/truss/internal/build"
	"github.com/TimeOoout/truss/internal/toolchain"
)

// runBuild 实现 `truss build` 子命令。
//
// 做成子命令而不是另一个 exe：产物仍然只有一个二进制，
// 也避免用户装完框架还要再找"编译器在哪"。
func runBuild(args []string) int {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	target := fs.String("target", build.TargetWASM, "构建目标：wasm 或 exec")
	out := fs.String("out", "", "输出目录（默认是源码目录）")
	goBin := fs.String("go", "", "go 命令路径（默认用托管工具链，取不到则退回 PATH）")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	dir := fs.Arg(0)
	if dir == "" {
		dir = "."
	}

	// 没指定 --go 时优先用托管工具链；拿不到（未内置哈希/下载失败）
	// 就退回 PATH 里的 go——构建能用比"必须走托管"更重要。
	if *goBin == "" {
		if managed, err := managedGo(context.Background()); err == nil {
			*goBin = managed
		} else {
			fmt.Fprintln(os.Stderr, "提示: 托管工具链不可用，改用 PATH 中的 go（"+err.Error()+"）")
			*goBin = "go"
		}
	}

	res, err := build.Build(context.Background(), build.Options{
		Dir:      dir,
		Target:   *target,
		OutDir:   *out,
		GoBinary: *goBin,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss build:", err)
		return 1
	}

	fmt.Printf("插件包: %s\n", res.ArchivePath)
	fmt.Printf("清单:   %s\n", res.ManifestPath)
	fmt.Printf("产物:   sha256 %s\n", res.Hash)
	return 0
}

// managedGo 尝试用框架托管的工具链。
//
// 哈希未内置或下载失败时返回错误，由调用方退回 PATH。
func managedGo(ctx context.Context) (string, error) {
	goos, goarch := toolchain.HostOSArch()
	a, err := toolchain.Pinned(goos, goarch)
	if err != nil {
		return "", err
	}

	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return toolchain.Ensure(ctx, filepath.Join(cache, "truss", "toolchains"), a, nil)
}
