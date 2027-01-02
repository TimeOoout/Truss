// 本文件（scan.go）：项目 Go import 扫描与路径 glob 匹配（modecheck 自包含实现）。
//
// 扫描口径：
//   - 只读普通 `.go` 文件，不跟随符号链接；用 go/parser（ImportsOnly）解析 import，不编译/不执行代码。
//   - 跳过隐藏目录（含 .git/.truss/.cache/.goSDK 等）、下划线前缀目录（Go 工具链忽略）、
//     vendor、node_modules、dist、truss.project、testdata，避免把依赖缓存、生成物、配置与测试夹具
//     误判为宿主/生产代码。
//   - 跳过 Go 工具链忽略的文件名（以 `.` 或 `_` 开头）；是否跳过 `_test.go` 由调用方决定：
//     EMBED-001 扫描含 `_test.go` 的宿主 Go 代码；GOV-001 与 ARCH-001 对齐跳过 `_test.go`，
//     GOV-002 只扫描生产 Go 文件（同样跳过 `_test.go`）。
//   - 解析失败时退化为轻量逐行 import 扫描（尽力而为，与 ARCH-001 的兜底一致），避免损坏文件里的
//     违规 import 被漏报；真正的 Go 语法错误由 go test / go vet / project check 报告。
//
// glob 语义与 0116 §4.1 / ARCH-001 对齐：`/` 分隔，`*` 段内任意字符（不跨 `/`），`?` 段内单字符，
// `**` 任意深度（0 个或多个路径段）；Windows `\` 先归一化为 `/`，`.` 段与空段被清理。
//
// truss: v2.7.12-alpha
package modecheck

import (
	"context"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// goImport 是一个 Go 文件中的一条 import 及其源码行号（行号未知时为 0）。
type goImport struct {
	Path string
	Line int
}

// scannedFile 是一个参与扫描的 Go 文件：RelPath 为相对项目根的 `/` 分隔路径。
type scannedFile struct {
	RelPath string
	Imports []goImport
}

// scanResult 是 Go import 扫描结果。
type scanResult struct {
	Files       []scannedFile
	FileCount   int
	ImportCount int
}

// scanOptions 控制是否包含 `_test.go`。
type scanOptions struct {
	IncludeTests bool
}

// scanGoImports 扫描 root 下参与检查的 Go 文件并解析 import；结果按相对路径排序，保证确定性。
func scanGoImports(ctx context.Context, root string, opts scanOptions) (scanResult, error) {
	var res scanResult
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return res, err
	}
	info, err := os.Stat(root)
	if err != nil {
		return res, fmt.Errorf("读取项目根 %s 失败: %w", root, err)
	}
	if !info.IsDir() {
		return res, fmt.Errorf("项目根 %s 不是目录", root)
	}

	type candidate struct {
		rel string
		abs string
	}
	var candidates []candidate
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.IsDir() {
			if path == root {
				return nil
			}
			if skipScanDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil // 不跟随符号链接/设备文件，避免越出项目根
		}
		name := d.Name()
		lower := strings.ToLower(name)
		if !strings.HasSuffix(lower, ".go") {
			return nil
		}
		// Go 工具链忽略以 `.` 或 `_` 开头的文件；不要把编辑器备份/构建忽略文件当作源码。
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			return nil
		}
		if !opts.IncludeTests && strings.HasSuffix(lower, "_test.go") {
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return rerr
		}
		candidates = append(candidates, candidate{rel: filepath.ToSlash(rel), abs: path})
		return nil
	})
	if walkErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return res, ctxErr
		}
		return res, fmt.Errorf("扫描 Go 文件失败: %w", walkErr)
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].rel < candidates[j].rel })

	for _, c := range candidates {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		src, rerr := os.ReadFile(c.abs)
		if rerr != nil {
			return res, fmt.Errorf("读取 Go 文件 %s 失败: %w", c.rel, rerr)
		}
		imports := extractGoImports(c.abs, src)
		res.Files = append(res.Files, scannedFile{RelPath: c.rel, Imports: imports})
		res.FileCount++
		res.ImportCount += len(imports)
	}
	return res, nil
}

// skipScanDir 报告目录名是否应跳过扫描（依赖/缓存/生成物/配置/夹具）。
func skipScanDir(name string) bool {
	if name == "" {
		return false
	}
	// 隐藏目录（.git/.truss/.cache/.goSDK 等）与 Go 工具链忽略的下划线前缀目录。
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
		return true
	}
	switch name {
	case "vendor", "node_modules", "dist", "truss.project", "testdata":
		return true
	}
	return false
}

