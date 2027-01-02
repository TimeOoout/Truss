// 本文件（template.go）：`truss template export|import` 的模板归档往返实现（0112 收尾）。
//
// 模板格式 truss-template/v1：template.json + files/；文件系统安全 helper 由 CLI 通过 Deps 注入。
// 内嵌资产/CLI 参数与输出仍在 cmd/truss；这里只做归档格式、收集、校验与导入编排。
//
// truss: v2.7.12-alpha
package projecttemplates

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workspace"
)

// Deps 是模板导入所需的 CLI 文件系统/校验端口；nil 字段视为未提供（调用前由 CLI 装配）。
type Deps struct {
	TargetPrecheck        func(abs string, force bool) error
	WriteNewFiles         func(abs string, files map[string][]byte) error
	SafeReadExistingFile  func(root, rel string) ([]byte, error)
	SafeWriteExistingTree func(root, rel string, raw []byte, mode os.FileMode) error
	SafeRemoveIfSafe      func(root, rel string) error
	CheckRoadmapDir       func(dir string) []string
}

type templatePlugin struct {
	Ref  string `json:"ref"`
	Path string `json:"path"`
}

type TemplateManifest struct {
	SchemaVersion string            `json:"schemaVersion"`
	ID            string            `json:"id"`
	Version       string            `json:"version"`
	Description   string            `json:"description,omitempty"`
	Requires      map[string]string `json:"requires,omitempty"`
	Plugins       []templatePlugin  `json:"plugins,omitempty"`
	Include       []string          `json:"include,omitempty"`
}

const templateSchemaVersion = "truss-template/v1"

var templateDenyNames = map[string]bool{
	".git": true, ".truss": true, "runs": true, ".cache": true, ".venv": true,
	"node_modules": true, "__pycache__": true, "bin": true, "dist": true,
	"admin.token": true,
}

type multiString []string

func (m *multiString) String() string { return strings.Join(*m, ",") }
func (m *multiString) Set(v string) error {
	*m = append(*m, v)
	return nil
}

func safeTemplateRel(rel string) (string, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" || strings.Contains(rel, "\x00") {
		return "", fmt.Errorf("非法模板路径 %q", rel)
	}
	rel = filepath.ToSlash(rel)
	if strings.HasPrefix(rel, "/") || (len(rel) > 1 && rel[1] == ':') {
		return "", fmt.Errorf("模板路径必须相对: %q", rel)
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel)))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("模板路径逃逸: %q", rel)
	}
	for _, seg := range strings.Split(clean, "/") {
		if seg == ".." || seg == "" || seg == "." {
			return "", fmt.Errorf("非法模板路径段: %q", rel)
		}
	}
	return clean, nil
}

func templateDenied(rel string) bool {
	for _, seg := range strings.Split(filepath.ToSlash(rel), "/") {
		if templateDenyNames[seg] {
			return true
		}
	}
	return false
}

func collectTemplatePath(root, rel string, files map[string][]byte) error {
	rel, err := safeTemplateRel(rel)
	if err != nil {
		return err
	}
	full := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Lstat(full)
	if err != nil {
		return err
	}
	if isLinkLike(info) {
		return fmt.Errorf("模板不接受符号链接: %s", rel)
	}
	if !info.IsDir() {
		if templateDenied(rel) {
			return nil
		}
		raw, err := os.ReadFile(full)
		if err != nil {
			return err
		}
		files[rel] = raw
		return nil
	}
	return filepath.WalkDir(full, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if path == full {
			return nil
		}
		r, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		r = filepath.ToSlash(r)
		if templateDenied(r) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if di, dierr := d.Info(); dierr != nil {
			return dierr
		} else if isLinkLike(di) {
			return fmt.Errorf("模板不接受符号链接: %s", r)
		}
		if d.IsDir() {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[r] = raw
		return nil
	})
}

