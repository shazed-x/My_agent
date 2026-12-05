# Laptop coding agent with remote GPU inference

The model runs on your GPU server. The agent process and project tools run on your laptop, so files, git, tests, and development commands operate on the laptop workspace. Any laptop with Python 3.10+ can run it.

## Connect privately

Recommended: keep LiteLLM bound to localhost on the server and create an SSH port forward from your laptop:

```sh
ssh -N -L 4000:127.0.0.1:4000 USER@GPU_SERVER
```

Alternatively, connect over a private Tailscale network and use `http://TAILSCALE_IP:4000/v1` as the base URL. Avoid exposing the gateway publicly without additional network controls.

## Install on the laptop

```sh
python3 -m venv .venv
. .venv/bin/activate  # Windows PowerShell: .venv\\Scripts\\Activate.ps1
python -m pip install -r requirements.txt
export GPU_AGENT_BASE_URL=http://127.0.0.1:4000/v1
export GPU_AGENT_API_KEY='the API_KEY from the GPU server .env'
export GPU_AGENT_WORKSPACE="$PWD"
python -m agent.main --model coder
```

Set `GPU_AGENT_BASE_URL` and `GPU_AGENT_API_KEY` in the laptop's shell environment (or a local ignored `.env` loader of your choice). Model aliases are `default`, `coder`, and `reasoning`. Interactive mode prompts for tasks; `python -m agent.main "Inspect this repo, run its tests, and fix the failing test"` runs a single task. Stream tokens with `--stream`.

Start the optional API with `python -m agent.main --serve --host 127.0.0.1 --port 8080`; it exposes `POST /chat` with `{ "prompt": "...", "model": "coder", "stream": false }`.

The agent reads, creates, and edits files only under `GPU_AGENT_WORKSPACE`. Shell tools run without a shell interpreter, have a timeout, and require an allowlisted executable. Extend `ToolRegistry`'s allowlist to enable additional development commands on the laptop.