// extractGoImports 用 go/parser（ImportsOnly）提取 import 路径与位置；语法错误时退化为
// scanGoImportsFallback（只识别 import 声明中的引号路径，尽力而为，不吞掉明显违规）。
func extractGoImports(filename string, src []byte) []goImport {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, parser.ImportsOnly)
	if err != nil {
		return scanGoImportsFallback(src)
	}
	out := make([]goImport, 0, len(f.Imports))
	for _, imp := range f.Imports {
		if imp.Path == nil {
			continue
		}
		p, uerr := strconv.Unquote(imp.Path.Value)
		if uerr != nil {
			p = strings.Trim(imp.Path.Value, "\"`")
		}
		if p == "" {
			continue
		}
		line := 0
		if pos := fset.Position(imp.Pos()); pos.IsValid() {
			line = pos.Line
		}
		out = append(out, goImport{Path: p, Line: line})
	}
	return out
}

// scanGoImportsFallback 在 parser 失败时识别单行 `import "x"`、`import alias "x"` 与
// `import (...)` 块中的引号路径（与 ARCH-001 的兜底口径一致）。
func scanGoImportsFallback(src []byte) []goImport {
	var out []goImport
	inBlock := false
	for i, rawLine := range strings.Split(string(src), "\n") {
		lineNo := i + 1
		line := rawLine
		if idx := strings.Index(line, "//"); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if inBlock {
			if strings.HasPrefix(line, ")") {
				inBlock = false
				continue
			}
			if p, ok := importPathOnLine(line); ok {
				out = append(out, goImport{Path: p, Line: lineNo})
			}
			continue
		}
		if !strings.HasPrefix(line, "import") {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, "import"))
		if strings.HasPrefix(rest, "(") {
			rest = strings.TrimSpace(strings.TrimPrefix(rest, "("))
			if idx := strings.Index(rest, ")"); idx >= 0 {
				for _, part := range strings.Split(rest[:idx], ";") {
					if p, ok := importPathOnLine(part); ok {
						out = append(out, goImport{Path: p, Line: lineNo})
					}
				}
				continue
			}
			inBlock = true
			if p, ok := importPathOnLine(rest); ok {
				out = append(out, goImport{Path: p, Line: lineNo})
			}
			continue
		}
		if p, ok := importPathOnLine(rest); ok {
			out = append(out, goImport{Path: p, Line: lineNo})
		}
	}
	return out
}

// importPathOnLine 从一行 import 声明中取第一个带引号的路径。
func importPathOnLine(line string) (string, bool) {
	for _, q := range []byte{'"', '`'} {
		start := strings.IndexByte(line, q)
		if start < 0 {
			continue
		}
		end := strings.IndexByte(line[start+1:], q)
		if end < 0 {
			continue
		}
		literal := line[start : start+1+end+1]
		if p, err := strconv.Unquote(literal); err == nil && p != "" {
			return p, true
		}
	}
	return "", false
}

// cleanImportPath 归一化 Go import 路径：去首尾空白，Windows 反斜杠转 `/`。
func cleanImportPath(p string) string {
	p = strings.TrimSpace(p)
	return strings.ReplaceAll(p, "\\", "/")
}

// isTrussInternalImport 报告 import 是否落在 Truss 编译器私有命名空间 github.com/TimeOoout/truss/internal。
func isTrussInternalImport(importPath string) bool {
	p := cleanImportPath(importPath)
	return p == TrussInternalPath || strings.HasPrefix(p, TrussInternalPath+"/")
}

// isTrussModuleImport 报告 import 是否属于 Truss 模块（含公开运行时/SDK 与 internal）。
func isTrussModuleImport(importPath string) bool {
	p := cleanImportPath(importPath)
	return p == TrussModulePath || strings.HasPrefix(p, TrussModulePath+"/")
}

// hasWindowsDrivePrefix 报告路径是否带 Windows 盘符（如 C:）。
func hasWindowsDrivePrefix(p string) bool {
	return len(p) >= 2 && p[1] == ':' && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z'))
}

// normalizeGlobPattern 归一化路径 glob 模式（去空白、`\`→`/`、清理空段与 `.` 段）；
// 拒绝空模式、绝对路径、盘符与 `..` 段（避免越出项目根）。
func normalizeGlobPattern(pattern string) (string, bool) {
	p := strings.TrimSpace(pattern)
	p = strings.ReplaceAll(p, "\\", "/")
	if p == "" || strings.HasPrefix(p, "/") || hasWindowsDrivePrefix(p) {
		return "", false
	}
	segs := strings.Split(p, "/")
	out := make([]string, 0, len(segs))
	for _, seg := range segs {
		switch seg {
		case "", ".":
			continue
		case "..":
			return "", false
		}
		out = append(out, seg)
	}
	if len(out) == 0 {
		return "", false
	}
	return strings.Join(out, "/"), true
}

// normalizeCandidatePath 归一化候选的项目相对路径；空、绝对路径、盘符或 `..` 越界返回 false。
func normalizeCandidatePath(p string) (string, bool) {
	p = strings.ReplaceAll(p, "\\", "/")
	if p == "" || strings.HasPrefix(p, "/") || hasWindowsDrivePrefix(p) {
		return "", false
	}
	segs := strings.Split(p, "/")
	out := make([]string, 0, len(segs))
	for _, seg := range segs {
		switch seg {
		case "", ".":
			continue
		case "..":
			return "", false
		}
		out = append(out, seg)
	}
	if len(out) == 0 {
		return "", false
	}
	return strings.Join(out, "/"), true
}

