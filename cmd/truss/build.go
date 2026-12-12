package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/TimeOoout/truss/internal/build"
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
	goBin := fs.String("go", "", "go 命令路径（默认用 PATH 里的 go）")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	dir := fs.Arg(0)
	if dir == "" {
		dir = "."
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
