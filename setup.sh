#!/usr/bin/env bash
# Idempotent Linux installer for the Doomsday Watch watcher.
# Builds a static binary, installs it, and manages a systemd service.
set -euo pipefail

APP_NAME="doomsday-watch"
SERVICE_NAME="doomsday-watch"
SERVICE_USER="doomsday"
INSTALL_BIN="/usr/local/bin/${APP_NAME}"
STATE_DIR="/var/lib/${APP_NAME}"
UNIT_PATH="/etc/systemd/system/${SERVICE_NAME}.service"
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"

log() { printf '[setup] %s\n' "$*"; }
die() { printf '[setup] ERROR: %s\n' "$*" >&2; exit 1; }

PREBUILT=""
while [ $# -gt 0 ]; do
  case "$1" in
    --prebuilt)
      [ $# -ge 2 ] || die "--prebuilt needs a path"
      PREBUILT="$2"
      shift 2
      ;;
    -h|--help)
      echo "Usage: sudo ./setup.sh [--prebuilt PATH]"
      exit 0
      ;;
    *)
      die "unknown argument: $1 (try --help)"
      ;;
  esac
done

[ "$(id -u)" -eq 0 ] || die "run as root: sudo ./setup.sh"
command -v systemctl >/dev/null 2>&1 || die "systemd is required"
command -v useradd >/dev/null 2>&1 || die "useradd is required"

build_dir="$(mktemp -d)"
unit_tmp="$(mktemp)"
trap 'rm -rf "$build_dir" "$unit_tmp"' EXIT

if [ -n "$PREBUILT" ]; then
  [ -f "$PREBUILT" ] || die "prebuilt binary not found: $PREBUILT"
  log "using prebuilt binary ${PREBUILT}"
  install -m 0755 "$PREBUILT" "$build_dir/$APP_NAME"
else
  command -v go >/dev/null 2>&1 || die "Go not found. Install Go 1.22+ (README has an Ubuntu one-liner) or pass --prebuilt PATH."
  log "building ${APP_NAME}"
  cd "$SCRIPT_DIR"
  CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$build_dir/$APP_NAME" .
fi

log "installing binary to ${INSTALL_BIN}"
install -m 0755 "$build_dir/$APP_NAME" "$INSTALL_BIN"

if id -u "$SERVICE_USER" >/dev/null 2>&1; then
  log "system user ${SERVICE_USER} already exists"
else
  log "creating system user ${SERVICE_USER}"
  useradd --system --no-create-home --shell /usr/sbin/nologin "$SERVICE_USER"
fi

log "ensuring state directory ${STATE_DIR}"
install -d -o "$SERVICE_USER" -g "$SERVICE_USER" -m 0700 "$STATE_DIR"

cat > "$unit_tmp" <<EOF
[Unit]
Description=Doomsday Watch (OTAPP movie alert)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=${SERVICE_USER}
Group=${SERVICE_USER}
WorkingDirectory=${STATE_DIR}
StateDirectory=${APP_NAME}
StateDirectoryMode=0700
ExecStart=${INSTALL_BIN}
Restart=always
RestartSec=10
NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
ProtectHome=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictSUIDSGID=yes
LockPersonality=yes

[Install]
WantedBy=multi-user.target
EOF

unit_changed=0
if [ ! -f "$UNIT_PATH" ] || ! cmp -s "$unit_tmp" "$UNIT_PATH"; then
  log "installing systemd unit ${UNIT_PATH}"
  install -m 0644 "$unit_tmp" "$UNIT_PATH"
  unit_changed=1
else
  log "systemd unit is already up to date"
fi

if [ "$unit_changed" -eq 1 ]; then
  systemctl daemon-reload
fi

if systemctl is-enabled --quiet "$SERVICE_NAME" 2>/dev/null; then
  log "service ${SERVICE_NAME} is already enabled"
else
  log "enabling service ${SERVICE_NAME}"
  systemctl enable "$SERVICE_NAME"
fi

log "restarting service ${SERVICE_NAME}"
systemctl restart "$SERVICE_NAME"

log "setup complete"
systemctl --no-pager --full status "$SERVICE_NAME" || true
log "logs: journalctl -u ${SERVICE_NAME} -f"