// matchGlob 报告项目根相对路径 path 是否命中 glob pattern（语义见文件头注释）。
func matchGlob(pattern, path string) bool {
	pat, ok := normalizeGlobPattern(pattern)
	if !ok {
		return false
	}
	return matchNormalizedGlob(pat, path)
}

// matchAnyGlob 报告 path 是否命中 patterns 中任一模式；空列表返回 false（与 ARCH-001 一致）。
func matchAnyGlob(patterns []string, path string) bool {
	for _, p := range patterns {
		if matchGlob(p, path) {
			return true
		}
	}
	return false
}

// matchNormalizedGlob 在已归一化的 pattern 上匹配候选路径。
func matchNormalizedGlob(pat, path string) bool {
	p, ok := normalizeCandidatePath(path)
	if !ok {
		return false
	}
	patSegs := collapseDoubleStar(strings.Split(pat, "/"))
	pathSegs := strings.Split(p, "/")
	type state struct{ i, j int }
	memo := map[state]bool{}
	var rec func(i, j int) bool
	rec = func(i, j int) bool {
		key := state{i, j}
		if v, seen := memo[key]; seen {
			return v
		}
		res := false
		switch {
		case i == len(patSegs):
			res = j == len(pathSegs)
		case patSegs[i] == "**":
			// `**` 匹配 0 个或多个路径段。
			for k := j; k <= len(pathSegs); k++ {
				if rec(i+1, k) {
					res = true
					break
				}
			}
		case j == len(pathSegs):
			res = false
		default:
			if matchGlobSegment(patSegs[i], pathSegs[j]) {
				res = rec(i+1, j+1)
			}
		}
		memo[key] = res
		return res
	}
	return rec(0, 0)
}

// collapseDoubleStar 合并相邻的 `**` 段，减少匹配回溯。
func collapseDoubleStar(segs []string) []string {
	out := make([]string, 0, len(segs))
	for _, seg := range segs {
		if seg == "**" && len(out) > 0 && out[len(out)-1] == "**" {
			continue
		}
		out = append(out, seg)
	}
	return out
}

// matchGlobSegment 在单个路径段内匹配：`*` 任意字符序列，`?` 单个字符，其余按字面量。
func matchGlobSegment(pattern, seg string) bool {
	pat := []rune(pattern)
	s := []rune(seg)
	pi, si := 0, 0
	star, mark := -1, 0
	for si < len(s) {
		switch {
		case pi < len(pat) && pat[pi] == '*':
			star = pi
			mark = si
			pi++
		case pi < len(pat) && (pat[pi] == '?' || pat[pi] == s[si]):
			pi++
			si++
		case star >= 0:
			pi = star + 1
			mark++
			si = mark
		default:
			return false
		}
	}
	for pi < len(pat) && pat[pi] == '*' {
		pi++
	}
	return pi == len(pat)
}

// importPathForbidden 报告 Go import 路径是否命中一条 forbid 规则：含 `*`/`?` 时按 glob 匹配
// （与 ARCH-001 一致）；否则按前缀匹配（等于该路径或位于其子路径下）。
func importPathForbidden(pattern, importPath string) bool {
	pat, ok := normalizeGlobPattern(pattern)
	if !ok {
		return false
	}
	imp := cleanImportPath(importPath)
	imp, ok = normalizeCandidatePath(imp)
	if !ok {
		return false
	}
	if strings.ContainsAny(pat, "*?") {
		return matchNormalizedGlob(pat, imp)
	}
	pat = strings.TrimSuffix(pat, "/")
	return imp == pat || strings.HasPrefix(imp, pat+"/")
}

// displayPattern 返回用于错误信息的规范化路径模式（Windows 反斜杠转 `/`、清理空段/`.` 段；
// 无通配时去掉末尾 `/`）。无法规范化时原样返回，便于用户对照配置定位。
func displayPattern(pattern string) string {
	norm, ok := normalizeGlobPattern(pattern)
	if !ok {
		return strings.TrimSpace(pattern)
	}
	if !strings.ContainsAny(norm, "*?") {
		norm = strings.TrimSuffix(norm, "/")
	}
	return norm
}

// displayPatterns 返回 patterns 的规范化展示列表（跳过空/非法模式）。
func displayPatterns(patterns []string) []string {
	out := make([]string, 0, len(patterns))
	for _, p := range patterns {
		if _, ok := normalizeGlobPattern(p); !ok {
			continue
		}
		out = append(out, displayPattern(p))
	}
	return out
}

// uniqueStrings 保序去重（用于合并同一 import 命中的多个 forbid 模式）。
func uniqueStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
