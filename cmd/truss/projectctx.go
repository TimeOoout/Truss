// 本文件（projectctx.go）：CLI 侧项目上下文解析与项目 token 文件查找（M34 多项目）。
//
// 与 internal/app/projects.go 使用同一个 project id 算法：canonical truss.project 路径的 sha256 前 8 字节。
//
// truss: v2.5.5-alpha
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/twc/project"
)

func canonicalCLIProjectDir(pjDir string) string {
	abs, err := filepath.Abs(pjDir)
	if err == nil {
		pjDir = abs
	}
	if real, err := filepath.EvalSymlinks(pjDir); err == nil {
		pjDir = real
	}
	return filepath.Clean(pjDir)
}

func cliProjectContext(flagDir string) (root, pjDir string, err error) {
	start := strings.TrimSpace(flagDir)
	if start == "" {
		start = "."
	}
	pj, err := project.FindProjectRoot(start)
	if err != nil {
		return "", "", err
	}
	pj = canonicalCLIProjectDir(pj)
	return filepath.Dir(pj), pj, nil
}

func CLIProjectID(pjDir string) string {
	sum := sha256.Sum256([]byte(canonicalCLIProjectDir(pjDir)))
	return hex.EncodeToString(sum[:8])
}

func projectTokenFile(dataDir, pjDir string) string {
	return filepath.Join(dataDir, "projects", CLIProjectID(pjDir), "project.token")
}

func readProjectToken(dataDir, pjDir string) (string, error) {
	raw, err := os.ReadFile(projectTokenFile(dataDir, pjDir))
	if err != nil {
		return "", err
	}
	tok := strings.TrimSpace(string(raw))
	if tok == "" {
		return "", fmt.Errorf("项目 token 为空")
	}
	return tok, nil
}
