# My_agent

A portable coding agent for your laptop. It uses your laptop's CPU, filesystem, shell, Git, and project tools while sending model inference requests to your GPU server over your private Tailscale network.

## First-time setup

Install Python 3.10+ and the Tailscale app on your laptop. Sign in to the **same Tailscale account** you used on the GPU server. Then:

```bash
git clone https://github.com/shazed-x/My_agent.git
cd My_agent
./setup.sh
```

The setup creates an isolated Python environment and installs the agent packages. It then checks Tailscale; if login is needed, it prints and opens a Tailscale login URL. Sign in, return to the terminal, and provide:

1. The private gateway URL printed by `My_LLM` setup, for example `https://gpu-llm-server.your-tailnet.ts.net/v1`.
2. The API key shown/stored on the GPU server.
3. The model alias (`default`, `coder`, or `reasoning`).
4. The local project directory the agent can access.

The GPU server is discovered automatically from Tailscale by its default name, `gpu-llm-server`; if it cannot be found, setup asks for its URL. My_LLM setup prints the API key at the end; copy it into the laptop wizard once (input is hidden). You never need to open or edit an environment file. The wizard saves everything privately and reuses it on later runs. The settings are saved privately by the setup program under your user configuration directory. The API key is not added to the repository.

## Run coding tasks

Activate the environment if needed, then run:

```bash
source .venv/bin/activate
my-agent --workspace /path/to/project "Inspect this project, run its tests, and fix failures"
my-agent --workspace /path/to/project --model coder --stream "Review this code and improve error handling"
my-agent --workspace /path/to/project  # interactive task prompt
```

On Windows PowerShell, install Tailscale and Python 3.10+, then run:

```powershell
py -m venv .venv
.venv\Scripts\Activate.ps1
python -m pip install -r requirements.txt
python -m pip install -e .
python -m agent.bootstrap
```

On macOS, install Tailscale and Python 3.10+, then run `./setup.sh` from Terminal.

The agent can search/read files, create/edit files within the configured workspace, run allowlisted development commands with a timeout, and fetch HTTP(S) pages. The model runs on the GPU server; project tools execute on your laptop. Increase `GPU_AGENT_MAX_ITERATIONS` for longer tasks.

## Optional local API

```bash
my-agent --serve --host 127.0.0.1 --port 8080
```

This exposes `GET /health` and `POST /chat` locally. It has no separate authentication, so keep it bound to localhost unless you add access controls.

## Tests

```bash
python -m pytest -q
python -m py_compile agent/*.py tests/test_agent.py
```

The server repository is [My_LLM](https://github.com/shazed-x/My_LLM). Install Tailscale on the laptop and GPU server, sign both into the same tailnet, and approve Tailscale Serve for the server when prompted. The agent connects to the server's private HTTPS URL; no public gateway port is required.
