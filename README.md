# My_agent

A compiled Go coding agent for your laptop. It runs project tools locally and uses your GPU server only for model inference over Tailscale. It has no Python runtime or Python packages to install.

## One-time laptop setup

Install the Tailscale app and sign in to the same tailnet used by your GPU server. On Linux or macOS, run:

```bash
curl -fsSL https://raw.githubusercontent.com/shazed-x/My_agent/main/setup.sh | bash
```

The installer downloads the correct prebuilt binary for your OS/CPU, places it in `~/.local/bin`, and launches setup. Setup opens the Tailscale login URL when needed, discovers `gpu-llm-server` on your tailnet, checks the gateway, and saves its settings privately. No API key or environment file is needed. If the binary directory is not already in `PATH`, add the line setup prints and reopen your terminal.

Windows PowerShell (after installing Tailscale):

```powershell
$release = Invoke-RestMethod https://api.github.com/repos/shazed-x/My_agent/releases/latest
$asset = $release.assets | Where-Object { $_.name -eq 'my-agent-windows-amd64.exe' }
New-Item -ItemType Directory -Force "$HOME\\AppData\\Local\\MyAgent" | Out-Null
Invoke-WebRequest $asset.browser_download_url -OutFile "$HOME\\AppData\\Local\\MyAgent\\my-agent.exe"
& "$HOME\\AppData\\Local\\MyAgent\\my-agent.exe" setup
```

On first use of Tailscale Serve, Tailscale may ask the tailnet admin to approve Serve once. The GPU server wizard supplies that link. Both the server and laptop must be signed in to the same tailnet.

## Code

```bash
my-agent --workspace ~/projects/EXISTING_PROJECT "Inspect this project, run its tests, and fix failures"
my-agent --workspace ~/projects/EXISTING_PROJECT --model coder --stream "Improve error handling in the API client"
my-agent --workspace ~/projects/EXISTING_PROJECT --model reasoning "Review the architecture and explain tradeoffs"
```

Aliases are `default`, `coder`, and `reasoning`. Running `my-agent` without a task prompts for one. Use `--workspace` to choose which local project the agent can access. The configured path is used when `--workspace` is omitted.

The workspace path must already exist. You can `cd` into a project and run `my-agent "your task"`, or pass its real path with `--workspace`; do not copy `EXISTING_PROJECT` literally.

## Ollama models on the GPU server

When the GPU server was set up with the Ollama backend, model management works over the private Tailscale connection:

```bash
my-agent models
my-agent pull qwen2.5-coder:14b
my-agent use qwen2.5-coder:14b
my-agent --workspace ~/projects/my-app "inspect this project and run its tests"
```

`pull` asks for confirmation because the download can use substantial bandwidth and server disk. Add `--yes` to confirm from scripts. Ollama-supported Hugging Face GGUF repositories can be pulled with a tag such as `my-agent pull hf.co/OWNER/REPO:Q4_K_M`. Ollama cannot load every Hugging Face checkpoint format; this path is for models Ollama supports. Model selection persists in the agent's private config. Use `--model default`, `--model coder`, or `--model reasoning` to switch back to a configured alias.

## Tools

- Search, list, and read project files
- Create and edit files inside the selected workspace
- Run local development commands through direct process execution (no shell expansion) with an allowlist and timeout
- Fetch HTTP(S) pages
- Stream text responses and run multi-step tool calls with a turn limit
- Print tool names and shortened JSON arguments so you can see what the agent is doing
- Detect repeated identical tool calls, reuse the earlier result once, then stop a stuck model loop

File tools are confined to the selected workspace. Commands run directly (without shell parsing) from that directory, under your laptop user's account, and use an executable allowlist in `internal/tools/tools.go`; command arguments can still reach other local resources, so only run it on projects you trust. Review the allowlist before extending it.

The agent is an extensible local coding CLI inspired by Codex, Claude Code, and OpenCode workflows. It is not a hosted cloud workspace: model inference runs on your private GPU gateway, while files and development commands stay on your computer.

## Build from source

Install Go 1.22+:

```bash
go test ./...
go build -o my-agent ./cmd/my-agent
./my-agent setup
```

Releases include binaries for Linux amd64/arm64, macOS amd64/arm64, and Windows amd64. No Go compiler is needed when installing a release binary.

## Optional local API

Run `my-agent --serve --host 127.0.0.1 --port 8080` to expose `GET /health` and `POST /chat`. A request can include `prompt`, `model`, `workspace`, and `stream`. Keep the API bound to localhost unless you add authentication and network controls.

## Related repository

[My_LLM](https://github.com/shazed-x/My_LLM) runs Ollama or vLLM and LiteLLM natively on the GPU server. The gateway is bound locally on the server and exposed privately with Tailscale Serve. No public API port is required.
