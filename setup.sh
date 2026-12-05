#!/usr/bin/env bash
set -Eeuo pipefail
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
cd "$SCRIPT_DIR"
SUDO=()
if (( EUID != 0 )); then SUDO=(sudo); fi
log(){ printf '[%s] %s\n' "$(date -Is)" "$*"; }
[[ -f /etc/os-release ]] || { echo 'Ubuntu 22.04/24.04 required' >&2; exit 1; }
. /etc/os-release
[[ "$ID" == ubuntu && ( "$VERSION_ID" == 22.04 || "$VERSION_ID" == 24.04 ) ]] || { echo 'Ubuntu 22.04/24.04 required' >&2; exit 1; }
if ! command -v nvidia-smi >/dev/null || ! nvidia-smi >/dev/null 2>&1; then
  echo 'NVIDIA driver unavailable. Install a supported driver using ubuntu-drivers, reboot, then rerun.' >&2; exit 1
fi
if [[ ! -f .env ]]; then install -m 600 .env.example .env; fi
chmod 600 .env
if grep -q '^API_KEY=changeme$' .env; then sed -i "s|^API_KEY=changeme$|API_KEY=sk-gpu-$(openssl rand -hex 32)|" .env; fi
set -a; . ./.env; set +a
: "${API_KEY:?API_KEY is required}"
[[ "$LLM_BACKEND" == vllm || "$LLM_BACKEND" == ollama ]] || { echo 'LLM_BACKEND must be vllm or ollama' >&2; exit 1; }
if ! command -v docker >/dev/null || ! docker compose version >/dev/null 2>&1; then
  log 'Installing Docker Engine and Compose v2'
  curl -fsSL https://get.docker.com | "${SUDO[@]}" sh
fi
"${SUDO[@]}" systemctl enable --now docker
if ! dpkg-query -W -f='${Status}' nvidia-container-toolkit 2>/dev/null | grep -q 'install ok installed'; then
  log 'Installing NVIDIA Container Toolkit'
  curl -fsSL https://nvidia.github.io/libnvidia-container/gpgkey | "${SUDO[@]}" gpg --dearmor --yes -o /usr/share/keyrings/nvidia-container-toolkit-keyring.gpg
  curl -fsSL https://nvidia.github.io/libnvidia-container/stable/deb/nvidia-container-toolkit.list | sed 's#deb https://#deb [signed-by=/usr/share/keyrings/nvidia-container-toolkit-keyring.gpg] https://#' | "${SUDO[@]}" tee /etc/apt/sources.list.d/nvidia-container-toolkit.list >/dev/null
  "${SUDO[@]}" apt-get update -qq && "${SUDO[@]}" apt-get install -y nvidia-container-toolkit
fi
"${SUDO[@]}" nvidia-ctk runtime configure --runtime=docker
"${SUDO[@]}" systemctl restart docker
TAILSCALE_ENABLED=false
if [[ "${TAILSCALE_ENABLE:-true}" == true ]]; then
  command -v tailscale >/dev/null || curl -fsSL https://tailscale.com/install.sh | "${SUDO[@]}" sh
  if [[ -n "${TAILSCALE_AUTHKEY:-}" ]]; then
    "${SUDO[@]}" tailscale up --authkey="$TAILSCALE_AUTHKEY" --hostname="${TAILSCALE_HOSTNAME:-gpu-llm-server}" --accept-routes
  else
    TS_STATE=$("${SUDO[@]}" tailscale status --json 2>/dev/null | python3 -c 'import json,sys; print(json.load(sys.stdin).get("BackendState", "Stopped"))' 2>/dev/null || true)
    if [[ "$TS_STATE" != Running ]]; then
      log 'Starting browser-based Tailscale login. Open the login URL printed below.'
      "${SUDO[@]}" tailscale up --hostname="${TAILSCALE_HOSTNAME:-gpu-llm-server}" --accept-routes || true
      read -r -p 'After approving this GPU server in your browser, press Enter to continue: ' </dev/tty
      "${SUDO[@]}" tailscale up --hostname="${TAILSCALE_HOSTNAME:-gpu-llm-server}" --accept-routes
    fi
  fi
  TAILSCALE_ENABLED=true
fi
if command -v ufw >/dev/null && "${SUDO[@]}" ufw status | grep -q 'Status: active'; then
  if [[ "${EXPOSE_PUBLIC_PORT:-false}" == true ]]; then "${SUDO[@]}" ufw allow "${GATEWAY_PORT:-4000}/tcp"; fi
fi
docker compose --profile "$LLM_BACKEND" up -d
if [[ "$LLM_BACKEND" == ollama ]]; then
  until docker exec gpu-ollama ollama list >/dev/null 2>&1; do sleep 2; done
  docker exec gpu-ollama ollama pull "$OLLAMA_DEFAULT_MODEL"
fi
TAILSCALE_URL=""
if [[ "$TAILSCALE_ENABLED" == true ]]; then
  "${SUDO[@]}" tailscale serve --bg "${GATEWAY_PORT:-4000}"
  TAILSCALE_DNS=$("${SUDO[@]}" tailscale status --json | python3 -c 'import json,sys; print(json.load(sys.stdin)["Self"].get("DNSName", "").rstrip("."))')
  [[ -n "$TAILSCALE_DNS" ]] && TAILSCALE_URL="https://${TAILSCALE_DNS}/v1"
fi
log "Started $LLM_BACKEND. Gateway: http://127.0.0.1:${GATEWAY_PORT:-4000}"
if [[ -n "$TAILSCALE_URL" ]]; then
  log "Private Tailscale gateway: $TAILSCALE_URL"
  log 'Install Tailscale on your laptop and sign in to the same tailnet, then use this URL as GPU_AGENT_BASE_URL.'
fi
