#!/usr/bin/env bash
set -euo pipefail

# Build and install Modex Gateway for Linux (systemd user service)
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
HOST_DIR="$REPO_ROOT/host"
INSTALL_ROOT="$HOME/.codex-mobile"
BIN_DIR="$INSTALL_ROOT/bin"
LOCAL_BIN="$HOME/.local/bin"
SYSTEMD_DIR="$HOME/.config/systemd/user"
SERVICE_NAME="modex-gateway.service"

if ! command -v go >/dev/null 2>&1; then
  echo "error: go toolchain not found in PATH" >&2
  exit 1
fi

umask 077
mkdir -p "$INSTALL_ROOT" "$INSTALL_ROOT/run" "$BIN_DIR" "$LOCAL_BIN" "$SYSTEMD_DIR"
chmod 700 "$INSTALL_ROOT" "$INSTALL_ROOT/run" "$BIN_DIR"

echo "==> Building cmgateway (linux/$(go env GOARCH))..."
(
  cd "$HOST_DIR"
  go build -trimpath -o "$BIN_DIR/cmgateway.new" ./cmd/cmgateway
)
chmod 700 "$BIN_DIR/cmgateway.new"
mv -f "$BIN_DIR/cmgateway.new" "$BIN_DIR/cmgateway"

ln -sfn "$BIN_DIR/cmgateway" "$BIN_DIR/modex"
ln -sfn "$BIN_DIR/cmgateway" "$LOCAL_BIN/modex"

cat > "$SYSTEMD_DIR/$SERVICE_NAME" <<EOF
[Unit]
Description=Modex Gateway (OpenAI Codex Mobile Companion for Linux)
Documentation=https://github.com/enjiew/codex-mobile
After=network-online.target codex-app-server.service
Wants=network-online.target

[Service]
Type=simple
ExecStart=$BIN_DIR/cmgateway
Restart=on-failure
RestartSec=3
UMask=0077
Environment=HOME=$HOME
Environment=PATH=$LOCAL_BIN:/usr/local/bin:/usr/bin:/bin

[Install]
WantedBy=default.target
EOF
chmod 644 "$SYSTEMD_DIR/$SERVICE_NAME"

echo "==> Enabling and starting $SERVICE_NAME..."
systemctl --user daemon-reload
systemctl --user enable --now "$SERVICE_NAME"
systemctl --user restart "$SERVICE_NAME"

echo "==> Waiting for gateway panel-url..."
for _ in $(seq 1 20); do
  if [ -f "$INSTALL_ROOT/panel-url" ]; then
    break
  fi
  sleep 0.3
done

echo "==> Running diagnostics..."
"$BIN_DIR/cmgateway" version
"$BIN_DIR/cmgateway" diagnose
systemctl --user --no-pager -l status "$SERVICE_NAME" | head -n 18
echo ""
echo "Done! Run 'modex' in an interactive terminal to display the pairing QR code."
