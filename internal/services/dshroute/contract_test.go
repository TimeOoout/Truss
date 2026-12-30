// 本文件（contract_test.go）：加载 truss.dsh-route/v1 共享 fixture，验证 Go 路由解析。
//
// JS router 的测试（cmd/truss/assets/dsh-router/router.test.mjs）读取同一份
// testdata/dsh-route/cases.json；修改路由规则必须同步 Go/JS/fixture。
//
// truss: v2.7.9-alpha

package dshroute

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/services/instanceregistry"
)

type dshRouteFixture struct {
	Schema string                `json:"schema"`
	Cases  []dshRouteFixtureCase `json:"cases"`
}

type dshRouteFixtureCase struct {
	Name     string                           `json:"name"`
	Cwd      string                           `json:"cwd"`
	Dirs     []string                         `json:"dirs"`
	Files    map[string]json.RawMessage       `json:"files"`
	Registry []dshRouteFixtureInstance        `json:"registry"`
	Health   map[string]dshRouteFixtureHealth `json:"health"`
	Env      map[string]string                `json:"env"`
	Options  dshRouteFixtureOptions           `json:"options"`
	Expect   dshRouteFixtureExpect            `json:"expect"`
}

type dshRouteFixtureInstance struct {
	ID         string   `json:"id"`
	Exe        string   `json:"exe"`
	DataDir    string   `json:"dataDir"`
	Workspace  string   `json:"workspace"`
	Projects   []string `json:"projects"`
	UpdatedAt  string   `json:"updatedAt"`
	Addr       string   `json:"addr"`
	PID        int      `json:"pid"`
	Version    string   `json:"version"`
	NotCreated []string `json:"notCreated"`
}

type dshRouteFixtureHealth struct {
	Alive   bool   `json:"alive"`
	PID     int    `json:"pid"`
	Version string `json:"version"`
}

type dshRouteFixtureOptions struct {
	DefaultTrussExe string `json:"defaultTrussExe"`
}

type dshRouteFixtureExpect struct {
	Decision      string   `json:"decision"`
	Source        string   `json:"source"`
	ProjectDir    string   `json:"projectDir"`
	DataDir       string   `json:"dataDir"`
	TrussExe      string   `json:"trussExe"`
	AllowWrite    *bool    `json:"allowWrite"`
	ErrorContains []string `json:"errorContains"`
}

func TestDSHRouteSharedFixture(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "dsh-route", "cases.json"))
	if err != nil {
		t.Fatalf("读取共享 fixture 失败: %v", err)
	}
	var fx dshRouteFixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("解析共享 fixture 失败: %v", err)
	}
	if fx.Schema != "truss.dsh-route/v1" {
		t.Fatalf("fixture schema=%q", fx.Schema)
	}
	if len(fx.Cases) < 20 {
		t.Fatalf("fixture 用例过少: %d", len(fx.Cases))
	}
	for _, tc := range fx.Cases {
		t.Run(tc.Name, func(t *testing.T) { runDSHRouteFixtureCase(t, tc) })
	}
}

