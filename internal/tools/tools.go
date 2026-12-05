package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Tool struct {
	Type     string   `json:"type"`
	Function Function `json:"function"`
}
type Function struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}
type Registry struct {
	Root    string
	Timeout time.Duration
}

var allowed = map[string]bool{"pwd": true, "ls": true, "cat": true, "git": true, "go": true, "python": true, "python3": true, "pytest": true, "ruff": true, "npm": true, "node": true, "cargo": true, "rustc": true, "make": true, "cmake": true, "gcc": true, "g++": true, "java": true, "mvn": true, "gradle": true, "dotnet": true, "php": true, "ruby": true, "bundle": true, "swift": true, "xcodebuild": true, "flutter": true, "dart": true}

func Schemas() []Tool {
	str := func() map[string]any { return map[string]any{"type": "string"} }
	obj := func(props map[string]any, required ...string) map[string]any {
		return map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
	}
	return []Tool{
		{Type: "function", Function: Function{Name: "list_files", Description: "List files and directories inside the workspace directory.", Parameters: obj(map[string]any{"path": str()})}},
		{Type: "function", Function: Function{Name: "read_file", Description: "Read UTF-8 text from a file inside the workspace.", Parameters: obj(map[string]any{"path": str()}, "path")}},
		{Type: "function", Function: Function{Name: "write_file", Description: "Create or replace a workspace file; parent directories are created.", Parameters: obj(map[string]any{"path": str(), "content": str()}, "path", "content")}},
		{Type: "function", Function: Function{Name: "edit_file", Description: "Replace exact text in a workspace file.", Parameters: obj(map[string]any{"path": str(), "old_text": str(), "new_text": str()}, "path", "old_text", "new_text")}},
		{Type: "function", Function: Function{Name: "search_files", Description: "Search workspace text files for a literal query.", Parameters: obj(map[string]any{"query": str(), "path": str()}, "query")}},
		{Type: "function", Function: Function{Name: "run_command", Description: "Run an allowlisted executable from the workspace with an argument array. No shell is used.", Parameters: obj(map[string]any{"argv": map[string]any{"type": "array", "items": str()}}, "argv")}},
		{Type: "function", Function: Function{Name: "http_fetch", Description: "Fetch an HTTP or HTTPS page and return up to 20 KB.", Parameters: obj(map[string]any{"url": str()}, "url")}},
	}
}

func (r Registry) path(value string) (string, error) {
	root, err := filepath.Abs(r.Root)
	if err != nil {
		return "", err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	p, err := filepath.Abs(filepath.Join(root, value))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path outside workspace")
	}
	// Resolve the closest existing ancestor to block symlink traversal, including
	// writes into not-yet-created directories.
	ancestor := p
	for {
		if _, e := os.Lstat(ancestor); e == nil {
			resolved, e := filepath.EvalSymlinks(ancestor)
			if e != nil {
				return "", e
			}
			r, e := filepath.Rel(root, resolved)
			if e != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
				return "", fmt.Errorf("path outside workspace")
			}
			break
		}
		next := filepath.Dir(ancestor)
		if next == ancestor {
			return "", fmt.Errorf("invalid path")
		}
		ancestor = next
	}
	return p, nil
}

func (r Registry) Call(name string, raw json.RawMessage) string {
	var a map[string]json.RawMessage
	if err := json.Unmarshal(raw, &a); err != nil {
		return `{"error":"invalid tool arguments"}`
	}
	get := func(key string) string { var v string; _ = json.Unmarshal(a[key], &v); return v }
	result, err := r.call(name, a, get)
	if err != nil {
		b, _ := json.Marshal(map[string]string{"error": err.Error()})
		return string(b)
	}
	return result
}

