// 本文件（project_registry_test.go）：`truss project list|remove` 离线扫描/离线删除、
// 在线 admin API 优先与回退、输入解析及 REPL flag 注入测试（018）。
//
// truss: v2.7.5-alpha

package main

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/host"
)

// captureProjectOutput captures stdout and stderr while fn runs (tests in this package are sequential).
func captureProjectOutput(fn func() int) (stdout, stderr string, code int) {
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

func closedLoopbackAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("cannot bind loopback: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return "http://" + addr
}

// writeCLIProjectRegistration seeds <data>/projects/<id> for root and returns its id/pjDir.
func writeCLIProjectRegistration(t *testing.T, data, root, token string) (id, pjDir string) {
	t.Helper()
	pjDir = filepath.Join(root, "truss.project")
	if err := os.MkdirAll(pjDir, 0o755); err != nil {
		t.Fatal(err)
	}
	id = host.ProjectIDFor(pjDir)
	if err := host.WriteProjectRegistration(data, id, token, filepath.Dir(host.CanonicalProjectDir(pjDir))); err != nil {
		t.Fatal(err)
	}
	return id, pjDir
}

func writeCLIAdminToken(t *testing.T, data, token string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(data, "admin.token"), []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestProjectListOfflineScan(t *testing.T) {
	data := t.TempDir()
	id1, _ := writeCLIProjectRegistration(t, data, filepath.Join(t.TempDir(), "p1"), "tok1")
	id2, _ := writeCLIProjectRegistration(t, data, filepath.Join(t.TempDir(), "p2"), "")
	// runs-only 合法 ID 目录与非法 ID 目录都不算已注册项目。
	if err := os.MkdirAll(filepath.Join(data, "projects", "0123456789abcdef", "runs", "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(data, "projects", "bad-id", "rounds"), 0o755); err != nil {
		t.Fatal(err)
	}

	out, _, code := captureProjectOutput(func() int {
		return runProject([]string{"list", "-data", data, "-addr", closedLoopbackAddr(t)})
	})
	if code != 0 {
		t.Fatalf("offline list exit=%d out=%q", code, out)
	}
	if !strings.Contains(out, id1) || !strings.Contains(out, id2) {
		t.Fatalf("offline list 应包含两个注册项目:\n%s", out)
	}
	if strings.Contains(out, "0123456789abcdef") || strings.Contains(out, "bad-id") {
		t.Fatalf("offline list 不应包含未注册/非法目录:\n%s", out)
	}
	if !strings.Contains(out, "RUNTIME") || !strings.Contains(out, "ACTIVE") {
		t.Fatalf("offline list 表头缺少运行态列:\n%s", out)
	}

	out, _, code = captureProjectOutput(func() int {
		return runProject([]string{"list", "-json", "-data", data, "-addr", closedLoopbackAddr(t)})
	})
	if code != 0 {
		t.Fatalf("offline list -json exit=%d out=%q", code, out)
	}
	var parsed struct {
		Projects []host.ProjectSummary `json:"projects"`
	}
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("offline list -json 不是合法 JSON: %v out=%q", err, out)
	}
	if len(parsed.Projects) != 2 {
		t.Fatalf("offline -json 应有 2 个项目: %+v", parsed.Projects)
	}
	byID := map[string]host.ProjectSummary{}
	for _, p := range parsed.Projects {
		byID[p.ID] = p
	}
	p1, ok := byID[id1]
	if !ok || !p1.Registered || !p1.HasToken || p1.InMemory || p1.Runtime || p1.Active || p1.ActiveRuns != 0 {
		t.Fatalf("offline 项目 1 字段不对: ok=%v %+v", ok, p1)
	}
	if p2, ok := byID[id2]; !ok || !p2.Registered || p2.HasToken {
		t.Fatalf("offline 项目 2 字段不对: ok=%v %+v", ok, p2)
	}
}

func TestProjectListFallsBackOfflineWhenHostUnreachable(t *testing.T) {
	data := t.TempDir()
	writeCLIAdminToken(t, data, "admintok")
	id, _ := writeCLIProjectRegistration(t, data, filepath.Join(t.TempDir(), "p1"), "tok1")
	out, errOut, code := captureProjectOutput(func() int {
		return runProjectList([]string{"-data", data, "-addr", closedLoopbackAddr(t)})
	})
	if code != 0 || !strings.Contains(out, id) {
		t.Fatalf("宿主不可达应回退离线扫描: code=%d out=%q stderr=%q", code, out, errOut)
	}
	if !strings.Contains(errOut, "离线") {
		t.Fatalf("回退离线应在 stderr 提示: %q", errOut)
	}
}

func TestProjectListUsesAdminAPI(t *testing.T) {
	data := t.TempDir()
	writeCLIAdminToken(t, data, "admintok")
	var gotMethod, gotPath, gotToken string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotToken = r.Method, r.URL.Path, r.Header.Get("X-Truss-Token")
		if r.Method != http.MethodGet || r.URL.Path != "/v1/admin/projects" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"projects":[{"id":"0123456789abcdef","root":"D:/p","pjDir":"D:/p/truss.project","registered":true,"hasToken":true,"inMemory":true,"runtime":true,"active":true,"activeRuns":2}]}`))
	}))
	defer srv.Close()

	out, _, code := captureProjectOutput(func() int {
		return runProject([]string{"list", "-addr", srv.URL, "-data", data})
	})
	if code != 0 {
		t.Fatalf("online list exit=%d out=%q", code, out)
	}
	if gotMethod != http.MethodGet || gotPath != "/v1/admin/projects" || gotToken != "admintok" {
		t.Fatalf("online list 请求不对: method=%q path=%q token=%q", gotMethod, gotPath, gotToken)
	}
	if !strings.Contains(out, "0123456789abcdef") || !strings.Contains(out, "D:/p") || !strings.Contains(out, "yes(2)") || !strings.Contains(out, "yes") {
		t.Fatalf("online list 应展示运行态:\n%s", out)
	}

	out, _, code = captureProjectOutput(func() int {
		return runProject([]string{"list", "-json", "-addr", srv.URL, "-data", data})
	})
	if code != 0 {
		t.Fatalf("online list -json exit=%d out=%q", code, out)
	}
	var parsed struct {
		Projects []host.ProjectSummary `json:"projects"`
	}
	if err := json.Unmarshal([]byte(out), &parsed); err != nil || len(parsed.Projects) != 1 {
		t.Fatalf("online -json 应透传宿主响应: err=%v out=%q", err, out)
	}
	if p := parsed.Projects[0]; p.ID != "0123456789abcdef" || !p.Runtime || !p.Active || p.ActiveRuns != 2 {
		t.Fatalf("online -json 运行态字段不对: %+v", p)
	}
}

func TestProjectListReportsHostHTTPError(t *testing.T) {
	data := t.TempDir()
	writeCLIAdminToken(t, data, "admintok")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"boom"}`))
	}))
	defer srv.Close()
	_, errOut, code := captureProjectOutput(func() int {
		return runProjectList([]string{"-data", data, "-addr", srv.URL})
	})
	if code != 1 || !strings.Contains(errOut, "500") {
		t.Fatalf("宿主 HTTP 错误应失败并提示: code=%d stderr=%q", code, errOut)
	}
}

