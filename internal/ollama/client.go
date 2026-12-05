package ollama

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Model struct {
	Name       string    `json:"name"`
	Size       int64     `json:"size"`
	ModifiedAt time.Time `json:"modified_at"`
}

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func (c Client) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 30 * time.Minute}
}

func (c Client) request(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		return nil, fmt.Errorf("Ollama management URL is not configured; rerun `my-agent setup` and select Ollama on the GPU server")
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("Ollama server request failed: %w", err)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		defer res.Body.Close()
		data, _ := io.ReadAll(io.LimitReader(res.Body, 4000))
		return nil, fmt.Errorf("Ollama server returned HTTP %s: %s", res.Status, strings.TrimSpace(string(data)))
	}
	return res, nil
}

func (c Client) List(ctx context.Context) ([]Model, error) {
	res, err := c.request(ctx, http.MethodGet, "/api/tags", nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var result struct {
		Models []Model `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode Ollama model list: %w", err)
	}
	return result.Models, nil
}

func (c Client) Pull(ctx context.Context, name string, out io.Writer) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 256 || strings.ContainsAny(name, "\r\n\x00") {
		return fmt.Errorf("enter a valid Ollama model tag, for example qwen2.5-coder:14b or hf.co/owner/repo:Q4_K_M")
	}
	body, _ := json.Marshal(map[string]any{"model": name, "stream": true})
	res, err := c.request(ctx, http.MethodPost, "/api/pull", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	reader := bufio.NewReader(io.LimitReader(res.Body, 16<<20))
	decoder := json.NewDecoder(reader)
	succeeded := false
	for {
		var event struct {
			Status    string `json:"status"`
			Digest    string `json:"digest"`
			Total     int64  `json:"total"`
			Completed int64  `json:"completed"`
			Error     string `json:"error"`
		}
		if err := decoder.Decode(&event); err != nil {
			if err == io.EOF {
				if succeeded {
					return nil
				}
				return fmt.Errorf("Ollama ended the model pull before reporting success")
			}
			return fmt.Errorf("read Ollama pull progress: %w", err)
		}
		if event.Error != "" {
			return fmt.Errorf("Ollama pull failed: %s", event.Error)
		}
		if event.Status == "success" {
			succeeded = true
		}
		if out != nil && event.Status != "" {
			if event.Total > 0 {
				_, _ = fmt.Fprintf(out, "\r%s %3d%%", event.Status, event.Completed*100/event.Total)
			} else {
				_, _ = fmt.Fprintf(out, "\r%s", event.Status)
			}
		}
	}
}

func ChatModel(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimPrefix(name, "ollama_chat/")
	return "ollama_chat/" + name
}
