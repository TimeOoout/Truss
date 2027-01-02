// 本文件（plugin_new_test.go）：`truss plugin new` 骨架生成、名称清洗/校验、非空目录保护与
// 生成物合规性（plugincheck + manifest 构建校验）测试。全部使用临时目录，不依赖宿主。
//
// truss: v2.7.12-alpha

package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/build"
	"github.com/TimeOoout/truss/internal/services/plugincheck"
)

// capturePluginNewOutput 捕获 stdout/stderr 并返回退出码（同包测试串行执行）。
func capturePluginNewOutput(fn func() int) (stdout, stderr string, code int) {
	oldOut, oldErr := os.Stdout, os.Stderr
	ro, wo, err := os.Pipe()
	if err != nil {
		return "", "", -1
	}
	re, we, err := os.Pipe()
	if err != nil {
		_ = ro.Close()
		_ = wo.Close()
		return "", "", -1
	}
	os.Stdout, os.Stderr = wo, we
	outCh := make(chan string, 1)
	errCh := make(chan string, 1)
	go func() { b, _ := io.ReadAll(ro); _ = ro.Close(); outCh <- string(b) }()
	go func() { b, _ := io.ReadAll(re); _ = re.Close(); errCh <- string(b) }()
	code = fn()
	_ = wo.Close()
	_ = we.Close()
	os.Stdout, os.Stderr = oldOut, oldErr
	return <-outCh, <-errCh, code
}

type pluginNewManifestView struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Publisher string `json:"publisher"`
	Tools     []struct {
		Name         string         `json:"name"`
		Description  string         `json:"description"`
		InputSchema  map[string]any `json:"inputSchema"`
		OutputSchema map[string]any `json:"outputSchema"`
	} `json:"tools"`
}

func readPluginNewManifest(t *testing.T, dir string) (pluginNewManifestView, []byte) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		t.Fatalf("读取生成的 plugin.json 失败: %v", err)
	}
	var view pluginNewManifestView
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatalf("生成的 plugin.json 不是合法 JSON: %v\n%s", err, raw)
	}
	return view, raw
}

func requirePluginNewFile(t *testing.T, dir, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("缺少生成文件 %s: %v", name, err)
	}
	return string(raw)
}

