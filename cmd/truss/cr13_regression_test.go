package main

import (
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCR260CR268REPLQuotingAndWindowsPath(t *testing.T) {
	got := splitREPLLine(`run "C:\work\proj b" -reason 'hello world'`)
	want := []string{"run", `C:\work\proj b`, "-reason", "hello world"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("split = %#v, want %#v", got, want)
	}
}

func TestCR294RepeatedDaemonDoesNotRemoveAddr(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")
	data := t.TempDir()
	addrPath := filepath.Join(data, "truss.addr")
	if err := os.WriteFile(addrPath, []byte(addr), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, requested := range []string{addr, "127.0.0.1:1"} {
		if code := startDaemon(requested, data, time.Minute); code == 0 {
			t.Fatal("existing healthy daemon should refuse second start")
		}
		raw, err := os.ReadFile(addrPath)
		if err != nil || strings.TrimSpace(string(raw)) != addr {
			t.Fatalf("truss.addr was removed/changed after requested %q: err=%v raw=%q", requested, err, raw)
		}
	}
}

func TestCR293RootLinkWriteRejected(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	link := filepath.Join(root, "rootlink")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	var err error
	if runtime.GOOS == "windows" {
		err = exec.Command("cmd", "/C", "mklink", "/J", link, target).Run()
	} else {
		err = os.Symlink(target, link)
	}
	if err != nil {
		t.Skipf("cannot create link for test: %v", err)
	}
	defer os.Remove(link)
	if err := writeNewFiles(link, map[string][]byte{"outside.txt": []byte("x")}); err == nil {
		t.Fatal("root junction/symlink must be rejected")
	}
	if _, err := os.Stat(filepath.Join(target, "outside.txt")); err == nil {
		t.Fatal("write escaped through root link")
	}
}

func TestCR267CR269REPLProjectInjection(t *testing.T) {
	old := replCurrentProject
	defer func() { replCurrentProject = old }()
	replCurrentProject = "/tmp/A"
	for _, args := range [][]string{{"list"}, {"get", "r1"}, {"-workflow", "default", `C:\B`}} {
		got := hostFlagsForREPL("run", args, "127.0.0.1:1", "/d")
		if strings.Contains(strings.Join(got, " "), "-project") {
			t.Fatalf("explicit/list run should not inject -project: %v", got)
		}
	}
	got := hostFlagsForREPL("run", []string{"-workflow", "default"}, "127.0.0.1:1", "/d")
	if !strings.Contains(strings.Join(got, " "), "-project /tmp/A") {
		t.Fatalf("run without dir should inject project: %v", got)
	}
}

func TestCR276ReorderFlagsAfterPositional(t *testing.T) {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	addr := fs.String("addr", "", "")
	jsonOut := fs.Bool("json", false, "")
	args := reorderFlagsFor(fs, []string{"r1", "-addr", "127.0.0.1:1", "-json"})
	if err := fs.Parse(args); err != nil {
		t.Fatal(err)
	}
	if fs.NArg() != 1 || fs.Arg(0) != "r1" || *addr != "127.0.0.1:1" || !*jsonOut {
		t.Fatalf("parsed n=%d args=%v addr=%q json=%v", fs.NArg(), fs.Args(), *addr, *jsonOut)
	}
}

func TestCR257TemplateDirManifestLimit(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "template.json"), []byte(strings.Repeat("x", 1<<20+1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := loadTemplateArchive(dir); err == nil {
		t.Fatal("oversized template.json should be rejected")
	}
}

func TestCR281REPLUNCAndTrailingBackslash(t *testing.T) {
	got := splitREPLLine(`run \\server\share\ -reason "a b"`)
	want := []string{"run", `\\server\share\`, "-reason", "a b"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("UNC/trailing path split = %#v, want %#v", got, want)
	}
}

func TestCR295ShortNameDescriptionPrefix(t *testing.T) {
	if got := parameterizeLeadingName("a workspace（由 truss new 创建）", "a"); got != "{{name}} workspace（由 truss new 创建）" {
		t.Fatalf("short-name description = %q", got)
	}
	if got := parameterizeLeadingName("workspace", "a"); got != "workspace" {
		t.Fatalf("name must not rewrite inside another word: %q", got)
	}
}
