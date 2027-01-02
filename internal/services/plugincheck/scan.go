// 本文件（scan.go）：plugincheck 的目录发现、扫描入口与违规排序。
//
// truss: v2.7.12-alpha

package plugincheck

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// skipDir 报告目录名是否在所有扫描中跳过。
//
// 隐藏目录覆盖 .truss/.cache/.git/.goSDK/.venv 等工具与缓存目录；其余是第三方依赖、构建产物、
// 静态站点生成目录（site）与测试夹具目录——它们不是项目自己的契约，误报会逼作者关掉整条规则。
func skipDir(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	switch name {
	case "vendor", "node_modules", "dist", "goSDK", "testdata", "fixtures", "__pycache__", "site":
		return true
	}
	return false
}

// relPath 返回相对项目根、以 / 分隔的展示路径；根外路径退回绝对路径。
func relPath(absRoot, abs string) string {
	rel, err := filepath.Rel(absRoot, abs)
	if err != nil {
		return filepath.ToSlash(abs)
	}
	return filepath.ToSlash(rel)
}

// defaultPluginRoots 是默认的插件源码根目录：plugins/ 与 truss-plugins/。
// 两者都可缺失（普通项目没有插件也合法）。
func defaultPluginRoots(absRoot string) []string {
	return []string{
		filepath.Join(absRoot, "plugins"),
		filepath.Join(absRoot, "truss-plugins"),
	}
}

// Check 用默认选项检查 root（扫描默认插件目录、Go doc 与源码大小）。
func Check(root string) (Report, error) {
	return CheckWithOptions(root, Options{})
}

// CheckWithOptions 检查 root 下的 plugin.json、Go 导出符号注释与源码文件大小。
//
// root 必须存在且是目录；返回的 error 只表示检查无法进行（根目录/配置目录不可读等基础设施问题），
// 规则违规全部放在 Report 里。默认的 plugins/ 与 truss-plugins/ 不存在不算错误；显式配置的
// Options.PluginDirs 不存在则报错，避免目录拼错后静默跳过检查。
func CheckWithOptions(root string, opts Options) (Report, error) {
	rep := Report{Root: filepath.ToSlash(root)}
	if strings.TrimSpace(root) == "" {
		return rep, fmt.Errorf("检查根目录为空")
	}
	info, err := os.Stat(root)
	if err != nil {
		return rep, fmt.Errorf("读取项目根目录 %q 失败: %w", root, err)
	}
	if !info.IsDir() {
		return rep, fmt.Errorf("项目根 %q 不是目录", root)
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return rep, fmt.Errorf("解析项目根目录 %q 失败: %w", root, err)
	}

	manifests, err := discoverManifests(absRoot, opts)
	if err != nil {
		return rep, err
	}
	declared := make([]*declaredPlugin, 0, len(manifests))
	for _, path := range manifests {
		rep.Stats.Manifests++
		if decl := scanManifestFile(absRoot, path, &rep); decl != nil {
			declared = append(declared, decl)
		}
	}
	checkProjectConfigOverrides(absRoot, declared, &rep)

	if err := scanGoDocs(absRoot, &rep); err != nil {
		return rep, err
	}
	if err := scanFileSizes(absRoot, &rep); err != nil {
		return rep, err
	}

	sortViolations(rep.Violations)
	rep.OK = len(rep.Errors()) == 0
	return rep, nil
}

// discoverManifests 汇总所有待检查的 plugin.json 绝对路径（去重、排序）。
//
// 扫描范围：root/plugin.json（存在时）、root/plugins/、root/truss-plugins/、Options.PluginDirs。
// 默认目录不存在时静默跳过；显式配置目录缺失/不是目录时报错。
func discoverManifests(absRoot string, opts Options) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	add := func(path string) {
		abs, aerr := filepath.Abs(path)
		key := filepath.Clean(path)
		if aerr == nil {
			key = abs
		}
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, key)
	}

	// 根目录自身可以是插件源码目录（`truss plugin new <dir>` 生成的结构）。
	rootManifest := filepath.Join(absRoot, "plugin.json")
	if st, serr := os.Stat(rootManifest); serr == nil && !st.IsDir() {
		add(rootManifest)
	}
	for _, dir := range defaultPluginRoots(absRoot) {
		if err := walkManifests(dir, false, add); err != nil {
			return nil, fmt.Errorf("扫描插件目录 %s 失败: %w", relPath(absRoot, dir), err)
		}
	}
	for _, raw := range opts.PluginDirs {
		dir := strings.TrimSpace(raw)
		if dir == "" {
			continue
		}
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(absRoot, dir)
		}
		dir = filepath.Clean(dir)
		if err := walkManifests(dir, true, add); err != nil {
			return nil, err
		}
	}
	sort.Strings(out)
	return out, nil
}

// walkManifests 递归查找 dir 下的 plugin.json。explicit 为 true 表示调用方显式配置的目录，
// 不存在或不是目录时必须报错；默认目录允许缺失。
func walkManifests(dir string, explicit bool, add func(string)) error {
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if explicit {
				return fmt.Errorf("配置的插件目录 %q 不存在", filepath.ToSlash(dir))
			}
			return nil
		}
		return fmt.Errorf("读取目录 %q 失败: %w", filepath.ToSlash(dir), err)
	}
	if !info.IsDir() {
		if explicit {
			return fmt.Errorf("配置的插件目录 %q 不是目录", filepath.ToSlash(dir))
		}
		return nil
	}
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			if path != dir && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == "plugin.json" {
			add(path)
		}
		return nil
	})
}

// sortViolations 让输出确定：先按 Path，再按规则 ID，最后按消息。
func sortViolations(vs []Violation) {
	sort.SliceStable(vs, func(i, j int) bool {
		if vs[i].Path != vs[j].Path {
			return vs[i].Path < vs[j].Path
		}
		if vs[i].RuleID != vs[j].RuleID {
			return vs[i].RuleID < vs[j].RuleID
		}
		return vs[i].Message < vs[j].Message
	})
}