func TestPluginNewGeneratesPassingSkeleton(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "my-echo")

	stdout, stderr, code := capturePluginNewOutput(func() int {
		return runPlugin([]string{"new", target})
	})
	if code != 0 {
		t.Fatalf("truss plugin new exit=%d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "已生成 Python 插件骨架") || !strings.Contains(stdout, "local/my-echo@0.1.0") {
		t.Errorf("stdout 应包含生成摘要与插件标识: %s", stdout)
	}
	if strings.TrimSpace(stderr) != "" {
		t.Errorf("成功生成不应写 stderr: %s", stderr)
	}

	// 三个骨架文件。
	for _, name := range []string{"plugin.json", "plugin.py", "README.md"} {
		if _, err := os.Stat(filepath.Join(target, name)); err != nil {
			t.Fatalf("缺少生成文件 %s: %v", name, err)
		}
	}

	// plugin.json：合规 name/version/publisher/tools，tool 与字段都带 description。
	view, rawJSON := readPluginNewManifest(t, target)
	if view.Name != "my-echo" || view.Version != "0.1.0" || view.Publisher != "local" {
		t.Errorf("plugin.json 身份字段不对: %+v\n%s", view, rawJSON)
	}
	if len(view.Tools) != 1 || view.Tools[0].Name != "echo" {
		t.Fatalf("plugin.json 应只声明 echo 工具: %+v", view.Tools)
	}
	echo := view.Tools[0]
	if strings.TrimSpace(echo.Description) == "" {
		t.Error("echo 工具缺少 description")
	}
	if echo.InputSchema["type"] != "object" || echo.OutputSchema["type"] != "object" {
		t.Errorf("inputSchema/outputSchema 顶层必须是 type:object: %+v / %+v", echo.InputSchema, echo.OutputSchema)
	}
	inputProps, ok := echo.InputSchema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("inputSchema.properties 缺失或不是对象: %+v", echo.InputSchema)
	}
	msg, ok := inputProps["message"].(map[string]any)
	if !ok || msg["type"] != "string" || strings.TrimSpace(msg["description"].(string)) == "" {
		t.Errorf("message 字段 schema 必须是带 description 的 string: %+v", inputProps["message"])
	}
	required, ok := echo.InputSchema["required"].([]any)
	if !ok || len(required) != 1 || required[0] != "message" {
		t.Errorf("inputSchema.required 应为 [message]: %+v", echo.InputSchema["required"])
	}
	outputProps, ok := echo.OutputSchema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("outputSchema.properties 缺失或不是对象: %+v", echo.OutputSchema)
	}
	for _, key := range []string{"ok", "data"} {
		field, ok := outputProps[key].(map[string]any)
		if !ok || strings.TrimSpace(field["description"].(string)) == "" {
			t.Errorf("outputSchema.properties.%s 必须有 description: %+v", key, outputProps[key])
		}
	}

	// plugin.py：truss_sdk 用法、echo 示例与公开函数 docstring。
	py := requirePluginNewFile(t, target, "plugin.py")
	for _, want := range []string{
		`from truss_sdk import Plugin, Tool, serve`,
		`def echo(data):`,
		`"""Echo a required 'message' string back to the caller.`,
		`def main():`,
		`"""Register the echo tool and start serving`,
		`serve(Plugin(name="my-echo", tools=[Tool("echo", echo)]))`,
		`if __name__ == "__main__":`,
	} {
		if !strings.Contains(py, want) {
			t.Errorf("plugin.py 缺少 %q:\n%s", want, py)
		}
	}

	// README.md：说明文件、工具、构建/安装/接入。
	readme := requirePluginNewFile(t, target, "README.md")
	for _, want := range []string{"# my-echo", "--target=python", "local/my-echo", "0.1.0", "plugin-check"} {
		if !strings.Contains(readme, want) {
			t.Errorf("README.md 缺少 %q:\n%s", want, readme)
		}
	}

	// 生成物必须通过 plugincheck（SCHEMA/DOC/SIZE 全部规则，零违规）。
	rep, err := plugincheck.Check(target)
	if err != nil {
		t.Fatalf("plugincheck.Check(%q): %v", target, err)
	}
	if !rep.OK || len(rep.Violations) != 0 {
		t.Fatalf("生成的骨架应通过 plugincheck，实际 OK=%v violations=%v", rep.OK, rep.Violations)
	}
	if rep.Stats.Manifests != 1 {
		t.Errorf("plugincheck 应扫描到 1 个 plugin.json，实际 %d", rep.Stats.Manifests)
	}

	// 生成物必须能被现有 build 流程打包，并通过 manifest M-* 校验（python 目标不需要外部工具链）。
	outDir := t.TempDir()
	res, err := build.Build(context.Background(), build.Options{
		Dir:      target,
		Target:   build.TargetPython,
		OutDir:   outDir,
		WorkRoot: t.TempDir(),
	})
	if err != nil {
		t.Fatalf("生成的骨架应能 `truss build --target=python` 通过: %v", err)
	}
	manifestRaw, err := os.ReadFile(res.ManifestPath)
	if err != nil {
		t.Fatalf("读取构建清单失败: %v", err)
	}
	parsed, vs, perr := manifest.Parse(manifestRaw)
	if perr != nil {
		t.Fatalf("生成的清单无法解析: %v\n%s", perr, manifestRaw)
	}
	for _, v := range vs {
		if v.Severity == manifest.SeverityError {
			t.Errorf("生成的清单不应有 error 级校验违规: %s", v.String())
		}
	}
	if parsed.Declared.Mode != manifest.ModePython || parsed.Declared.Runtime.Command != "plugin.py" {
		t.Errorf("清单运行形态不对: mode=%q command=%q", parsed.Declared.Mode, parsed.Declared.Runtime.Command)
	}
	if len(parsed.Declared.Tools) != 1 || parsed.Declared.Tools[0].Name != "echo" {
		t.Errorf("构建清单应包含 echo 工具: %+v", parsed.Declared.Tools)
	}

	// 安装包应带入口、SDK 与清单。
	zr, err := zip.OpenReader(res.ArchivePath)
	if err != nil {
		t.Fatalf("打开生成的插件包失败: %v", err)
	}
	defer zr.Close()
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	for _, want := range []string{"manifest.json", "plugin.py", "truss_sdk.py"} {
		if !names[want] {
			t.Errorf("插件包缺少 %s: %v", want, names)
		}
	}
}