func runDSHRouteFixtureCase(t *testing.T, tc dshRouteFixtureCase) {
	t.Helper()
	root := t.TempDir()
	abs := func(p string) string {
		if strings.TrimSpace(p) == "" {
			return ""
		}
		if filepath.IsAbs(p) {
			return filepath.Clean(p)
		}
		return filepath.Join(root, filepath.FromSlash(p))
	}
	mustMkdir := func(p string) {
		t.Helper()
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", p, err)
		}
	}
	mustWrite := func(p string, data []byte) {
		t.Helper()
		mustMkdir(filepath.Dir(p))
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
	}
	ensureFile := func(p string) {
		t.Helper()
		if p == "" {
			return
		}
		if _, err := os.Stat(p); err == nil {
			return
		}
		mustWrite(p, []byte("exe"))
	}

	for _, dir := range tc.Dirs {
		mustMkdir(abs(dir))
	}
	ensureFile(abs("bin/truss.exe"))
	for rel, raw := range tc.Files {
		content := []byte(raw)
		var text string
		if err := json.Unmarshal(raw, &text); err == nil {
			content = []byte(text)
		}
		mustWrite(abs(rel), content)
	}

	env := map[string]string{}
	for k, v := range tc.Env {
		env[k] = v
	}
	registryDir := abs("registry")
	if rel, ok := env[instanceregistry.DirEnv]; ok {
		registryDir = abs(rel)
	}
	env[instanceregistry.DirEnv] = registryDir
	mustMkdir(registryDir)

	defaultExe := abs(tc.Options.DefaultTrussExe)
	ensureFile(defaultExe)

	for _, inst := range tc.Registry {
		notCreated := map[string]bool{}
		for _, name := range inst.NotCreated {
			notCreated[name] = true
		}
		exeAbs := abs(inst.Exe)
		if !notCreated["exe"] {
			ensureFile(exeAbs)
		}
		dataAbs := abs(inst.DataDir)
		if !notCreated["dataDir"] {
			mustMkdir(dataAbs)
		}
		for i, relProject := range inst.Projects {
			projectAbs := abs(relProject)
			mustMkdir(filepath.Join(projectAbs, "truss.project"))
			rootDir := filepath.Join(dataAbs, "projects", fmt.Sprintf("p%d", i+1))
			mustMkdir(rootDir)
			mustWrite(filepath.Join(rootDir, "root.txt"), []byte(projectAbs+"\n"))
		}
		entry := instanceregistry.Instance{
			Schema:    instanceregistry.Schema,
			ID:        inst.ID,
			Exe:       exeAbs,
			DataDir:   dataAbs,
			Workspace: abs(inst.Workspace),
			Addr:      inst.Addr,
			PID:       inst.PID,
			Version:   inst.Version,
			UpdatedAt: inst.UpdatedAt,
		}
		if entry.UpdatedAt == "" {
			entry.UpdatedAt = "2026-12-30T00:00:00Z"
		}
		encoded, err := json.MarshalIndent(entry, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		mustWrite(filepath.Join(registryDir, inst.ID+".json"), append(encoded, '\n'))
	}

	oldOverride := instanceregistry.DirOverride
	instanceregistry.DirOverride = ""
	t.Cleanup(func() { instanceregistry.DirOverride = oldOverride })
	for k, v := range env {
		t.Setenv(k, v)
	}

	oldHealth := hostHealthAt
	hostHealthAt = func(addr string) instanceregistry.HostHealth {
		h, ok := tc.Health[addr]
		if !ok {
			return instanceregistry.HostHealth{}
		}
		return instanceregistry.HostHealth{Alive: h.Alive, PID: h.PID, Version: h.Version}
	}
	t.Cleanup(func() { hostHealthAt = oldHealth })

	route, err := ResolveHookRoute(abs(tc.Cwd))
	expect := tc.Expect
	if expect.Decision == "error" {
		if err == nil {
			t.Fatalf("期望错误（含 %v），实际得到 route=%+v", expect.ErrorContains, route)
		}
		for _, sub := range expect.ErrorContains {
			if !strings.Contains(err.Error(), sub) {
				t.Fatalf("错误 %q 不包含 %q", err.Error(), sub)
			}
		}
		return
	}
	if err != nil {
		t.Fatalf("未期望的错误: %v", err)
	}

	decision := "skip"
	var actual struct {
		Source     string
		ProjectDir string
		DataDir    string
		TrussExe   string
		AllowWrite bool
	}
	if route != nil && !(route.Source == "project-config" && !route.MCPEnabled) {
		decision = "route"
		exe := route.TrussExe
		if exe == "" {
			exe = defaultExe
		}
		actual.Source = route.Source
		actual.ProjectDir = route.ProjectDir
		actual.DataDir = route.DataDir
		actual.TrussExe = exe
		actual.AllowWrite = route.MCPAllowWrite
	}
	if expect.Decision == "skip" {
		if decision != "skip" {
			t.Fatalf("期望 skip，实际 route: %+v", route)
		}
		return
	}
	if expect.Decision != "route" || decision != "route" {
		t.Fatalf("期望 decision=%q，实际 %q（route=%+v）", expect.Decision, decision, route)
	}

	relOut := func(p string) string {
		if p == "" {
			return ""
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return filepath.ToSlash(p)
		}
		return filepath.ToSlash(rel)
	}
	samePath := func(got, want string) bool {
		if runtime.GOOS == "windows" {
			return strings.EqualFold(got, want)
		}
		return got == want
	}
	if actual.Source != expect.Source {
		t.Fatalf("source=%q want %q", actual.Source, expect.Source)
	}
	if got, want := relOut(actual.ProjectDir), expect.ProjectDir; !samePath(got, want) {
		t.Fatalf("projectDir=%q want %q", got, want)
	}
	if got, want := relOut(actual.DataDir), expect.DataDir; !samePath(got, want) {
		t.Fatalf("dataDir=%q want %q", got, want)
	}
	if got, want := relOut(actual.TrussExe), expect.TrussExe; !samePath(got, want) {
		t.Fatalf("trussExe=%q want %q", got, want)
	}
	if expect.AllowWrite == nil || actual.AllowWrite != *expect.AllowWrite {
		t.Fatalf("allowWrite=%v want %v", actual.AllowWrite, expect.AllowWrite)
	}
}
