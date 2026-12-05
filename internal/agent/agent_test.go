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

func TestRepeatedToolCallStopsLoop(t *testing.T) {
	root := t.TempDir()
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		args, _ := json.Marshal(map[string]string{"path": "."})
		payload := map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"id": "c1", "type": "function", "function": map[string]string{"name": "list_files", "arguments": string(args)}}}}}}}
		_ = json.NewEncoder(w).Encode(payload)
	}))
	defer server.Close()
	a := Agent{BaseURL: server.URL + "/v1", Model: "coder", MaxIterations: 16, Tools: tools.Registry{Root: root}}
	_, err := a.Run(context.Background(), "inspect this project")
	if err == nil || !strings.Contains(err.Error(), "stopped a model loop") {
		t.Fatalf("expected loop guard error, got %v", err)
	}
	if calls != 3 {
		t.Fatalf("expected 3 gateway calls before stopping, got %d", calls)
	}
}

func TestCanonicalArgumentsNormalizeEquivalentPaths(t *testing.T) {
	first := canonicalArguments(json.RawMessage(`{"path":"."}`))
	second := canonicalArguments(json.RawMessage(`{"path":"./"}`))
	if first != second {
		t.Fatalf("equivalent paths differ: %s != %s", first, second)
	}
}

func TestStreamCanCallTools(t *testing.T) {
	root := t.TempDir()
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "text/event-stream")
		if calls == 1 {
			_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c1\",\"type\":\"function\",\"function\":{\"name\":\"write_file\",\"arguments\":\"{\\\"path\\\":\\\"stream.txt\\\",\\\"content\\\":\\\"ok\\\"}\"}}]}}]}\n\ndata: [DONE]\n\n"))
			return
		}
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"finished\"}}]}\n\ndata: [DONE]\n\n"))
	}))
	defer server.Close()
	var output strings.Builder
	a := Agent{BaseURL: server.URL + "/v1", Model: "coder", MaxIterations: 4, Tools: tools.Registry{Root: root}}
	if err := a.Stream(context.Background(), "create a file", &output); err != nil {
		t.Fatal(err)
	}
	if output.String() != "finished" || calls != 2 {
		t.Fatalf("output=%q gateway_calls=%d", output.String(), calls)
	}
	if b, err := os.ReadFile(filepath.Join(root, "stream.txt")); err != nil || string(b) != "ok" {
		t.Fatalf("file=%q err=%v", b, err)
	}
}
