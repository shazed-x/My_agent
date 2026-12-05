package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/shazed-x/My_agent/internal/config"
)

func TestUsePersistsInstalledOllamaModel(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ollama/api/tags" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"models":[{"name":"qwen2.5-coder:14b"}]}`))
	}))
	defer server.Close()
	cfg := config.Config{BaseURL: "https://gpu.example.ts.net/v1", OllamaURL: server.URL + "/ollama", Model: "coder"}
	if err := modelCommand([]string{"use", "qwen2.5-coder:14b"}, cfg); err != nil {
		t.Fatal(err)
	}
	got := config.Load()
	if got.Model != "ollama_chat/qwen2.5-coder:14b" {
		t.Fatalf("selected model = %q", got.Model)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), ".config", "my-agent", "config.json")); err != nil {
		t.Fatalf("config wasn't saved: %v", err)
	}
}

func TestNormalizeOllamaModel(t *testing.T) {
	if got := normalizeModel("qwen2.5-coder:14b"); got != "ollama_chat/qwen2.5-coder:14b" {
		t.Fatalf("normalized model = %q", got)
	}
	if got := normalizeModel("coder"); got != "coder" {
		t.Fatalf("alias changed = %q", got)
	}
}

func TestWorkspaceRootRejectsMissingDirectory(t *testing.T) {
	if _, err := workspaceRoot(filepath.Join(t.TempDir(), "missing-project")); err == nil {
		t.Fatal("expected missing workspace to be rejected")
	}
}
