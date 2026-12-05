#!/usr/bin/env bash
set -Eeuo pipefail
REPO='shazed-x/My_agent'
VERSION="${MY_AGENT_VERSION:-latest}"
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"
case "$ARCH" in x86_64|amd64) ARCH=amd64;; aarch64|arm64) ARCH=arm64;; *) echo "Unsupported CPU architecture: $ARCH" >&2; exit 1;; esac
case "$OS" in linux|darwin) ;; *) echo "Use the Windows instructions in README.md." >&2; exit 1;; esac
ASSET="my-agent-${OS}-${ARCH}"
URL="https://github.com/${REPO}/releases/${VERSION}/download/${ASSET}"
DEST="${HOME}/.local/bin"
mkdir -p "$DEST"
TMP="$(mktemp)"
trap 'rm -f -- "$TMP"' EXIT
if command -v curl >/dev/null 2>&1; then curl -fL --retry 3 "$URL" -o "$TMP"; elif command -v wget >/dev/null 2>&1; then wget -qO "$TMP" "$URL"; else echo 'Install curl or wget first.' >&2; exit 1; fi
chmod 755 "$TMP"
install -m 755 "$TMP" "$DEST/my-agent"
case ":$PATH:" in
	*":$DEST:"*) ;;
	*)
		PROFILE="$HOME/.profile"
		[[ "${SHELL:-}" != */zsh ]] || PROFILE="$HOME/.zshrc"
		LINE="export PATH=\"$DEST:\$PATH\""
		touch "$PROFILE"
		grep -Fqx "$LINE" "$PROFILE" || printf '\n%s\n' "$LINE" >>"$PROFILE"
		export PATH="$DEST:$PATH"
		printf 'Added %s to PATH in %s.\n' "$DEST" "$PROFILE"
		;;
esac
exec "$DEST/my-agent" setup
