package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shazed-x/My_agent/internal/tools"
)

func TestToolLoopWritesWorkspaceFile(t *testing.T) {
	root := t.TempDir()
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		var req struct {
			Model    string           `json:"model"`
			Messages []map[string]any `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Model != "coder" {
			t.Errorf("model alias = %s", req.Model)
		}
		w.Header().Set("Content-Type", "application/json")
		calls++
		if calls == 1 {
			args, _ := json.Marshal(map[string]string{"path": "src/hi.txt", "content": "hello"})
			payload := map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"id": "c1", "type": "function", "function": map[string]string{"name": "write_file", "arguments": string(args)}}}}}}}
			_ = json.NewEncoder(w).Encode(payload)
			return
		}
		if req.Messages[len(req.Messages)-1]["role"] != "tool" {
			t.Error("tool result missing")
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"done"}}]}`))
	}))
	defer server.Close()
	a := Agent{BaseURL: server.URL + "/v1", Model: "coder", MaxIterations: 3, Tools: tools.Registry{Root: root}}
	got, err := a.Run(context.Background(), "create a file")
	if err != nil {
		t.Fatal(err)
	}
	if got != "done" {
		t.Fatalf("got %q", got)
	}
	b, err := os.ReadFile(filepath.Join(root, "src", "hi.txt"))
	if err != nil || string(b) != "hello" {
		t.Fatalf("file=%q err=%v", b, err)
	}
}

func TestStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"hello\"}}]}\n\ndata: [DONE]\n\n"))
	}))
	defer server.Close()
	var b strings.Builder
	a := Agent{BaseURL: server.URL + "/v1", Model: "default"}
	if err := a.Stream(context.Background(), "hi", &b); err != nil {
		t.Fatal(err)
	}
	if b.String() != "hello" {
		t.Fatalf("got %q", b.String())
	}
}