func TestProjectRemoveOfflineOnUnreachableHost(t *testing.T) {
	data := t.TempDir()
	writeCLIAdminToken(t, data, "admintok")
	root := filepath.Join(t.TempDir(), "p1")
	id, pjDir := writeCLIProjectRegistration(t, data, root, "ptok")
	keepRun := filepath.Join(host.ProjectRegistrationDir(data, id), "runs", "workflows", "r1", "run.json")
	if err := os.MkdirAll(filepath.Dir(keepRun), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keepRun, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, errOut, code := captureProjectOutput(func() int {
		return runProject([]string{"remove", root, "-data", data, "-addr", closedLoopbackAddr(t)})
	})
	if code != 0 || !strings.Contains(out, id) {
		t.Fatalf("宿主不可达应离线注销: code=%d out=%q stderr=%q", code, out, errOut)
	}
	if !strings.Contains(errOut, "离线") {
		t.Fatalf("离线注销应提示: %q", errOut)
	}
	for _, name := range []string{"root.txt", "project.token"} {
		if _, err := os.Stat(filepath.Join(host.ProjectRegistrationDir(data, id), name)); !os.IsNotExist(err) {
			t.Fatalf("注册文件 %s 应被离线删除: %v", name, err)
		}
	}
	if _, err := os.Stat(keepRun); err != nil {
		t.Fatalf("runs 数据应保留: %v", err)
	}
	if _, err := os.Stat(pjDir); err != nil {
		t.Fatalf("项目源码/工作区不得被删除: %v", err)
	}
	out, _, code = captureProjectOutput(func() int {
		return runProjectList([]string{"-data", data, "-addr", closedLoopbackAddr(t)})
	})
	if code != 0 || strings.Contains(out, id) {
		t.Fatalf("离线注销后 list 不应再包含项目: code=%d out=%q", code, out)
	}
}

func TestProjectRemoveOfflineWithoutAdminTokenAndInputForms(t *testing.T) {
	cases := []struct {
		name  string
		argFn func(id, root string) string
	}{
		{"项目根目录", func(_, root string) string { return root }},
		{"project 前缀", func(id, _ string) string { return "project:" + id }},
		{"16 位 id", func(id, _ string) string { return id }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := t.TempDir()
			root := filepath.Join(t.TempDir(), "p1")
			id, _ := writeCLIProjectRegistration(t, data, root, "ptok")
			out, errOut, code := captureProjectOutput(func() int {
				return runProjectRemove([]string{tc.argFn(id, root), "-data", data, "-addr", closedLoopbackAddr(t)})
			})
			if code != 0 || !strings.Contains(out, id) {
				t.Fatalf("离线注销失败: code=%d out=%q stderr=%q", code, out, errOut)
			}
			if _, err := os.Stat(filepath.Join(host.ProjectRegistrationDir(data, id), "project.token")); !os.IsNotExist(err) {
				t.Fatalf("注册文件应被离线删除: %v", err)
			}
		})
	}
	// 未注册项目：离线删除应失败且不创建任何文件。
	data := t.TempDir()
	_, errOut, code := captureProjectOutput(func() int {
		return runProjectRemove([]string{"0123456789abcdef", "-data", data, "-addr", closedLoopbackAddr(t)})
	})
	if code != 1 || !strings.Contains(errOut, "未找到已注册项目") {
		t.Fatalf("未注册项目应失败并提示: code=%d stderr=%q", code, errOut)
	}
}

