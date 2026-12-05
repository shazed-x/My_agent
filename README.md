# My_agent: GPU Hosted Models, Laptop Coding Tools

Run open source model inference on an NVIDIA GPU server and use it from your laptop. **Inference runs on the server; the agent and project tools run locally on the laptop.** This lets the agent inspect and edit your laptop project and run its development commands without copying the project to the GPU machine.

The repository contains a native Linux deployment (`vLLM` or `Ollama` behind LiteLLM), a Python coding agent, shell scripts, and tests.

## Architecture

```text
Laptop project and tools  <---->  Python agent  <----private network---->  LiteLLM :4000  --->  vLLM or Ollama  --->  NVIDIA GPU
```

The Python agent uses the OpenAI SDK protocol. The gateway also exposes LiteLLM's OpenAI-compatible `/v1` API and Anthropic-compatible `/v1/messages` API. The laptop needs a route to the server and a valid gateway key.

## 1. Deploy the GPU server

### Requirements

- Ubuntu 22.04 or 24.04
- NVIDIA GPU with a working host NVIDIA driver
- Internet access for packages, container images, and model downloads
- Enough GPU memory and disk for the chosen model

### Install

```bash
git clone https://github.com/shazed-x/My_agent.git
cd My_agent
cp .env.example .env
nano .env
```

Run setup and answer the prompts for backend, model, GPU options, and Tailscale. Press Enter to keep a suggested/default value. The wizard saves settings to `.env` with owner-only permissions and generates an API key if needed. Keep public exposure disabled when using Tailscale. For unattended deployment, edit `.env` first and run `./setup.sh --non-interactive`.

Run setup:

```bash
chmod +x setup.sh
./setup.sh
```

The script installs common Ubuntu build/download tools, Python development and venv packages, `zstd`, the Hugging Face CLI, LiteLLM, and the selected native backend without Docker. The NVIDIA driver must already be installed and working; setup checks `nvidia-smi` but does not install or change GPU drivers. It configures systemd services and connects LiteLLM to the selected local model endpoint. Tailscale login is enabled by default: setup prints a browser login link, waits for you to approve the GPU server, then configures Tailscale Serve for the gateway. Ollama setup pulls `OLLAMA_DEFAULT_MODEL`.

### One-time Tailscale connection

1. On the GPU server, run `./setup.sh` and open the Tailscale login link it prints. Sign in and approve the GPU server. Setup then prints a private `https://...ts.net/v1` gateway URL.
2. Install Tailscale on your laptop and sign in with the same Tailscale account/tailnet.
3. Set `GPU_AGENT_BASE_URL` to the printed URL and `GPU_AGENT_API_KEY` to the server's key, then run the agent. No public gateway port or manual SSH tunnel is needed.

For automated deployments, set `TAILSCALE_AUTHKEY` in the server `.env` instead of using the interactive browser login. Set `TAILSCALE_ENABLE=false` to skip Tailscale entirely. Tailscale Serve makes this gateway available only inside the tailnet; the LiteLLM service remains bound to localhost on the server.

After deployment, the gateway is on port 4000. Run the health check on the server:

```bash
./scripts/healthcheck.sh
```

The check confirms host GPU visibility, authenticated `/v1/models`, and a chat completion round trip. It requires `curl` and a loaded model. The server setup and runtime do not use Docker; the `docker-compose.yml` is retained as an optional alternative. View service logs with `sudo journalctl -u gpu-llm-gateway -f` and, for vLLM, `sudo journalctl -u gpu-llm-backend -f`. Ollama logs are available with `sudo journalctl -u ollama -f`.

Only the selected backend profile is started by setup. To select another backend, change `LLM_BACKEND` in `.env` and rerun `./setup.sh`.

### Ollama model management

Pull additional models with:

```bash
./scripts/pull_models.sh qwen2.5-coder:32b llama3.1:8b
```

Set the Ollama model alias/target to a model that exists on the server. vLLM serves the configured `VLLM_MODEL`.

## 2. Connect the laptop privately

### SSH tunnel (recommended)

Run this on your laptop and leave the terminal open:

```bash
ssh -N -L 4000:127.0.0.1:4000 USER@GPU_SERVER
```

Replace `USER` and `GPU_SERVER` with your server SSH user and hostname/IP. This forwards the laptop's local port 4000 to the server gateway without opening it publicly.

