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
	"github.com/shazed-x/My_agent/internal/tools"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "setup" {
		if err := setup(); err != nil {
			fatal(err)
		}
		return
	}
	cfg := config.Load()
	fs := flag.NewFlagSet("my-agent", flag.ExitOnError)
	model := fs.String("model", cfg.Model, "Model alias: default, coder, reasoning")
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
	if !agent.Aliases[*model] {
		fatal(fmt.Errorf("model alias must be default, coder, or reasoning"))
	}
	if *workspace == "" {
		*workspace, _ = os.Getwd()
	}
	root, err := filepath.Abs(*workspace)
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
		if !agent.Aliases[input.Model] {
			http.Error(w, "invalid model alias", http.StatusBadRequest)
			return
		}
		root := input.Workspace
		if root == "" {
			root = cfg.Workspace
		}
		if root == "" {
			root, _ = os.Getwd()
		}
		root, _ = filepath.Abs(root)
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
	cfg = config.Config{BaseURL: base, Model: model, Workspace: workspace, MaxIterations: 32}
	if err := config.Save(cfg); err != nil {
		return err
	}
	fmt.Printf("Saved setup privately. You can now run:\n  my-agent --workspace %q \"inspect this project and run its tests\"\n", workspace)
	return nil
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
