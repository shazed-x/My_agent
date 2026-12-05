# GPU LLM Server — 1-Minute Setup

Clone-and-run deployment for a rented Ubuntu NVIDIA GPU server (RunPod, Vast.ai, Lambda, or bare-metal VPS). Starts either **vLLM** or **Ollama** behind a unified **LiteLLM** gateway exposing both OpenAI (`/v1/chat/completions`) and Anthropic (`/v1/messages`) endpoints.

## Quickstart (on your rented GPU server)

```bash
git clone https://github.com/<your-username>/gpu-llm-server.git
cd gpu-llm-server
cp .env.example .env
# Edit .env to choose LLM_BACKEND=vllm or ollama, model, and optional TAILSCALE_AUTHKEY
./setup.sh
```

## Connecting Your Custom Agent

Set the environment variables on your local machine (or wherever your agent runs) and run `agent_client.py`:

```bash
pip install openai
export GPU_AGENT_BASE_URL="http://127.0.0.1:4000/v1"   # or your Tailscale IP
export GPU_AGENT_API_KEY="<API_KEY from .env>"
python3 agent_client.py
```

If you are not using Tailscale, open an SSH tunnel from your local machine:

```bash
ssh -N -L 4000:127.0.0.1:4000 user@<gpu-server-ip>
```

## Connecting Claude Code, Codex, or OpenCode

- **Claude Code** (Anthropic-compatible `/v1/messages` via LiteLLM):
  ```bash
  export ANTHROPIC_BASE_URL="http://127.0.0.1:4000"
  export ANTHROPIC_API_KEY="<API_KEY from .env>"
  export ANTHROPIC_MODEL="coder"
  claude
  ```
- **OpenAI Codex / OpenCode** (OpenAI-compatible `/v1` endpoint):
  ```bash
  export OPENAI_BASE_URL="http://127.0.0.1:4000/v1"
  export OPENAI_API_KEY="<API_KEY from .env>"
  ```

## Switching or Pulling Multiple Models (Ollama mode)

Set `LLM_BACKEND=ollama` in `.env`, run `./setup.sh`, then pull additional models anytime:

```bash
./scripts/pull_models.sh qwen2.5-coder:32b deepseek-r1:14b
```
