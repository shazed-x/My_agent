"""Portable runtime configuration for the remote GPU agent."""
from dataclasses import dataclass
import os
from pathlib import Path
from dotenv import load_dotenv

if os.name == "nt":
    _config_file = Path(os.environ.get("APPDATA", Path.home())) / "MyAgent" / ".env"
else:
    _config_file = Path.home() / ".config" / "my-agent" / ".env"
load_dotenv(_config_file)


@dataclass(frozen=True)
class Settings:
    base_url: str = os.getenv("GPU_AGENT_BASE_URL", "http://127.0.0.1:4000/v1")
    # LiteLLM auth is off when the gateway is reachable only through Tailscale Serve.
    api_key: str = os.getenv("GPU_AGENT_API_KEY", "tailscale-private")
    model: str = os.getenv("GPU_AGENT_MODEL", "default")
    max_iterations: int = int(os.getenv("GPU_AGENT_MAX_ITERATIONS", "16"))
    workspace: str = os.getenv("GPU_AGENT_WORKSPACE", os.getcwd())

    def validate(self) -> None:
        if not self.api_key:
            raise ValueError("GPU_AGENT_API_KEY is required")
        if self.model not in {"default", "coder", "reasoning"}:
            raise ValueError("model must be default, coder, or reasoning")
        if self.max_iterations < 1:
            raise ValueError("GPU_AGENT_MAX_ITERATIONS must be positive")
