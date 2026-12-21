package main

import (
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCR260CR268REPLQuotingAndWindowsPath(t *testing.T) {
	got := splitREPLLine(`run "C:\work\proj b" -reason 'hello world'`)
	want := []string{"run", `C:\work\proj b`, "-reason", "hello world"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("split = %#v, want %#v", got, want)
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
