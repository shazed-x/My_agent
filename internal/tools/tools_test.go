package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteReadAndSearch(t *testing.T) {
	root := t.TempDir()
	r := Registry{Root: root}
	writeArgs, _ := json.Marshal(map[string]string{"path": "src/main.go", "content": "package main\nvar marker = true\n"})
	if got := r.Call("write_file", writeArgs); got == "" {
		t.Fatal("empty write result")
	}
	readArgs, _ := json.Marshal(map[string]string{"path": "src/main.go"})
	if got := r.Call("read_file", readArgs); got != "package main\nvar marker = true\n" {
		t.Fatalf("read got %q", got)
	}
	searchArgs, _ := json.Marshal(map[string]string{"query": "marker"})
	if got := r.Call("search_files", searchArgs); got == "" {
		t.Fatal("expected search match")
	}
}

func TestRejectWorkspaceEscapeAndSymlink(t *testing.T) {
	root := t.TempDir()
	r := Registry{Root: root}
	args, _ := json.Marshal(map[string]string{"path": "../outside", "content": "bad"})
	if got := r.Call("write_file", args); got == "" || !contains(got, "outside workspace") {
		t.Fatalf("escape result %s", got)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	args, _ = json.Marshal(map[string]string{"path": "linked/file", "content": "bad"})
	if got := r.Call("write_file", args); !contains(got, "outside workspace") {
		t.Fatalf("symlink result %s", got)
	}
}

func TestShellExecutableAllowlist(t *testing.T) {
	r := Registry{Root: t.TempDir()}
	args, _ := json.Marshal(map[string][]string{"argv": {"rm", "-rf", "/"}})
	if got := r.Call("run_command", args); !contains(got, "not allowlisted") {
		t.Fatalf("unexpected result %s", got)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