func TestProjectRemoveOnlineCallsDeleteAPI(t *testing.T) {
	data := t.TempDir()
	writeCLIAdminToken(t, data, "admintok")
	root := filepath.Join(t.TempDir(), "p1")
	id, _ := writeCLIProjectRegistration(t, data, root, "ptok")
	var gotMethod, gotPath, gotToken string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotToken = r.Method, r.URL.Path, r.Header.Get("X-Truss-Token")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"project":{"id":"` + id + `","root":"D:/p1","registered":false,"hasToken":false,"inMemory":false,"runtime":false,"active":false,"activeRuns":0}}`))
	}))
	defer srv.Close()
	out, _, code := captureProjectOutput(func() int {
		return runProjectRemove([]string{id, "-addr", srv.URL, "-data", data})
	})
	if code != 0 || !strings.Contains(out, id) || !strings.Contains(out, "D:/p1") {
		t.Fatalf("online remove 应成功并展示 root: code=%d out=%q", code, out)
	}
	if gotMethod != http.MethodDelete || gotPath != "/v1/admin/projects/"+id || gotToken != "admintok" {
		t.Fatalf("online remove 请求不对: method=%q path=%q token=%q", gotMethod, gotPath, gotToken)
	}
	// 在线成功时删除注册文件是宿主职责；CLI 不应自行离线删除。
	if _, err := os.Stat(filepath.Join(host.ProjectRegistrationDir(data, id), "project.token")); err != nil {
		t.Fatalf("online remove 不应由 CLI 自行删除注册文件: %v", err)
	}
}

func TestProjectRemoveOnlineRejectedLeavesRegistration(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		wantSub string
	}{
		{"活动 run 409", http.StatusConflict, `{"error":"项目有活动运行"}`, "409"},
		{"未注册 404", http.StatusNotFound, `{"error":"项目未注册"}`, "404"},
		{"非法 ID 400", http.StatusBadRequest, `{"error":"非法项目 ID"}`, "400"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := t.TempDir()
			writeCLIAdminToken(t, data, "admintok")
			id, _ := writeCLIProjectRegistration(t, data, filepath.Join(t.TempDir(), "p1"), "ptok")
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			_, errOut, code := captureProjectOutput(func() int {
				return runProjectRemove([]string{id, "-addr", srv.URL, "-data", data})
			})
			if code != 1 || !strings.Contains(errOut, tc.wantSub) {
				t.Fatalf("宿主拒绝应失败并透出状态码: code=%d stderr=%q", code, errOut)
			}
			if _, err := os.Stat(filepath.Join(host.ProjectRegistrationDir(data, id), "project.token")); err != nil {
				t.Fatalf("宿主拒绝时不得离线删除注册文件: %v", err)
			}
		})
	}
}

func TestProjectRemoveRefusesOfflineWhenSameDataDirHostHealthy(t *testing.T) {
	data := t.TempDir()
	id, _ := writeCLIProjectRegistration(t, data, filepath.Join(t.TempDir(), "p1"), "ptok")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			_, _ = w.Write([]byte(`{"status":"ok"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	if err := os.WriteFile(filepath.Join(data, "truss.addr"), []byte(strings.TrimPrefix(srv.URL, "http://")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, errOut, code := captureProjectOutput(func() int {
		return runProjectRemove([]string{id, "-data", data})
	})
	if code != 1 {
		t.Fatalf("同 dataDir 宿主运行但无 admin.token 时应拒绝离线删除: code=%d out=%q stderr=%q", code, out, errOut)
	}
	if !strings.Contains(errOut, "admin.token") {
		t.Fatalf("应提示缺少 admin.token: %q", errOut)
	}
	if strings.Contains(out, "已离线注销") {
		t.Fatalf("拒绝时不应输出注销成功: %q", out)
	}
	if _, err := os.Stat(filepath.Join(host.ProjectRegistrationDir(data, id), "project.token")); err != nil {
		t.Fatalf("拒绝时注册文件应保留: %v", err)
	}
}

func TestProjectRemoveNoOfflineDeleteWhenHostHealthyButRequestFails(t *testing.T) {
	data := t.TempDir()
	writeCLIAdminToken(t, data, "admintok")
	id, _ := writeCLIProjectRegistration(t, data, filepath.Join(t.TempDir(), "p1"), "ptok")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			_, _ = w.Write([]byte(`{"status":"ok"}`))
			return
		}
		panic(http.ErrAbortHandler) // 模拟连接中断：DELETE 无响应但宿主健康
	}))
	defer srv.Close()
	_, errOut, code := captureProjectOutput(func() int {
		return runProjectRemove([]string{id, "-addr", srv.URL, "-data", data})
	})
	if code != 1 || !strings.Contains(errOut, "未修改注册文件") {
		t.Fatalf("宿主健康但请求失败时不得离线删除: code=%d stderr=%q", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(host.ProjectRegistrationDir(data, id), "project.token")); err != nil {
		t.Fatalf("请求失败时注册文件应保留: %v", err)
	}
}

