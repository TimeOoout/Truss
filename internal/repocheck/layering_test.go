// 本文件（layering_test.go）：0094 internal 按层分组的迁移期归属与依赖方向门禁。
//
// truss: v2.5.8-alpha

package repocheck

import (
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// legacyFlatLayer 是切片 1 时尚未迁入分层目录的旧路径 → 目标层。
// 每完成一个迁移切片就移除对应条目；切片 6 清空并删除本表。
var legacyFlatLayer = map[string]string{
	"build": "platform", "capability": "platform", "pythonenv": "platform",
	"runtime": "platform", "scheduler": "platform", "toolchain": "platform",
	"devbuiltins": "services", "goalservice": "services", "pluginconfig": "services",
	"recordsbuiltins": "services", "roundhost": "services", "runhost": "services", "twcplan": "services",
	"registry": "storage", "runstore": "storage",
	"httpapi": "adapters", "mcp": "adapters",
	"bus": "support", "contractdocs": "support", "logging": "support", "repocheck": "support",
}

// layerDeps 是 0094 §1 的跨层依赖允许表（同层既有依赖另见 sameLayerAllowed）。
var layerDeps = map[string]map[string]bool{
	"app":      setOf("app", "adapters", "host", "services", "storage", "platform", "contract", "support", "twc"),
	"adapters": setOf("host", "services", "storage", "twc", "platform", "contract", "support"),
	"host":     setOf("services", "storage", "twc", "platform", "contract", "support"),
	"services": setOf("storage", "twc", "platform", "contract", "support"),
	"storage":  setOf("twc", "platform", "contract", "support"),
	"platform": setOf("contract"),
	"contract": setOf(),
	"support":  setOf(),
	"twc":      setOf("contract", "twc"),
}

// sameLayerAllowed 仅登记基线已有的同层依赖（用包名避免迁移路径变化影响规则）。
var sameLayerAllowed = map[string]bool{
	"contract:gate->graph":                  true,
	"contract:gate->manifest":               true,
	"contract:graph->manifest":              true,
	"contract:repair->gate":                 true,
	"contract:repair->graph":                true,
	"contract:repair->manifest":             true,
	"platform:pythonenv->runtime":           true,
	"platform:pythonenv->toolchain":         true,
	"platform:runtime->capability":          true,
	"platform:scheduler->runtime":           true,
	"services:devbuiltins->recordsbuiltins": true,
}

func setOf(vals ...string) map[string]bool {
	out := make(map[string]bool, len(vals))
	for _, v := range vals {
		out[v] = true
	}
	return out
}

func layerOfPackage(rel string) (string, bool) {
	if rel == "app" || rel == "host" {
		return rel, true
	}
	if layer, ok := legacyFlatLayer[rel]; ok {
		return layer, true
	}
	layer, rest, ok := strings.Cut(rel, "/")
	if !ok || rest == "" {
		return "", false
	}
	switch layer {
	case "adapters", "services", "storage", "platform", "contract", "support":
		return layer, true
	}
	return "", false
}

func packageImportsForLayerGate(t *testing.T, root, relDir string) []string {
	t.Helper()
	seen := map[string]bool{}
	fset := token.NewFileSet()
	ents, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(relDir)))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(relDir), e.Name()), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("%s/%s: %v", relDir, e.Name(), err)
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if strings.HasPrefix(p, modulePath+"/internal/") || strings.HasPrefix(p, modulePath+"/twc/") {
				seen[p] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// TestLayerOwnership 检查 internal 下的包都位于 0094 分层目录或剩余迁移期 allowlist。
func TestLayerOwnership(t *testing.T) {
	root := repoRoot(t)
	for _, dir := range goPackageDirs(t, root, "internal") {
		rel := strings.TrimPrefix(dir, "internal/")
		if _, ok := layerOfPackage(rel); !ok {
			t.Errorf("%s: 0094 分层门禁不认识的 internal 包，请迁移到 app/adapters/host/services/storage/platform/contract/support", dir)
		}
	}
	for legacy := range legacyFlatLayer {
		if _, err := os.Stat(filepath.Join(root, "internal", filepath.FromSlash(legacy))); err != nil {
			t.Errorf("legacy allowlist 已过时：internal/%s 不存在（迁移后请移除条目）", legacy)
		}
	}
}

// TestLayerDependencyDirections 检查 internal/twc 的跨层 import 只允许向下，同层只允许基线已有边。
func TestLayerDependencyDirections(t *testing.T) {
	root := repoRoot(t)
	var pkgs []string
	pkgs = append(pkgs, goPackageDirs(t, root, "internal")...)
	pkgs = append(pkgs, goPackageDirs(t, root, "twc")...)
	for _, dir := range pkgs {
		srcLayer, ok := layerOfPackage(strings.TrimPrefix(dir, "internal/"))
		if strings.HasPrefix(dir, "twc/") {
			srcLayer, ok = "twc", true
		}
		if !ok {
			continue
		}
		for _, imp := range packageImportsForLayerGate(t, root, dir) {
			tgt := strings.TrimPrefix(imp, modulePath+"/")
			tgtLayer := ""
			if strings.HasPrefix(tgt, "internal/") {
				tgtLayer, _ = layerOfPackage(strings.TrimPrefix(tgt, "internal/"))
			} else if strings.HasPrefix(tgt, "twc/") {
				tgtLayer = "twc"
			}
			if tgtLayer == "" {
				continue
			}
			if layerDeps[srcLayer][tgtLayer] {
				continue
			}
			edge := srcLayer + ":" + path.Base(dir) + "->" + path.Base(tgt)
			if sameLayerAllowed[edge] {
				continue
			}
			t.Errorf("%s [%s] imports %s [%s]: 不允许的 0094 依赖方向（同层只允许登记过的既有边）", dir, srcLayer, tgt, tgtLayer)
		}
	}
}
