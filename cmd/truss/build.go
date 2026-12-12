// 本文件（build.go）：`truss build` 子命令。
//
// 做成子命令而不是第二个 exe：产物只有一个二进制；托管工具链取不到时退回 PATH，保证“能用”优先于“必须走托管”。
//
// truss: v1.0.9-beta.4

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
func runBuild(args []string) int {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	target := fs.String("target", build.TargetExec, "构建目标：exec 或 wasm（wasm 暂不可用）")
	out := fs.String("out", "", "输出目录（默认 .truss/.bundle）")
	goBin := fs.String("go", "", "go 命令路径（默认用托管工具链，取不到则退回 PATH）")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	dir := fs.Arg(0)
	if dir == "" {
		dir = "."
	}

	if *out == "" {
		*out = filepath.Join(".", ".truss", ".bundle")
	}

	// 没指定 --go 时优先用托管工具链；拿不到就退回 PATH 里的 go。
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

// managedGo 尝试用框架托管的工具链（.truss/.toolchain）。
func managedGo(ctx context.Context) (string, error) {
	goos, goarch := toolchain.HostOSArch()
	a, err := toolchain.Pinned(goos, goarch)
	if err != nil {
		return "", err
	}

	root := os.Getenv("TRUSS_TOOLCHAIN_DIR")
	if root == "" {
		root = filepath.Join(".", ".truss", ".toolchain")
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	return toolchain.Ensure(ctx, root, a, nil)
}
