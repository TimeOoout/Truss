// 本文件（docs.go）：`truss docs <topic>` / `truss explain <RULE-ID>` —— 内嵌契约文档按需查询（M31）。
//
// truss: v2.5.1-alpha
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/TimeOoout/truss/internal/support/contractdocs"
)

func runDocs(args []string) int {
	if len(args) == 0 {
		fmt.Println("用法: truss docs <topic>")
		for _, t := range contractdocs.Topics() {
			fmt.Printf("  %-12s %s\n", t.ID, t.Description)
		}
		return 0
	}
	if len(args) > 1 {
		fmt.Fprintln(os.Stderr, "用法: truss docs <topic>")
		return 2
	}
	text, err := contractdocs.ReadTopic(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss docs:", err)
		return 2
	}
	fmt.Print(text)
	if !strings.HasSuffix(text, "\n") {
		fmt.Println()
	}
	return 0
}

func runExplain(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "用法: truss explain <RULE-ID>（例 P-017 / M-000 / W-009）")
		return 2
	}
	text, err := contractdocs.Explain(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss explain:", err)
		return 1
	}
	fmt.Print(text)
	return 0
}
