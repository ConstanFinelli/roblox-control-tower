#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
PLIST_LABEL="com.roblox.control-tower"
PLIST_PATH="$HOME/Library/LaunchAgents/$PLIST_LABEL.plist"
LOG_PATH="$PROJECT_DIR/data/control-tower.log"

usage() {
  echo "Uso: $0 {install|uninstall}"
  exit 1
}

cmd="${1:-}"
case "$cmd" in
  install)
    mkdir -p "$HOME/Library/LaunchAgents" "$PROJECT_DIR/data"
    cat > "$PLIST_PATH" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>$PLIST_LABEL</string>
  <key>ProgramArguments</key>
  <array>
    <string>/bin/bash</string>
    <string>$PROJECT_DIR/start.sh</string>
  </array>
  <key>WorkingDirectory</key>
  <string>$PROJECT_DIR</string>
  <key>EnvironmentVariables</key>
  <dict>
    <key>PATH</key>
    <string>/usr/local/bin:/opt/homebrew/bin:/Users/$USER/.rokit/bin:/usr/bin:/bin:/usr/sbin:/sbin</string>
  </dict>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>StandardOutPath</key>
  <string>$LOG_PATH</string>
  <key>StandardErrorPath</key>
  <string>$LOG_PATH</string>
</dict>
</plist>
EOF
    launchctl unload "$PLIST_PATH" >/dev/null 2>&1 || true
    launchctl load "$PLIST_PATH"
    echo "[control-tower] Servicio instalado y cargado: $PLIST_PATH"
    echo "[control-tower] Logs en: $LOG_PATH"
    ;;
  uninstall)
    if [[ -f "$PLIST_PATH" ]]; then
      launchctl unload "$PLIST_PATH" >/dev/null 2>&1 || true
      rm -f "$PLIST_PATH"
      echo "[control-tower] Servicio desinstalado: $PLIST_PATH"
    else
      echo "[control-tower] No existe $PLIST_PATH"
    fi
    ;;
  *)
    usage
    ;;
esac
