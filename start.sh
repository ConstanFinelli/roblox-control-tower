#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="${CONTROL_TOWER_ROOT:-$HOME}"
PORT="${PORT:-${CONTROL_TOWER_PORT:-8090}}"
DB_PATH="${CONTROL_TOWER_DB:-$SCRIPT_DIR/data/control_tower.db}"
REBUILD=false
OPEN_BROWSER=false

while [[ $# -gt 0 ]]; do
  case "$1" in
    --rebuild)
      REBUILD=true
      shift
      ;;
    --open)
      OPEN_BROWSER=true
      shift
      ;;
    --port)
      PORT="$2"
      shift 2
      ;;
    --root)
      ROOT_DIR="$2"
      shift 2
      ;;
    *)
      echo "Uso: ./start.sh [--open] [--rebuild] [--port 8090] [--root /ruta]"
      exit 1
      ;;
  esac
done

# Cargar .env automáticamente si existe
if [[ -f "$SCRIPT_DIR/.env" ]]; then
  set -a
  # shellcheck disable=SC1091
  source "$SCRIPT_DIR/.env"
  set +a
fi

# Compilar frontend si falta o se pidió --rebuild
if [[ "$REBUILD" == true || ! -f "$SCRIPT_DIR/frontend/dist/index.html" ]]; then
  echo "[control-tower] Compilando frontend..."
  (cd "$SCRIPT_DIR/frontend" && npm run build)
fi

# Compilar backend si falta o se pidió --rebuild
if [[ "$REBUILD" == true || ! -x "$SCRIPT_DIR/backend/bin/control-tower" ]]; then
  echo "[control-tower] Compilando backend..."
  (cd "$SCRIPT_DIR/backend" && go build -o bin/control-tower ./cmd/server)
fi

if [[ "$OPEN_BROWSER" == true ]]; then
  (
    sleep 1.2
    open "http://localhost:$PORT" >/dev/null 2>&1 || true
  ) &
fi

echo "[control-tower] Iniciando en http://localhost:$PORT (root: $ROOT_DIR)"
exec "$SCRIPT_DIR/backend/bin/control-tower" \
  -root "$ROOT_DIR" \
  -port "$PORT" \
  -db "$DB_PATH" \
  -static "$SCRIPT_DIR/frontend/dist" \
  -harness-core "$SCRIPT_DIR/harness-core" \
  -ci-templates "$SCRIPT_DIR/ci-templates"
