# Laptop coding agent with remote GPU inference

The agent runs on your laptop, where it can work with your local project files and development tools. The GPU server runs the model behind LiteLLM and handles inference. This works from any supported laptop with Python 3.10+ and a network route to the gateway.

## 1. Connect the laptop to the GPU server

For a private SSH tunnel, keep this command running in a terminal on your laptop:

```sh
ssh -N -L 4000:127.0.0.1:4000 USER@GPU_SERVER
```

The gateway will then be available locally at `http://127.0.0.1:4000/v1`. If both devices are on your private Tailscale network, use `http://TAILSCALE_IP:4000/v1` instead. Keep the gateway private and use its API key; do not commit real keys to GitHub.

## 2. Install the agent on your laptop

Clone this repository or copy it to the laptop, then run these commands from its folder:

```sh
python3 -m venv .venv
. .venv/bin/activate
python -m pip install -r requirements.txt
```

On Windows PowerShell, activate with:

```powershell
.venv\Scripts\Activate.ps1
```

Set the connection and workspace settings in the terminal. `GPU_AGENT_WORKSPACE` must point at the project the agent should work in:

```sh
export GPU_AGENT_BASE_URL=http://127.0.0.1:4000/v1
export GPU_AGENT_API_KEY='the API_KEY from the GPU server .env'
export GPU_AGENT_MODEL=coder
export GPU_AGENT_WORKSPACE="$HOME/path/to/your/project"
```

PowerShell equivalents:

```powershell
$env:GPU_AGENT_BASE_URL = "http://127.0.0.1:4000/v1"
$env:GPU_AGENT_API_KEY = "the API_KEY from the GPU server .env"
$env:GPU_AGENT_MODEL = "coder"
$env:GPU_AGENT_WORKSPACE = "$HOME\path\to\your\project"
```

`.env.agent.example` lists the supported settings. Copy it to `.env.agent` if you use a dotenv loader; `.env.agent` is git-ignored. The current CLI reads environment variables directly, so export them in your shell as shown above.

## 3. Give it a coding task

Run a one-shot task:

```sh
python -m agent.main "Inspect this project, run its tests, and fix any failures"
```

Choose `default`, `coder`, or `reasoning` per task:

```sh
python -m agent.main --model coder "Find the bug in the login flow and add a regression test"
python -m agent.main --model reasoning "Review the architecture and explain the tradeoffs"
```

Run with streamed output:

```sh
python -m agent.main --model coder --stream "Explain the failing tests"
```

Start interactively by running `python -m agent.main`; it prompts for a task. Increase `GPU_AGENT_MAX_ITERATIONS` for longer tasks.

## What it can do

The agent can search and read workspace files, create or edit files, list directories, run allowlisted development commands, and fetch HTTP(S) pages. It uses tool calls in a multi-step loop, so it can inspect code, change it, run checks, and respond with the results. Shell commands run without a shell interpreter, have a timeout, and execute from the workspace. To enable more laptop commands, edit the allowlist in `agent/tools.py`.

## Optional local API

Run the FastAPI entrypoint on the laptop:

```sh
python -m agent.main --serve --host 127.0.0.1 --port 8080
```

It provides `GET /health` and `POST /chat`. Example request:

```json
{"prompt":"Run the project tests and fix failures","model":"coder","stream":false}
```

Keep this API bound to localhost unless you add authentication and network access controls. The laptop runs project tools; the GPU server receives prompts and returns model responses.
