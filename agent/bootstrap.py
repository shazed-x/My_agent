"""Cross-platform first-run setup for the laptop agent."""
import os
from pathlib import Path
import shutil
import subprocess
import sys
import webbrowser

ALIASES = ("default", "coder", "reasoning")


def config_path() -> Path:
    if os.name == "nt":
        root = Path(os.environ.get("APPDATA", Path.home())) / "MyAgent"
    else:
        root = Path.home() / ".config" / "my-agent"
    return root / ".env"


def login_to_tailnet() -> None:
    binary = shutil.which("tailscale")
    if not binary:
        print("Install the Tailscale app first: https://tailscale.com/download")
        raise SystemExit("Then rerun this setup. The same tailnet account must be used on the GPU server and laptop.")
    result = subprocess.run([binary, "up"], text=True, capture_output=True, check=False)
    output = result.stdout + result.stderr
    login_url = next((word for word in output.split() if word.startswith("https://login.tailscale.com/")), None)
    if login_url:
        print(f"\nSign in to your tailnet here:\n{login_url}\n")
        webbrowser.open(login_url)
        input("After signing in and connecting this laptop, press Enter to continue: ")
    status = subprocess.run([binary, "status"], text=True, capture_output=True, check=False)
    if status.returncode:
        raise SystemExit(f"Tailscale is not connected. Start the Tailscale app and retry.\n{status.stderr.strip()}")
    print("Tailscale is connected.")


def main() -> None:
    print("My_agent laptop setup. Your code and tools stay on this computer; only model requests go to your GPU server.\n")
    login_to_tailnet()
    base_url = input("GPU server Tailscale URL (example https://gpu-llm-server.example.ts.net/v1): ").strip().rstrip("/")
    if not base_url:
        raise SystemExit("A GPU server URL is required.")
    if not base_url.endswith("/v1"):
        base_url += "/v1"
    api_key = input("GPU server API key: ").strip()
    if not api_key:
        raise SystemExit("An API key is required.")
    model = input("Default model alias [coder] (default/coder/reasoning): ").strip() or "coder"
    if model not in ALIASES:
        raise SystemExit("Choose default, coder, or reasoning.")
    workspace = input(f"Project folder the agent may edit [{Path.cwd()}]: ").strip() or str(Path.cwd())
    workspace = str(Path(workspace).expanduser().resolve())
    path = config_path()
    path.parent.mkdir(parents=True, exist_ok=True)
    values = {
        "GPU_AGENT_BASE_URL": base_url,
        "GPU_AGENT_API_KEY": api_key,
        "GPU_AGENT_MODEL": model,
        "GPU_AGENT_WORKSPACE": workspace,
        "GPU_AGENT_MAX_ITERATIONS": "16",
    }
    path.write_text("".join(f"{key}={value}\n" for key, value in values.items()), encoding="utf-8")
    if os.name != "nt":
        path.chmod(0o600)
    print(f"\nSaved private agent settings to {path}")
    print("Setup complete. Run: python -m agent.main \"Inspect this project and run its tests\"")


if __name__ == "__main__":
    main()