func readPluginManifest(path string) (name, version, publisher string, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", "", "", err
	}
	var m struct {
		Name      string `json:"name"`
		Version   string `json:"version"`
		Publisher string `json:"publisher"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return "", "", "", err
	}
	return m.Name, m.Version, m.Publisher, nil
}

func RunTemplate(args []string, deps Deps) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprintln(os.Stderr, "用法: truss template export [flags] <项目目录>\n      truss template import [flags] <模板.zip|目录> <目标目录>")
		return 2
	}
	switch args[0] {
	case "export":
		return RunTemplateExport(args[1:])
	case "import":
		return RunTemplateImport(args[1:], deps)
	default:
		fmt.Fprintf(os.Stderr, "truss template: 未知子命令 %q\n", args[0])
		return 2
	}
}

func RunTemplateExport(args []string) int {
	var includes multiString
	fs := flag.NewFlagSet("truss template export", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	out := fs.String("o", "", "输出 zip 路径（默认 <项目名>.truss-template.zip）")
	fs.Var(&includes, "include", "额外包含的项目相对路径（可重复）")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "用法: truss template export [-o 文件] [--include 路径]... <项目目录>")
		return 2
	}
	abs, err := filepath.Abs(fs.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss template export:", err)
		return 1
	}
	pjDir, err := project.FindProjectRoot(abs)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss template export:", err)
		return 1
	}
	root := filepath.Dir(pjDir)
	rawSpec, err := os.ReadFile(filepath.Join(pjDir, "project.json"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss template export:", err)
		return 1
	}
	spec, vs := project.ParseProjectSpec(rawSpec)
	if spec == nil || len(vs) > 0 {
		fmt.Fprintln(os.Stderr, "truss template export: project.json 非法:", vs)
		return 1
	}
	files := map[string][]byte{}
	for _, rel := range []string{"truss.project", "truss.workspace", "ROADMAP.md", "AGENTS.md", ".devnote", ".codereview"} {
		if _, statErr := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); statErr == nil {
			if err := collectTemplatePath(root, rel, files); err != nil {
				fmt.Fprintln(os.Stderr, "truss template export:", err)
				return 1
			}
		}
	}
	for _, inc := range includes {
		if err := collectTemplatePath(root, inc, files); err != nil {
			fmt.Fprintln(os.Stderr, "truss template export:", err)
			return 1
		}
	}
	// 第一方插件源码：项目引用的每个插件必须在 truss-plugins/*/plugin.json 中有源码。
	plugins := []templatePlugin{}
	seenRef := map[string]bool{}
	for ref, pref := range spec.Plugins {
		wantKey := ref + "@" + pref.Version
		found := ""
		pluginSrcRoot := filepath.Join(root, "truss-plugins")
		entries, _ := os.ReadDir(pluginSrcRoot)
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			mf := filepath.Join(pluginSrcRoot, e.Name(), "plugin.json")
			if _, err := os.Stat(mf); err != nil {
				continue
			}
			name, ver, pub, merr := readPluginManifest(mf)
			if merr != nil {
				continue
			}
			manifestID := strings.ToLower(strings.TrimSpace(pub))
			if manifestID != "" {
				manifestID += "/"
			}
			manifestID += name
			if strings.EqualFold(manifestID, ref) && ver == pref.Version {
				relDir, rerr := filepath.Rel(root, filepath.Dir(mf))
				if rerr != nil {
					continue
				}
				found = filepath.ToSlash(relDir)
				break
			}
		}
		if found == "" {
			fmt.Fprintf(os.Stderr, "truss template export: 找不到插件 %s 的源码（应在 truss-plugins/<目录>/plugin.json，publisher=%s）\n", wantKey, ref)
			return 1
		}
		if err := collectTemplatePath(root, found, files); err != nil {
			fmt.Fprintln(os.Stderr, "truss template export:", err)
			return 1
		}
		if !seenRef[wantKey] {
			seenRef[wantKey] = true
			plugins = append(plugins, templatePlugin{Ref: wantKey, Path: found})
		}
	}
	sort.Slice(plugins, func(i, j int) bool { return plugins[i].Ref < plugins[j].Ref })
	// 从现有项目导出时把项目名参数化，导入可用目标目录名重新渲染。
	if spec.Name != "" {
		if raw, ok := files["truss.project/project.json"]; ok && utf8.Valid(raw) {
			var obj map[string]json.RawMessage
			if json.Unmarshal(raw, &obj) == nil {
				var nm string
				if json.Unmarshal(obj["name"], &nm) == nil && nm == spec.Name {
					obj["name"] = json.RawMessage(strconv.Quote("{{name}}"))
					var desc string
					if json.Unmarshal(obj["description"], &desc) == nil {
						if nd := ParameterizeLeadingName(desc, spec.Name); nd != desc {
							obj["description"] = json.RawMessage(strconv.Quote(nd))
						}
					}
					if out, err := json.MarshalIndent(obj, "", "  "); err == nil {
						files["truss.project/project.json"] = append(out, '\n')
					}
				}
			}
		}
		if raw, ok := files["truss.workspace/workspace.json"]; ok && utf8.Valid(raw) {
			var ws map[string]any
			if json.Unmarshal(raw, &ws) == nil {
				if s, _ := ws["name"].(string); s == spec.Name {
					ws["name"] = "{{name}}"
				}
				if s, _ := ws["description"].(string); s != "" {
					if nd := ParameterizeLeadingName(s, spec.Name); nd != s {
						ws["description"] = nd
					}
				}
				if ps, ok := ws["projects"].([]any); ok {
					for _, p := range ps {
						m, _ := p.(map[string]any)
						if m == nil {
							continue
						}
						if id, _ := m["id"].(string); id == spec.Name {
							m["id"] = "{{name}}"
						}
						if path, _ := m["path"].(string); path == spec.Name {
							m["path"] = "{{name}}"
						}
					}
				}
				if out, err := json.MarshalIndent(ws, "", "  "); err == nil {
					files["truss.workspace/workspace.json"] = append(out, '\n')
				}
			}
		}
		for rel, prefix := range map[string]string{"ROADMAP.md": "# ROADMAP — ", "AGENTS.md": "# AGENTS.md — "} {
			raw, ok := files[rel]
			if !ok || !utf8.Valid(raw) {
				continue
			}
			text := string(raw)
			// 托管块形态的 AGENTS.md（0116）：标题行位于 truss:agents 块内而非文件首行；
			// 只在块内逐行查找带前缀的标题行并参数化项目名，块外自定义内容保持原样。
			if rel == "AGENTS.md" && strings.Contains(text, AgentsBlockBegin) {
				lines := strings.Split(text, "\n")
				inBlock := false
				for i, line := range lines {
					switch strings.TrimSpace(line) {
					case AgentsBlockBegin:
						inBlock = true
						continue
					case AgentsBlockEnd:
						inBlock = false
						continue
					}
					if inBlock && strings.HasPrefix(line, prefix+spec.Name) {
						lines[i] = prefix + "{{name}}" + strings.TrimPrefix(line, prefix+spec.Name)
						files[rel] = []byte(strings.Join(lines, "\n"))
						break
					}
				}
				continue
			}
			first, rest, found := strings.Cut(text, "\n")
			if found && strings.HasPrefix(first, prefix+spec.Name) {
				first = prefix + "{{name}}" + strings.TrimPrefix(first, prefix+spec.Name)
				files[rel] = []byte(first + "\n" + rest)
			}
		}
	}
	manifest := TemplateManifest{
		SchemaVersion: templateSchemaVersion,
		ID:            templateProjectName(filepath.Base(root)),
		Version:       "0.1.0",
		Description:   spec.Description,
		Requires:      map[string]string{"truss": ">=v2.5.1-alpha"},
		Plugins:       plugins,
		Include:       includes,
	}
	mraw, _ := json.MarshalIndent(manifest, "", "  ")
	outPath := *out
	if strings.TrimSpace(outPath) == "" {
		outPath = manifest.ID + ".truss-template.zip"
	}
	if err := writeTemplateZip(outPath, mraw, files); err != nil {
		fmt.Fprintln(os.Stderr, "truss template export:", err)
		return 1
	}
	fmt.Printf("已导出模板 %s（%d 个文件，%d 个插件源码目录）\n", outPath, len(files), len(plugins))
	return 0
}

// ParameterizeLeadingName 只替换开头、以分隔符/空白结尾的项目名，避免短名 "a" 误伤 "workspace"（CR-295）。
func ParameterizeLeadingName(text, name string) string {
	if name == "" || !strings.HasPrefix(text, name) {
		return text
	}
	if text == name {
		return "{{name}}"
	}
	next, _ := utf8.DecodeRuneInString(text[len(name):])
	if next == ' ' || next == '（' || next == '(' || next == '—' || next == ':' || next == '：' || next == '，' || next == ',' {
		return "{{name}}" + text[len(name):]
	}
	return text
}

func writeTemplateZip(outPath string, manifest []byte, files map[string][]byte) error {
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	tmp := outPath + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	zw := zip.NewWriter(f)
	add := func(name string, raw []byte) error {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		h.Modified = time.Unix(0, 0).UTC()
		w, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		_, err = w.Write(raw)
		return err
	}
	if err := add("template.json", manifest); err != nil {
		f.Close()
		return err
	}
	var rels []string
	for rel := range files {
		rels = append(rels, rel)
	}
	sort.Strings(rels)
	for _, rel := range rels {
		if err := add("files/"+rel, files[rel]); err != nil {
			f.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, outPath)
}

func LoadTemplateArchive(source string) (TemplateManifest, map[string][]byte, error) {
	var m TemplateManifest
	files := map[string][]byte{}
	info, err := os.Stat(source)
	if err != nil {
		return m, files, err
	}
	readManifest := func(raw []byte) error {
		if err := json.Unmarshal(raw, &m); err != nil {
			return fmt.Errorf("template.json 非法: %w", err)
		}
		if m.SchemaVersion != templateSchemaVersion {
			return fmt.Errorf("不支持的模板 schemaVersion %q", m.SchemaVersion)
		}
		if strings.TrimSpace(m.ID) == "" {
			return fmt.Errorf("template.json 缺少 id")
		}
		return nil
	}
	if info.IsDir() {
		manifestPath := filepath.Join(source, "template.json")
		if st, err := os.Stat(manifestPath); err != nil || st.Size() > 1<<20 {
			if err != nil {
				return m, files, err
			}
			return m, files, fmt.Errorf("template.json 过大（最多 1MiB）")
		}
		raw, err := os.ReadFile(manifestPath)
		if err != nil {
			return m, files, err
		}
		if err := readManifest(raw); err != nil {
			return m, files, err
		}
		base := filepath.Join(source, "files")
		if st, err := os.Stat(base); err != nil || !st.IsDir() {
			return m, files, fmt.Errorf("模板缺少 files/ 目录")
		}
		var total int64
		werr := filepath.WalkDir(base, func(path string, d fs.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			if path == base {
				return nil
			}
			if di, dierr := d.Info(); dierr != nil {
				return dierr
			} else if isLinkLike(di) {
				return fmt.Errorf("模板不接受符号链接: %s", path)
			}
			if d.IsDir() {
				return nil
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("模板不接受非普通文件: %s", path)
			}
			rel, rerr := filepath.Rel(base, path)
			if rerr != nil {
				return rerr
			}
			rel, rerr = safeTemplateRel(filepath.ToSlash(rel))
			if rerr != nil {
				return rerr
			}
			if len(files) >= 10000 {
				return fmt.Errorf("模板文件数量超过上限 10000")
			}
			if fi, ierr := d.Info(); ierr != nil {
				return ierr
			} else if fi.Size() > 16<<20 {
				return fmt.Errorf("模板文件过大: %s", rel)
			}
			raw, rerr := os.ReadFile(path)
			if rerr != nil {
				return rerr
			}
			total += int64(len(raw))
			if total > 128<<20 {
				return errors.New("模板总大小超过 128MiB")
			}
			files[rel] = raw
			return nil
		})
		if werr != nil {
			return m, files, werr
		}
		return m, files, nil
	}
	zr, err := zip.OpenReader(source)
	if err != nil {
		return m, files, err
	}
	defer zr.Close()
	var total int64
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() {
			continue
		}
		if zf.Mode()&os.ModeSymlink != 0 {
			return m, files, fmt.Errorf("模板不接受符号链接: %s", zf.Name)
		}
		name := filepath.ToSlash(zf.Name)
		if name == "template.json" {
			rc, err := zf.Open()
			if err != nil {
				return m, files, err
			}
			raw, rerr := io.ReadAll(io.LimitReader(rc, 1<<20))
			rc.Close()
			if rerr != nil {
				return m, files, rerr
			}
			if err := readManifest(raw); err != nil {
				return m, files, err
			}
			continue
		}
		if !strings.HasPrefix(name, "files/") {
			continue
		}
		rel, err := safeTemplateRel(strings.TrimPrefix(name, "files/"))
		if err != nil {
			return m, files, err
		}
		if zf.UncompressedSize64 > 16<<20 {
			return m, files, fmt.Errorf("模板文件过大: %s", rel)
		}
		rc, err := zf.Open()
		if err != nil {
			return m, files, err
		}
		raw, rerr := io.ReadAll(io.LimitReader(rc, 16<<20+1))
		rc.Close()
		if rerr != nil {
			return m, files, rerr
		}
		total += int64(len(raw))
		if total > 128<<20 {
			return m, files, errors.New("模板解压总大小超过 128MiB")
		}
		files[rel] = raw
	}
	if m.SchemaVersion == "" {
		return m, files, fmt.Errorf("缺少 template.json")
	}
	return m, files, nil
}

func RunTemplateImport(args []string, deps Deps) int {
	fs := flag.NewFlagSet("truss template import", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	force := fs.Bool("force", false, "允许写入非空目录（覆盖同名文件）")
	agents := fs.String("agents", "", "覆盖模板 AGENTS.md 的文件")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 2 {
		fmt.Fprintln(os.Stderr, "用法: truss template import [-force] [--agents 文件] <模板.zip|目录> <目标目录>")
		return 2
	}
	abs, err := filepath.Abs(fs.Arg(1))
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss template import:", err)
		return 1
	}
	var custom []byte
	hasAgents := false
	if strings.TrimSpace(*agents) != "" {
		raw, err := os.ReadFile(*agents)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss template import: 读取 --agents 失败:", err)
			return 1
		}
		if len(raw) > 256<<10 || len(strings.TrimSpace(string(raw))) == 0 || !utf8.Valid(raw) {
			fmt.Fprintln(os.Stderr, "truss template import: --agents 必须是非空 UTF-8 文本且 <=256KiB")
			return 1
		}
		custom, hasAgents = raw, true
	}
	if err := ImportTemplateArchive(fs.Arg(0), abs, *force, custom, hasAgents, deps); err != nil {
		fmt.Fprintln(os.Stderr, "truss template import:", err)
		return 1
	}
	fmt.Printf("已导入模板到 %s\n下一步: truss project check .；启动宿主后再 truss build/plugin install 模板内声明的插件源码\n", abs)
	return 0
}

// ImportTemplateArchive 导入模板归档/目录到 abs；文件系统 helper 由 deps 提供。
func ImportTemplateArchive(source, abs string, force bool, customAgents []byte, hasAgents bool, deps Deps) error {
	if err := deps.TargetPrecheck(abs, force); err != nil {
		return err
	}
	_, targetStatErr := os.Stat(abs)
	targetExisted := targetStatErr == nil
	manifest, files, err := LoadTemplateArchive(source)
	if err != nil {
		return err
	}
	_ = manifest
	if len(files) == 0 {
		return fmt.Errorf("模板 files/ 为空")
	}
	name := templateProjectName(filepath.Base(abs))
	for rel, raw := range files {
		if utf8.Valid(raw) {
			files[rel] = bytes.ReplaceAll(raw, []byte("{{name}}"), []byte(name))
		}
	}
	if hasAgents {
		files["AGENTS.md"] = customAgents
	} else if _, ok := files["AGENTS.md"]; !ok {
		return fmt.Errorf("模板缺少 files/AGENTS.md（可用 --agents 提供）")
	}
	if _, ok := files["truss.project/project.json"]; !ok {
		return fmt.Errorf("模板缺少 files/truss.project/")
	}
	projectName := name
	if raw, ok := files["truss.project/project.json"]; ok {
		if sp, _ := project.ParseProjectSpec(raw); sp != nil && strings.TrimSpace(sp.Name) != "" {
			projectName = sp.Name
		}
	}
	ws := findExistingWorkspace(abs)
	var newWorkspaceJSON []byte
	if ws != nil {
		wsJSON, werr := registerInWorkspace(ws, abs, projectName)
		if werr != nil {
			return werr
		}
		newWorkspaceJSON = wsJSON
		for rel := range files {
			if rel == "truss.workspace" || strings.HasPrefix(rel, "truss.workspace/") {
				delete(files, rel)
			}
		}
	} else if _, ok := files["truss.workspace/workspace.json"]; !ok {
		files["truss.workspace/workspace.json"] = NewWorkspaceBytes(projectName, []workspace.ProjectRef{{ID: projectName, Path: "."}})
	}
	parent := filepath.Dir(abs)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".truss-template-import-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := deps.WriteNewFiles(tmp, files); err != nil {
		return err
	}
	if rep := project.CheckProjectDir(filepath.Join(tmp, "truss.project")); !rep.OK {
		return fmt.Errorf("模板项目校验失败: %v", rep.Violations)
	}
	if rerrs := deps.CheckRoadmapDir(tmp); len(rerrs) > 0 {
		return fmt.Errorf("模板 ROADMAP 校验失败: %v", rerrs)
	}
	if ws == nil {
		if rep := workspace.CheckDir(filepath.Join(tmp, "truss.workspace")); !rep.OK {
			return fmt.Errorf("模板 workspace 校验失败: %v", rep.Violations)
		}
	}
	type backupFile struct {
		existed bool
		data    []byte
	}
	backups := map[string]backupFile{}
	if targetExisted {
		for rel := range files {
			raw, rerr := deps.SafeReadExistingFile(abs, rel)
			if rerr == nil {
				backups[rel] = backupFile{existed: true, data: raw}
			} else if os.IsNotExist(rerr) {
				backups[rel] = backupFile{}
			}
		}
	}
	var createdDirs []string
	seenDir := map[string]bool{}
	if targetExisted {
		for rel := range files {
			dir := filepath.Dir(filepath.FromSlash(rel))
			for dir != "." && dir != string(filepath.Separator) {
				if !seenDir[dir] {
					seenDir[dir] = true
					if _, err := os.Lstat(filepath.Join(abs, dir)); os.IsNotExist(err) {
						createdDirs = append(createdDirs, dir)
					}
				}
				dir = filepath.Dir(dir)
			}
		}
	}
	restoreTarget := func() {
		for rel, b := range backups {
			if b.existed {
				_ = deps.SafeWriteExistingTree(abs, rel, b.data, 0o644)
			} else {
				_ = deps.SafeRemoveIfSafe(abs, rel)
			}
		}
		sort.Slice(createdDirs, func(i, j int) bool { return len(createdDirs[i]) > len(createdDirs[j]) })
		for _, dir := range createdDirs {
			_ = os.Remove(filepath.Join(abs, dir))
		}
	}
	if err := commitNewDir(tmp, abs, force, files, deps.WriteNewFiles); err != nil {
		if targetExisted {
			restoreTarget()
		}
		return err
	}
	if ws != nil {
		cfgPath := filepath.Join(ws.cfgDir, "workspace.json")
		old, _ := os.ReadFile(cfgPath)
		if err := os.WriteFile(cfgPath, newWorkspaceJSON, 0o644); err != nil {
			_ = os.WriteFile(cfgPath, old, 0o644)
			if targetExisted {
				restoreTarget()
			}
			if !targetExisted {
				_ = os.RemoveAll(abs)
			}
			return err
		}
		if rep := workspace.CheckDir(ws.cfgDir); !rep.OK {
			_ = os.WriteFile(cfgPath, old, 0o644)
			if targetExisted {
				restoreTarget()
			}
			if !targetExisted {
				_ = os.RemoveAll(abs)
			}
			return fmt.Errorf("模板 workspace 校验失败（已回滚）: %v", rep.Violations)
		}
	}
	return nil
}