### Tailscale

Join both devices to the same private tailnet. Use the server's Tailscale IPv4 address as the base URL, for example:

```text
http://100.x.y.z:4000/v1
```

Use `https` only if you have configured TLS in front of the gateway.

## 3. Install and configure the laptop agent

Clone the repository on the laptop, open a terminal in the clone, and install dependencies:

```bash
git clone https://github.com/shazed-x/My_agent.git
cd My_agent
python3 -m venv .venv
. .venv/bin/activate
python -m pip install -r requirements.txt
```

Set the gateway connection and the local project directory. The key is the server's `API_KEY` value in its `.env` file; do not commit or paste it into source files.

```bash
export GPU_AGENT_BASE_URL=http://127.0.0.1:4000/v1
export GPU_AGENT_API_KEY='SERVER_API_KEY'
export GPU_AGENT_MODEL=coder
export GPU_AGENT_WORKSPACE="$HOME/path/to/your/project"
export GPU_AGENT_MAX_ITERATIONS=16
```

For Tailscale, set the base URL to the `https://...ts.net/v1` URL printed by `setup.sh`. `GPU_AGENT_WORKSPACE` is the root directory the tools may access. Use a dedicated project directory to scope access. `.env.agent.example` lists these settings; the CLI reads environment variables directly, so export them in your shell or use a dotenv loader.

Windows PowerShell:

```powershell
py -m venv .venv
.venv\Scripts\Activate.ps1
python -m pip install -r requirements.txt
$env:GPU_AGENT_BASE_URL = "http://127.0.0.1:4000/v1"
$env:GPU_AGENT_API_KEY = "SERVER_API_KEY"
$env:GPU_AGENT_MODEL = "coder"
$env:GPU_AGENT_WORKSPACE = "$HOME\path\to\your\project"
```

## 4. Use the coding agent

One task:

```bash
python -m agent.main --model coder "Inspect this project, run its tests, and fix failures"
```

Interactive prompt:

```bash
python -m agent.main
```

Stream model text:

```bash
python -m agent.main --model reasoning --stream "Review the database migration and explain the risks"
```

Available model aliases are `default`, `coder`, and `reasoning`. `GPU_AGENT_MAX_ITERATIONS` limits the number of model/tool turns per task; raise it for longer work.

### Built-in tools

- `list_files`, `search_files`, and `read_file` for project discovery
- `write_file` and `edit_file` for local changes
- `run_shell` for allowlisted commands such as Python, pytest, Ruff, Git, npm, Node, Cargo, Go, and Make
- `http_fetch` for HTTP(S) pages

Commands run with `shell=False` from the configured workspace and have a timeout. The executable allowlist is in `agent/tools.py`; add commands there when your local workflow needs them. The agent can only use capabilities exposed by its tool registry.

## Optional laptop API

Run a local FastAPI service:

```bash
python -m agent.main --serve --host 127.0.0.1 --port 8080
```

Endpoints:

- `GET /health`
- `POST /chat` with JSON `{"prompt":"Run the project tests","model":"coder","stream":false}`

The API has no separate authentication layer. Keep it bound to localhost unless you add authentication and network controls before allowing remote access.

## Validation and troubleshooting

Run unit tests from the repository:

```bash
python -m pytest -q
python -m py_compile agent/*.py tests/test_agent.py
```

Common issues:

- **Connection refused:** keep the SSH tunnel running; check that LiteLLM is healthy and listening on server port 4000.
- **401/invalid key:** use the exact server `API_KEY`; restart the tunnel after network changes if needed.
- **Model unavailable:** check `LLM_BACKEND`, configured model names, Ollama pulls, and service logs.
- **Out of memory:** choose a smaller/quantized model or reduce context length, GPU memory utilization, or concurrency. vLLM installation requires a compatible NVIDIA driver and can download large Python packages.
- **Agent cannot see project files:** confirm `GPU_AGENT_WORKSPACE` points to the intended laptop project and that the laptop user can read/write it.
- **Command rejected:** add the executable name to the allowlist in `agent/tools.py`; commands are deliberately restricted to listed executables.

See [README_AGENT.md](README_AGENT.md) for the focused laptop runbook. Never commit `.env`, API keys, Tailscale auth keys, or other credentials.
