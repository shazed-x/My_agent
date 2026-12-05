# GPU LLM Server and Laptop Coding Agent

Run model inference on an NVIDIA GPU server and use it from your laptop. The agent executes its file and development tools on the laptop workspace; only chat requests go to the GPU server through LiteLLM.

## Deploy on the GPU server

On Ubuntu 22.04 or 24.04 with an NVIDIA GPU, clone this repository and configure the backend:

```bash
git clone https://github.com/shazed-x/My_agent.git
cd My_agent
cp .env.example .env
# Edit .env: choose LLM_BACKEND and configure the model/API key.
./setup.sh
```

The gateway listens on port 4000. Keep it private. For a laptop connection, use an SSH tunnel:

```bash
ssh -N -L 4000:127.0.0.1:4000 USER@GPU_SERVER
```

Or connect through your private Tailscale network. Do not expose the gateway to the public internet without additional network controls.

## Install the coding agent on your laptop

Clone this repository on the laptop, then from the repository directory:

```bash
python3 -m venv .venv
. .venv/bin/activate
python -m pip install -r requirements.txt
export GPU_AGENT_BASE_URL=http://127.0.0.1:4000/v1
export GPU_AGENT_API_KEY='API_KEY from the GPU server .env'
export GPU_AGENT_MODEL=coder
export GPU_AGENT_WORKSPACE="$HOME/path/to/your/project"
```

Use `http://TAILSCALE_IP:4000/v1` for `GPU_AGENT_BASE_URL` when connecting directly over Tailscale. On Windows PowerShell, activate with `.venv\Scripts\Activate.ps1` and set environment variables with `$env:NAME = "value"`.

Run a task:

```bash
python -m agent.main "Inspect this project, run its tests, and fix failures"
```

Choose `default`, `coder`, or `reasoning` with `--model`; add `--stream` for streamed output. Run `python -m agent.main` without a task to be prompted interactively.

The laptop agent can search/read files, create/edit files within `GPU_AGENT_WORKSPACE`, and run allowlisted local development commands with a timeout. See [README_AGENT.md](README_AGENT.md) for details and the optional FastAPI endpoint. The local `.env.agent.example` documents agent settings; keep real credentials out of Git.

## Backend utilities

- `./scripts/healthcheck.sh` checks GPU visibility and makes an authenticated gateway model-list and chat request.
- `./scripts/pull_models.sh MODEL...` pulls one or more models in Ollama mode.
