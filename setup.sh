#!/usr/bin/env bash
set -Eeuo pipefail
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
cd "$SCRIPT_DIR"
SUDO=()
(( EUID == 0 )) || SUDO=(sudo)
log() { printf '[%s] %s\n' "$(date -Is)" "$*"; }
die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }
usage() { printf 'Usage: %s [--non-interactive]\n' "$0"; }
INTERACTIVE=true
while (($#)); do
  case "$1" in
    --non-interactive) INTERACTIVE=false ;;
    -h|--help) usage; exit 0 ;;
    *) usage >&2; die "unknown option: $1" ;;
  esac
  shift
done

[[ -f /etc/os-release ]] || die 'Ubuntu 22.04/24.04 is required.'
. /etc/os-release
[[ "$ID" == ubuntu && ( "$VERSION_ID" == 22.04 || "$VERSION_ID" == 24.04 ) ]] || die 'Ubuntu 22.04/24.04 is required.'
command -v python3 >/dev/null || die 'python3 is required.'
[[ -f .env ]] || install -m 600 .env.example .env
chmod 600 .env

# Write one dotenv key safely while retaining comments and unrelated settings.
set_env() {
  local name=$1 value=$2
  NAME="$name" VALUE="$value" python3 - <<'PY'
import os
from pathlib import Path
p = Path('.env')
name, value = os.environ['NAME'], os.environ['VALUE']
lines = p.read_text().splitlines()
replacement = f'{name}={value}'
for i, line in enumerate(lines):
    if line.startswith(name + '='):
        lines[i] = replacement
        break
else:
    lines.append(replacement)
p.write_text('\n'.join(lines) + '\n')
p.chmod(0o600)
PY
}
get_env() { sed -n "s/^$1=//p" .env | tail -n 1; }
ask() {
  local label=$1 current=$2 answer
  if [[ "$INTERACTIVE" != true ]]; then printf -v "$3" '%s' "$current"; return; fi
  read -r -p "$label [$current]: " answer </dev/tty
  printf -v "$3" '%s' "${answer:-$current}"
}
ask_choice() {
  local label=$1 current=$2 valid=$3 value
  while true; do
    ask "$label" "$current" value
    case " $valid " in *" $value "*) printf -v "$4" '%s' "$value"; return;; esac
    printf 'Choose one of: %s\n' "$valid" >&2
  done
}

# Configure interactively; reruns default to the saved values.
if [[ "$INTERACTIVE" == true ]]; then
  printf '\nGPU LLM server setup — press Enter to keep each shown default.\n\n'
  ask_choice 'Inference backend (vllm/ollama)' "$(get_env LLM_BACKEND)" 'vllm ollama' BACKEND
  set_env LLM_BACKEND "$BACKEND"
  ask 'Gateway port' "$(get_env GATEWAY_PORT)" VALUE; [[ "$VALUE" =~ ^[0-9]+$ ]] && (( VALUE > 0 && VALUE < 65536 )) || die 'Gateway port must be 1-65535.'; set_env GATEWAY_PORT "$VALUE"
  if [[ "$BACKEND" == vllm ]]; then
    ask 'Hugging Face model ID' "$(get_env VLLM_MODEL)" VALUE; set_env VLLM_MODEL "$VALUE"
    ask 'Maximum context length' "$(get_env MAX_MODEL_LEN)" VALUE; [[ "$VALUE" =~ ^[0-9]+$ ]] || die 'Context length must be numeric.'; set_env MAX_MODEL_LEN "$VALUE"
    ask 'GPU memory utilization (0.1-1.0)' "$(get_env GPU_MEMORY_UTILIZATION)" VALUE; set_env GPU_MEMORY_UTILIZATION "$VALUE"
    ask 'Tensor parallel size' "$(get_env TENSOR_PARALLEL_SIZE)" VALUE; [[ "$VALUE" =~ ^[1-9][0-9]*$ ]] || die 'Tensor parallel size must be positive.'; set_env TENSOR_PARALLEL_SIZE "$VALUE"
    read -r -s -p 'Hugging Face token (Enter keeps saved value): ' TOKEN </dev/tty; printf '\n'
    [[ -n "$TOKEN" ]] && set_env HF_TOKEN "$TOKEN"
  else
    ask 'Default Ollama model tag' "$(get_env OLLAMA_DEFAULT_MODEL)" VALUE; set_env OLLAMA_DEFAULT_MODEL "$VALUE"
    ask 'Ollama context length' "$(get_env OLLAMA_NUM_CTX)" VALUE; [[ "$VALUE" =~ ^[0-9]+$ ]] || die 'Context length must be numeric.'; set_env OLLAMA_NUM_CTX "$VALUE"
  fi
  ask_choice 'Enable private Tailscale access? (yes/no)' yes 'yes no' TS_ANSWER
  [[ "$TS_ANSWER" == yes ]] && set_env TAILSCALE_ENABLE true || set_env TAILSCALE_ENABLE false
  if [[ "$TS_ANSWER" == yes ]]; then
    ask 'Tailscale device name' "$(get_env TAILSCALE_HOSTNAME)" VALUE; set_env TAILSCALE_HOSTNAME "$VALUE"
    read -r -s -p 'Optional Tailscale auth key (Enter for browser login): ' TOKEN </dev/tty; printf '\n'
    [[ -n "$TOKEN" ]] && set_env TAILSCALE_AUTHKEY "$TOKEN"
  fi
  ask_choice 'Open gateway directly on public network? (not recommended)' "$(get_env EXPOSE_PUBLIC_PORT)" 'true false' VALUE
  set_env EXPOSE_PUBLIC_PORT "$VALUE"
  CURRENT_KEY=$(get_env API_KEY)
  if [[ -z "$CURRENT_KEY" || "$CURRENT_KEY" == changeme ]]; then CURRENT_KEY="sk-gpu-$(openssl rand -hex 32)"; fi
  set_env API_KEY "$CURRENT_KEY"
  log 'Saved settings in .env with owner-only permissions.'
