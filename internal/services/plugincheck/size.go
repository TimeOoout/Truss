// 本文件（size.go）：SIZE-001 —— 源码文件超过 800 行或 25KB 的拆分提示（warning）。
//
// 扫描常见源码扩展名；跳过隐藏目录、第三方依赖、构建产物与测试夹具目录（testdata/fixtures）。
// 测试文件也计入（过大的测试同样难维护）；生成物/文档/静态站点资源不在源码扩展名范围内。
//
// truss: v2.7.12-alpha

package plugincheck

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// sourceExts 是 SIZE-001 统计的源码扩展名集合（小写，含点）。
var sourceExts = map[string]bool{
	".go": true, ".py": true,
	".js": true, ".jsx": true, ".mjs": true, ".cjs": true,
	".ts": true, ".tsx": true,
	".rs": true, ".java": true, ".kt": true, ".kts": true, ".cs": true,
	".rb": true, ".php": true, ".swift": true, ".scala": true, ".dart": true,
	".c": true, ".h": true, ".cc": true, ".cpp": true, ".cxx": true, ".hpp": true,
	".sh": true, ".bash": true, ".ps1": true, ".lua": true,
	".vue": true, ".svelte": true,
}

// scanFileSizes 遍历项目源码文件，收集 SIZE-001 warning。
func scanFileSizes(absRoot string, rep *Report) error {
	return filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			if path != absRoot && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			return nil // Go/Python 工具链忽略的隐藏或下划线前缀文件，不算项目源码
		}
		if !sourceExts[strings.ToLower(filepath.Ext(name))] || !d.Type().IsRegular() {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("读取 %s 失败: %w", relPath(absRoot, path), err)
		}
		rep.Stats.SourceFiles++
		lines := countLines(raw)
		if lines <= maxFileLines && len(raw) <= maxFileBytes {
			return nil
		}
		var detail []string
		if lines > maxFileLines {
			detail = append(detail, fmt.Sprintf("%d 行（上限 %d 行）", lines, maxFileLines))
		}
		if len(raw) > maxFileBytes {
			detail = append(detail, fmt.Sprintf("%d 字节 / %.1fKB（上限 25KB）", len(raw), float64(len(raw))/1024))
		}
		rep.Violations = append(rep.Violations, Violation{
			RuleID:   RuleFileSize,
			Severity: SeverityWarning,
			Path:     relPath(absRoot, path),
			Message:  "文件超过 SIZE-001 拆分触发线：" + strings.Join(detail, "、"),
			Fix:      "拆分文件，或在 devnote/CR 中说明保留长文件的理由（SIZE-001 仅提示，不阻塞）",
		})
		return nil
	})
}

// countLines 返回文本行数：换行符数量，最后一行无换行时补 1；空文件为 0 行。
func countLines(raw []byte) int {
	if len(raw) == 0 {
		return 0
	}
	n := bytes.Count(raw, []byte("\n"))
	if raw[len(raw)-1] != '\n' {
		n++
	}
	return n
}
