package ollama

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestList(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ollama/api/tags" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"models":[{"name":"qwen2.5-coder:14b","size":123}]}`))
	}))
	defer server.Close()
	models, err := (Client{BaseURL: server.URL + "/ollama"}).List(context.Background())
	if err != nil || len(models) != 1 || models[0].Name != "qwen2.5-coder:14b" || models[0].Size != 123 {
		t.Fatalf("models=%+v err=%v", models, err)
	}
}

func TestPullStreamsProgress(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/ollama/api/pull" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte("{\"status\":\"downloading\",\"total\":100,\"completed\":50}\n{\"status\":\"success\"}\n"))
	}))
	defer server.Close()
	var output strings.Builder
	err := (Client{BaseURL: server.URL + "/ollama"}).Pull(context.Background(), "hf.co/example/model:Q4_K_M", &output)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "50%") || !strings.Contains(output.String(), "success") {
		t.Fatalf("progress output = %q", output.String())
	}
}

func TestPullRejectsEmptyTag(t *testing.T) {
	err := (Client{BaseURL: "http://127.0.0.1"}).Pull(context.Background(), "\n", nil)
	if err == nil {
		t.Fatal("expected invalid model error")
	}
}