func (r Registry) call(name string, a map[string]json.RawMessage, get func(string) string) (string, error) {
	switch name {
	case "list_files":
		p, e := r.path(get("path"))
		if e != nil {
			return "", e
		}
		entries, e := os.ReadDir(p)
		if e != nil {
			return "", e
		}
		names := make([]string, 0, len(entries))
		for _, v := range entries {
			names = append(names, v.Name())
		}
		b, _ := json.Marshal(names)
		return string(b), nil
	case "read_file":
		p, e := r.path(get("path"))
		if e != nil {
			return "", e
		}
		b, e := os.ReadFile(p)
		if e != nil {
			return "", e
		}
		if len(b) > 20000 {
			b = b[:20000]
		}
		return string(b), nil
	case "write_file":
		p, e := r.path(get("path"))
		if e != nil {
			return "", e
		}
		var content string
		_ = json.Unmarshal(a["content"], &content)
		if e = os.MkdirAll(filepath.Dir(p), 0755); e != nil {
			return "", e
		}
		if e = os.WriteFile(p, []byte(content), 0644); e != nil {
			return "", e
		}
		return fmt.Sprintf("wrote %s", filepath.Base(p)), nil
	case "edit_file":
		p, e := r.path(get("path"))
		if e != nil {
			return "", e
		}
		old, newText := get("old_text"), get("new_text")
		if old == "" {
			return "", fmt.Errorf("old_text cannot be empty")
		}
		b, e := os.ReadFile(p)
		if e != nil {
			return "", e
		}
		content := string(b)
		if !strings.Contains(content, old) {
			return "", fmt.Errorf("old_text not found")
		}
		if e = os.WriteFile(p, []byte(strings.Replace(content, old, newText, 1)), 0644); e != nil {
			return "", e
		}
		return "edited " + filepath.Base(p), nil
	case "search_files":
		p, e := r.path(get("path"))
		if e != nil {
			return "", e
		}
		query := get("query")
		if query == "" {
			return "", fmt.Errorf("query cannot be empty")
		}
		matches := []string{}
		ignored := map[string]bool{".git": true, ".venv": true, "node_modules": true, "vendor": true, "dist": true, "build": true, "target": true}
		_ = filepath.WalkDir(p, func(file string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if d.IsDir() && file != p && (strings.HasPrefix(d.Name(), ".") || ignored[d.Name()]) {
				return filepath.SkipDir
			}
			if d.IsDir() {
				return nil
			}
			b, e := os.ReadFile(file)
			if e != nil || len(b) > 2_000_000 {
				return nil
			}
			for i, line := range strings.Split(string(b), "\n") {
				if strings.Contains(line, query) {
					rel, _ := filepath.Rel(r.Root, file)
					matches = append(matches, fmt.Sprintf("%s:%d:%s", rel, i+1, line))
					if len(matches) >= 100 {
						return io.EOF
					}
				}
			}
			return nil
		})
		return strings.Join(matches, "\n"), nil
	case "run_command":
		var argv []string
		if e := json.Unmarshal(a["argv"], &argv); e != nil || len(argv) == 0 {
			return "", fmt.Errorf("argv must be a non-empty string array")
		}
		exe := filepath.Base(argv[0])
		if !allowed[exe] {
			return "", fmt.Errorf("command %q is not allowlisted", exe)
		}
		ctx := r.Timeout
		if ctx == 0 {
			ctx = 120 * time.Second
		}
		c, cancel := context.WithTimeout(context.Background(), ctx)
		defer cancel()
		p, e := r.path(".")
		if e != nil {
			return "", e
		}
		cmd := exec.CommandContext(c, argv[0], argv[1:]...)
		cmd.Dir = p
		out, e := cmd.CombinedOutput()
		if c.Err() == context.DeadlineExceeded {
			return string(out) + "\n[command timed out]", nil
		}
		return string(out) + fmt.Sprintf("\n[exit: %v]", e), nil
	case "http_fetch":
		u, e := url.Parse(get("url"))
		if e != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return "", fmt.Errorf("only HTTP(S) URLs are allowed")
		}
		client := http.Client{Timeout: 15 * time.Second}
		res, e := client.Get(u.String())
		if e != nil {
			return "", e
		}
		defer res.Body.Close()
		b, e := io.ReadAll(io.LimitReader(res.Body, 20000))
		return string(b), e
	default:
		return "", fmt.Errorf("unknown tool %s", name)
	}
}
