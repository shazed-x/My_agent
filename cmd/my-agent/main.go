package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/shazed-x/My_agent/internal/agent"
	"github.com/shazed-x/My_agent/internal/config"
	"github.com/shazed-x/My_agent/internal/ollama"
	"github.com/shazed-x/My_agent/internal/tools"
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "models" || os.Args[1] == "pull" || os.Args[1] == "use") {
		if err := modelCommand(os.Args[1:], config.Load()); err != nil {
			fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "setup" {
		if err := setup(); err != nil {
			fatal(err)
		}
		return
	}
	cfg := config.Load()
	fs := flag.NewFlagSet("my-agent", flag.ExitOnError)
	model := fs.String("model", cfg.Model, "Model alias or installed Ollama tag (for example qwen2.5-coder:14b)")
	workspace := fs.String("workspace", cfg.Workspace, "Project directory this task may access")
	stream := fs.Bool("stream", false, "Stream response text")
	serve := fs.Bool("serve", false, "Run the optional local HTTP API")
	host := fs.String("host", "127.0.0.1", "HTTP API bind address")
	port := fs.Int("port", 8080, "HTTP API port")
	_ = fs.Parse(os.Args[1:])
	if *serve {
		if err := serveAPI(cfg, *host, *port); err != nil {
			fatal(err)
		}
		return
	}
	*model = normalizeModel(*model)
	if *workspace == "" {
		*workspace, _ = os.Getwd()
	}
	root, err := workspaceRoot(*workspace)
	if err != nil {
		fatal(err)
	}
	prompt := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if prompt == "" {
		fmt.Print("Task: ")
		scan := bufio.NewScanner(os.Stdin)
		if scan.Scan() {
			prompt = scan.Text()
		}
	}
	if strings.TrimSpace(prompt) == "" {
		fatal(fmt.Errorf("task prompt is empty"))
	}
	a := agent.Agent{BaseURL: cfg.BaseURL, Model: *model, MaxIterations: cfg.MaxIterations, Tools: tools.Registry{Root: root, Timeout: 120 * time.Second}, OnTool: func(n, args string) { fmt.Fprintf(os.Stderr, "\n[tool: %s %s]\n", n, args) }}
	ctx := context.Background()
	if *stream {
		if err := a.Stream(ctx, prompt, os.Stdout); err != nil {
			fatal(err)
		}
		fmt.Println()
		return
	}
	result, err := a.Run(ctx, prompt)
	if err != nil {
		fatal(err)
	}
	fmt.Println(result)
}

func serveAPI(cfg config.Config, host string, port int) error {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("POST /chat", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Prompt    string `json:"prompt"`
			Model     string `json:"model"`
			Workspace string `json:"workspace"`
			Stream    bool   `json:"stream"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil || strings.TrimSpace(input.Prompt) == "" {
			http.Error(w, "valid prompt is required", http.StatusBadRequest)
			return
		}
		if input.Model == "" {
			input.Model = cfg.Model
		}
		input.Model = normalizeModel(input.Model)
		root := input.Workspace
		if root == "" {
			root = cfg.Workspace
		}
		if root == "" {
			root, _ = os.Getwd()
		}
		var err error
		root, err = workspaceRoot(root)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		a := agent.Agent{BaseURL: cfg.BaseURL, Model: input.Model, MaxIterations: cfg.MaxIterations, Tools: tools.Registry{Root: root, Timeout: 120 * time.Second}}
		if input.Stream {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			if err := a.Stream(r.Context(), input.Prompt, w); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
			}
			return
		}
		result, err := a.Run(r.Context(), input.Prompt)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"model": input.Model, "response": result})
	})
	address := host + ":" + strconv.Itoa(port)
	fmt.Printf("Local agent API listening at http://%s\n", address)
	return http.ListenAndServe(address, mux)
}

func setup() error {
	fmt.Println("My_agent setup: Tailscale protects the private GPU gateway; no API key or environment file is needed.")
	if err := tailscaleLogin(); err != nil {
		return err
	}
	cfg := config.Load()
	if cfg.BaseURL != "" {
		fmt.Printf("Saved gateway: %s\nReuse these saved settings? [Y/n]: ", cfg.BaseURL)
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if strings.TrimSpace(strings.ToLower(line)) == "" || strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "y") {
			if err := probe(cfg.BaseURL); err != nil {
				return fmt.Errorf("saved gateway is unreachable: %w", err)
			}
			if cfg.OllamaURL == "" {
				cfg.OllamaURL = ollamaURL(cfg.BaseURL)
				_ = config.Save(cfg)
			}
			fmt.Println("Ready. Run my-agent --workspace /path/to/project \"your coding task\"")
			return nil
		}
	}
	base := discoverGateway("gpu-llm-server")
	if base == "" {
		fmt.Println("Could not discover gpu-llm-server on this tailnet. Confirm server is online and Tailscale Serve is enabled.")
		fmt.Print("GPU gateway URL (https://server-name.tailnet.ts.net/v1): ")
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		base = strings.TrimRight(strings.TrimSpace(line), "/")
	}
	if !strings.HasSuffix(base, "/v1") {
		base += "/v1"
	}
	if err := probe(base); err != nil {
		return fmt.Errorf("GPU gateway is not reachable (%s): %w", base, err)
	}
	fmt.Printf("Connected to %s\nDefault model alias [coder]: ", base)
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	model := strings.TrimSpace(line)
	if model == "" {
		model = "coder"
	}
	if !agent.Aliases[model] {
		return fmt.Errorf("model must be default, coder, or reasoning")
	}
	wd, _ := os.Getwd()
	fmt.Printf("Default project directory [%s]: ", wd)
	line, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	workspace := strings.TrimSpace(line)
	if workspace == "" {
		workspace = wd
	}
	cfg = config.Config{BaseURL: base, OllamaURL: ollamaURL(base), Model: model, Workspace: workspace, MaxIterations: 32}
	if err := config.Save(cfg); err != nil {
		return err
	}
	fmt.Printf("Saved setup privately. You can now run:\n  my-agent --workspace %q \"inspect this project and run its tests\"\n", workspace)
	return nil
}

func normalizeModel(model string) string {
	model = strings.TrimSpace(model)
	if agent.Aliases[model] || strings.HasPrefix(model, "ollama_chat/") || model == "" {
		return model
	}
	return ollama.ChatModel(model)
}

func ollamaURL(base string) string {
	return strings.TrimSuffix(strings.TrimRight(base, "/"), "/v1") + "/ollama"
}

func modelCommand(args []string, cfg config.Config) error {
	client := ollama.Client{BaseURL: cfg.OllamaURL}
	if args[0] == "models" && (len(args) == 1 || (len(args) == 2 && (args[1] == "list" || args[1] == "ls"))) {
		models, err := client.List(context.Background())
		if err != nil {
			return err
		}
		if len(models) == 0 {
			fmt.Println("No Ollama models are installed on the GPU server.")
			return nil
		}
		fmt.Printf("%-48s %10s  %s\n", "MODEL", "SIZE", "MODIFIED")
		for _, model := range models {
			fmt.Printf("%-48s %10s  %s\n", model.Name, humanSize(model.Size), model.ModifiedAt.Local().Format("2006-01-02 15:04"))
		}
		return nil
	}
	if args[0] == "pull" || (args[0] == "models" && len(args) > 1 && args[1] == "pull") {
		index := 1
		if args[0] == "models" {
			index = 2
		}
		yes := false
		name := ""
		for _, arg := range args[index:] {
			if arg == "--yes" || arg == "-y" {
				yes = true
			} else if name == "" {
				name = arg
			} else {
				return fmt.Errorf("usage: my-agent pull [--yes] MODEL")
			}
		}
		if name == "" {
			return fmt.Errorf("usage: my-agent pull [--yes] MODEL (example: qwen2.5-coder:14b or hf.co/owner/repo:Q4_K_M)")
		}
		if !yes {
			fmt.Printf("This downloads %s to the GPU server and may use substantial disk and bandwidth. Continue? [y/N]: ", name)
			line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
			if !strings.EqualFold(strings.TrimSpace(line), "y") && !strings.EqualFold(strings.TrimSpace(line), "yes") {
				return fmt.Errorf("download cancelled")
			}
		}
		if err := client.Pull(context.Background(), name, os.Stderr); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "\nDownload complete. Run `my-agent use", name, "` to select it.")
		return nil
	}
	if args[0] == "use" || (args[0] == "models" && len(args) > 1 && args[1] == "use") {
		index := 1
		if args[0] == "models" {
			index = 2
		}
		if len(args) != index+1 {
			return fmt.Errorf("usage: my-agent use MODEL")
		}
		name := strings.TrimPrefix(args[index], "ollama_chat/")
		models, err := client.List(context.Background())
		if err != nil {
			return err
		}
		found := false
		for _, model := range models {
			if model.Name == name {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("model %q is not installed; run `my-agent pull %s` first", name, name)
		}
		cfg.Model = ollama.ChatModel(name)
		if err := config.Save(cfg); err != nil {
			return err
		}
		fmt.Printf("Selected %s for future agent tasks. Use --model default, --model coder, or --model reasoning to switch back to an alias.\n", name)
		return nil
	}
	return fmt.Errorf("usage: my-agent models | my-agent pull MODEL | my-agent use MODEL")
}

func humanSize(size int64) string {
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	value := float64(size)
	units := []string{"KB", "MB", "GB", "TB"}
	index := -1
	for value >= unit && index < len(units)-1 {
		value /= unit
		index++
	}
	return fmt.Sprintf("%.1f %s", value, units[index])
}

func workspaceRoot(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		value, _ = os.Getwd()
	}
	root, err := filepath.Abs(value)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", fmt.Errorf("workspace %q does not exist; pass the path to an existing project directory", root)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("workspace %q is not a directory; pass the path to an existing project directory", root)
	}
	return root, nil
}

func tailscaleLogin() error {
	bin, err := exec.LookPath("tailscale")
	if err != nil {
		openBrowser("https://tailscale.com/download")
		return fmt.Errorf("install the Tailscale app first (opened download page), sign in, then rerun `my-agent setup`")
	}
	out, runErr := tailscaleCommand(bin, "up")
	text := string(out)
	if strings.TrimSpace(text) != "" {
		fmt.Print(text)
	}
	for _, field := range strings.Fields(text) {
		if strings.HasPrefix(field, "https://login.tailscale.com/") {
			openBrowser(field)
			fmt.Printf("\nOpen this Tailscale login link and sign in:\n%s\nAfter connecting, press Enter here. ", field)
			_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
			break
		}
	}
	if b, e := tailscaleCommand(bin, "status"); e != nil {
		return fmt.Errorf("Tailscale is not connected: %v: %s (initial up result: %v)", e, strings.TrimSpace(string(b)), runErr)
	}
	fmt.Println("Tailscale connected.")
	return nil
}

func discoverGateway(host string) string {
	bin, err := exec.LookPath("tailscale")
	if err != nil {
		return ""
	}
	b, err := tailscaleCommand(bin, "status", "--json")
	if err != nil {
		return ""
	}
	var status struct {
		Peer map[string]struct {
			HostName string `json:"HostName"`
			DNSName  string `json:"DNSName"`
		} `json:"Peer"`
	}
	if json.Unmarshal(b, &status) != nil {
		return ""
	}
	for _, peer := range status.Peer {
		if strings.EqualFold(peer.HostName, host) && peer.DNSName != "" {
			return "https://" + strings.TrimSuffix(peer.DNSName, ".") + "/v1"
		}
	}
	return ""
}

func tailscaleCommand(bin string, args ...string) ([]byte, error) {
	out, err := exec.Command(bin, args...).CombinedOutput()
	current, _ := user.Current()
	if err == nil || runtime.GOOS != "linux" || current == nil || current.Uid == "0" {
		return out, err
	}
	sudo, sudoErr := exec.LookPath("sudo")
	if sudoErr != nil {
		return out, err
	}
	return exec.Command(sudo, append([]string{"tailscale"}, args...)...).CombinedOutput()
}

func probe(base string) error {
	u, err := url.Parse(strings.TrimRight(base, "/") + "/models")
	if err != nil {
		return err
	}
	client := http.Client{Timeout: 8 * time.Second}
	res, err := client.Get(u.String())
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("HTTP %s", res.Status)
	}
	return nil
}
func openBrowser(u string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	case "darwin":
		cmd = exec.Command("open", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	_ = cmd.Start()
}
func fatal(err error) { fmt.Fprintln(os.Stderr, "Error:", err); os.Exit(1) }