func TestPluginNewSanitizesDirectoryNames(t *testing.T) {
	cases := []struct {
		dirBase string
		want    string
	}{
		{"My Plugin!", "my-plugin"},
		{"hello_world", "hello-world"},
		{"123 Tool", "123-tool"},
		{"中文项目", "plugin"},
		{"already-good", "already-good"},
	}
	for _, tc := range cases {
		t.Run(tc.dirBase, func(t *testing.T) {
			target := filepath.Join(t.TempDir(), tc.dirBase)
			stdout, stderr, code := capturePluginNewOutput(func() int {
				return runPluginNew([]string{target})
			})
			if code != 0 {
				t.Fatalf("plugin new exit=%d stdout=%s stderr=%s", code, stdout, stderr)
			}
			view, _ := readPluginNewManifest(t, target)
			if view.Name != tc.want {
				t.Errorf("目录名 %q 应清洗为 %q，实际 %q", tc.dirBase, tc.want, view.Name)
			}
			if rep, err := plugincheck.Check(target); err != nil || !rep.OK || len(rep.Violations) != 0 {
				t.Errorf("清洗后的骨架应通过 plugincheck: err=%v rep=%+v", err, rep)
			}
		})
	}
}

func TestPluginNewRejectsInvalidOptionsAndNonEmptyDirectory(t *testing.T) {
	root := t.TempDir()

	// 非法 -name：拒绝并给出可改用值，且不创建目标目录。
	badNameTarget := filepath.Join(root, "bad-name-target")
	_, stderr, code := capturePluginNewOutput(func() int {
		return runPluginNew([]string{"-name", "Bad_Name", badNameTarget})
	})
	if code == 0 {
		t.Fatal("非法 -name 应失败")
	}
	if !strings.Contains(stderr, "插件名") || !strings.Contains(stderr, "bad-name") {
		t.Errorf("非法名称错误应给出原因与建议: %s", stderr)
	}
	if _, err := os.Stat(badNameTarget); !os.IsNotExist(err) {
		t.Error("校验失败时不应创建目标目录")
	}

	// 非法 -publisher。
	_, stderr, code = capturePluginNewOutput(func() int {
		return runPluginNew([]string{"-publisher", "bad publisher!", filepath.Join(root, "pub-bad")})
	})
	if code == 0 || !strings.Contains(stderr, "发布者") {
		t.Errorf("非法 publisher 应失败并说明原因: code=%d stderr=%s", code, stderr)
	}

	// 非法 -version（manifest 需要 MAJOR.MINOR.PATCH）。
	_, stderr, code = capturePluginNewOutput(func() int {
		return runPluginNew([]string{"-version", "1.0", filepath.Join(root, "ver-bad")})
	})
	if code == 0 || !strings.Contains(stderr, "版本号") {
		t.Errorf("非法 version 应失败并说明原因: code=%d stderr=%s", code, stderr)
	}

	// 目标是已存在的普通文件。
	fileTarget := filepath.Join(root, "a-file")
	if err := os.WriteFile(fileTarget, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, code = capturePluginNewOutput(func() int { return runPluginNew([]string{fileTarget}) })
	if code == 0 || !strings.Contains(stderr, "不是目录") {
		t.Errorf("目标是文件时应失败: code=%d stderr=%s", code, stderr)
	}

	// 缺少/多余位置参数是用法错误。
	if _, stderr, code = capturePluginNewOutput(func() int { return runPluginNew(nil) }); code != 2 || !strings.Contains(stderr, "用法") {
		t.Errorf("缺少目录应返回 2 并打印用法: code=%d stderr=%s", code, stderr)
	}
	if _, _, code = capturePluginNewOutput(func() int {
		return runPluginNew([]string{filepath.Join(root, "a"), filepath.Join(root, "b")})
	}); code != 2 {
		t.Errorf("多余位置参数应返回 2，实际 %d", code)
	}

	// 非空目录：默认拒绝，不覆盖已有文件，不写入新文件。
	nonEmpty := filepath.Join(root, "non-empty")
	if err := os.MkdirAll(nonEmpty, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(nonEmpty, "keep.txt")
	oldPy := "old python content\n"
	if err := os.WriteFile(keep, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nonEmpty, "plugin.py"), []byte(oldPy), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, code = capturePluginNewOutput(func() int { return runPluginNew([]string{nonEmpty}) })
	if code == 0 {
		t.Fatal("非空目录不带 -force 应失败")
	}
	if !strings.Contains(stderr, "非空") || !strings.Contains(stderr, "-force") {
		t.Errorf("非空目录错误应提示 -force: %s", stderr)
	}
	if got, _ := os.ReadFile(keep); string(got) != "keep me" {
		t.Error("拒绝写入时不应改动已有文件")
	}
	if got, _ := os.ReadFile(filepath.Join(nonEmpty, "plugin.py")); string(got) != oldPy {
		t.Error("拒绝写入时不应覆盖已有 plugin.py")
	}
	if _, err := os.Stat(filepath.Join(nonEmpty, "plugin.json")); !os.IsNotExist(err) {
		t.Error("拒绝写入时不应生成 plugin.json")
	}

	// -force 允许写入（放在位置参数之后也应被解析）：覆盖同名生成文件，保留其它文件。
	stdout, stderr, code := capturePluginNewOutput(func() int { return runPluginNew([]string{nonEmpty, "-force"}) })
	if code != 0 {
		t.Fatalf("-force 应允许写入非空目录: code=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	if got, _ := os.ReadFile(keep); string(got) != "keep me" {
		t.Error("-force 不应删除目录里的其它文件")
	}
	if py := requirePluginNewFile(t, nonEmpty, "plugin.py"); py == oldPy || !strings.Contains(py, "def echo(data):") {
		t.Error("-force 应覆盖同名生成的 plugin.py")
	}
	if _, raw := readPluginNewManifest(t, nonEmpty); len(raw) == 0 {
		t.Error("-force 应生成合法 plugin.json")
	}
	if _, err := os.Stat(filepath.Join(nonEmpty, "README.md")); err != nil {
		t.Errorf("-force 应生成 README.md: %v", err)
	}
	// 已有生成文件后再次不带 -force 仍应拒绝（幂等保护）。
	if _, _, code = capturePluginNewOutput(func() int { return runPluginNew([]string{nonEmpty}) }); code == 0 {
		t.Error("已有生成文件的目录再次生成应要求 -force")
	}
}

func TestPluginNewCustomFlags(t *testing.T) {
	target := filepath.Join(t.TempDir(), "whatever")
	stdout, stderr, code := capturePluginNewOutput(func() int {
		return runPluginNew([]string{"-name", "custom-tool", "-publisher", "github.com/acme", "-version", "2.3.4", target})
	})
	if code != 0 {
		t.Fatalf("自定义参数生成失败: code=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "github.com/acme/custom-tool@2.3.4") {
		t.Errorf("stdout 应回显自定义插件标识: %s", stdout)
	}
	view, _ := readPluginNewManifest(t, target)
	if view.Name != "custom-tool" || view.Publisher != "github.com/acme" || view.Version != "2.3.4" {
		t.Errorf("自定义参数未写入 plugin.json: %+v", view)
	}
	py := requirePluginNewFile(t, target, "plugin.py")
	if !strings.Contains(py, `serve(Plugin(name="custom-tool"`) {
		t.Errorf("plugin.py 应使用自定义插件名:\n%s", py)
	}
	readme := requirePluginNewFile(t, target, "README.md")
	if !strings.Contains(readme, "github.com/acme/custom-tool") || !strings.Contains(readme, "2.3.4") {
		t.Errorf("README 应写明自定义标识与版本:\n%s", readme)
	}
	if _, err := plugincheck.Check(target); err != nil {
		t.Fatalf("plugincheck: %v", err)
	}
}