func TestResolveProjectIDArg(t *testing.T) {
	root := filepath.Join(t.TempDir(), "p1")
	pjDir := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(pjDir, 0o755); err != nil {
		t.Fatal(err)
	}
	want := host.ProjectIDFor(pjDir)
	for _, arg := range []string{want, "project:" + want, root, pjDir, filepath.Join(root, "sub")} {
		got, err := resolveProjectIDArg(arg)
		if err != nil || got != want {
			t.Fatalf("resolveProjectIDArg(%q) = %q, %v; want %q", arg, got, err, want)
		}
	}
	// 项目源目录已删除时仍可用 <root>/truss.project 推导 ID。
	goneRoot := filepath.Join(t.TempDir(), "gone-root")
	wantGone := host.ProjectIDFor(filepath.Join(goneRoot, "truss.project"))
	if got, err := resolveProjectIDArg(goneRoot); err != nil || got != wantGone {
		t.Fatalf("已删除项目根目录解析不对: got=%q err=%v want=%q", got, err, wantGone)
	}
	if _, err := resolveProjectIDArg("project:xyz"); err == nil {
		t.Fatal("非法 project:<id> 应报错")
	}
	if _, err := resolveProjectIDArg(""); err == nil {
		t.Fatal("空参数应报错")
	}
}

func TestProjectREPLHostFlagsInjection(t *testing.T) {
	if got := strings.Join(hostFlagsForREPL("project", []string{"list"}, "127.0.0.1:7000", "D:/data"), " "); got != "list -addr 127.0.0.1:7000 -data D:/data" {
		t.Fatalf("project list REPL flags = %q", got)
	}
	if got := strings.Join(hostFlagsForREPL("project", []string{"remove", "abc"}, "127.0.0.1:7000", "D:/data"), " "); got != "remove -addr 127.0.0.1:7000 -data D:/data abc" {
		t.Fatalf("project remove REPL flags = %q", got)
	}
	if got := strings.Join(hostFlagsForREPL("project", []string{"check", "."}, "127.0.0.1:7000", "D:/data"), " "); got != "check ." {
		t.Fatalf("project check 不应注入 host flags: %q", got)
	}
}