fi

# Load validated settings after the wizard; .env is trusted operator configuration.
set -a
# shellcheck disable=SC1091
. ./.env
set +a
: "${API_KEY:?API_KEY is required in .env}"
[[ "$LLM_BACKEND" == vllm || "$LLM_BACKEND" == ollama ]] || die 'LLM_BACKEND must be vllm or ollama.'
[[ "$EXPOSE_PUBLIC_PORT" == true || "$EXPOSE_PUBLIC_PORT" == false ]] || die 'EXPOSE_PUBLIC_PORT must be true or false.'

# LiteLLM must target the selected backend on the Compose network.
if [[ "$LLM_BACKEND" == ollama ]]; then
  set_env LLM_MODEL "ollama/${OLLAMA_DEFAULT_MODEL}"
  set_env LLM_API_BASE 'http://ollama:11434'
  export LLM_MODEL="ollama/${OLLAMA_DEFAULT_MODEL}" LLM_API_BASE='http://ollama:11434'
else
  set_env LLM_MODEL "openai/${VLLM_MODEL}"
  set_env LLM_API_BASE 'http://vllm:8000/v1'
  export LLM_MODEL="openai/${VLLM_MODEL}" LLM_API_BASE='http://vllm:8000/v1'
fi
if [[ "$API_KEY" == changeme ]]; then
  API_KEY="sk-gpu-$(openssl rand -hex 32)"
  set_env API_KEY "$API_KEY"
  export API_KEY
fi

if ! command -v nvidia-smi >/dev/null || ! nvidia-smi >/dev/null 2>&1; then
  die 'NVIDIA driver unavailable. Install a supported driver using ubuntu-drivers, reboot, then rerun.'
fi
log 'GPU detected:'
nvidia-smi --query-gpu=name,memory.total --format=csv,noheader
if ! command -v docker >/dev/null || ! docker compose version >/dev/null 2>&1; then
  log 'Installing Docker Engine and Compose v2.'
  curl -fsSL https://get.docker.com | "${SUDO[@]}" sh
fi
"${SUDO[@]}" systemctl enable --now docker
if ! dpkg-query -W -f='${Status}' nvidia-container-toolkit 2>/dev/null | grep -q 'install ok installed'; then
  log 'Installing NVIDIA Container Toolkit.'
  curl -fsSL https://nvidia.github.io/libnvidia-container/gpgkey | "${SUDO[@]}" gpg --dearmor --yes -o /usr/share/keyrings/nvidia-container-toolkit-keyring.gpg
  curl -fsSL https://nvidia.github.io/libnvidia-container/stable/deb/nvidia-container-toolkit.list | sed 's#deb https://#deb [signed-by=/usr/share/keyrings/nvidia-container-toolkit-keyring.gpg] https://#' | "${SUDO[@]}" tee /etc/apt/sources.list.d/nvidia-container-toolkit.list >/dev/null
  "${SUDO[@]}" apt-get update -qq
  "${SUDO[@]}" apt-get install -y nvidia-container-toolkit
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
      log 'Open the Tailscale login URL printed next to add this GPU server to your tailnet.'
      "${SUDO[@]}" tailscale up --hostname="${TAILSCALE_HOSTNAME:-gpu-llm-server}" --accept-routes || true
      read -r -p 'After approving the GPU server in your browser, press Enter: ' </dev/tty
      "${SUDO[@]}" tailscale up --hostname="${TAILSCALE_HOSTNAME:-gpu-llm-server}" --accept-routes
    fi
  fi
  TAILSCALE_ENABLED=true
fi
if command -v ufw >/dev/null && "${SUDO[@]}" ufw status | grep -q 'Status: active'; then
  [[ "$EXPOSE_PUBLIC_PORT" != true ]] || "${SUDO[@]}" ufw allow "${GATEWAY_PORT:-4000}/tcp"
fi

docker compose --profile "$LLM_BACKEND" up -d
if [[ "$LLM_BACKEND" == ollama ]]; then
  until docker exec gpu-ollama ollama list >/dev/null 2>&1; do sleep 2; done
  docker exec gpu-ollama ollama pull "$OLLAMA_DEFAULT_MODEL"
fi
TAILSCALE_URL=''
if [[ "$TAILSCALE_ENABLED" == true ]]; then
  "${SUDO[@]}" tailscale serve --bg "${GATEWAY_PORT:-4000}"
  TAILSCALE_DNS=$("${SUDO[@]}" tailscale status --json | python3 -c 'import json,sys; print(json.load(sys.stdin)["Self"].get("DNSName", "").rstrip("."))')
  [[ -n "$TAILSCALE_DNS" ]] && TAILSCALE_URL="https://${TAILSCALE_DNS}/v1"
fi
printf '\nSetup complete. Backend: %s\nGateway: http://127.0.0.1:%s/v1\n' "$LLM_BACKEND" "${GATEWAY_PORT:-4000}"
if [[ -n "$TAILSCALE_URL" ]]; then
  printf 'Laptop URL: %s\n\nInstall Tailscale on your laptop and sign in to the same account.\nSet GPU_AGENT_BASE_URL to the URL above.\nSet GPU_AGENT_API_KEY to the API_KEY stored in this server\047s .env file.\n' "$TAILSCALE_URL"
fi
printf 'Run ./scripts/healthcheck.sh to verify the gateway.\n'
