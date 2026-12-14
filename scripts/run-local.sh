#!/usr/bin/env bash
# Run Accreta locally with password sign-in and persistent, encrypted storage.
#
#   scripts/run-local.sh            # API on :8090 and web app on :3100
#   scripts/run-local.sh api        # API only
#   scripts/run-local.sh dev        # web app in hot-reload dev mode instead of a production build
#   PORT=8080 WEB_PORT=3000 scripts/run-local.sh   # choose other ports
#
# Secrets and data live in .accreta-local/ (git-ignored):
#   master.key      per-deal encryption master key (keep it: data cannot be read without it)
#   session.secret  signs session cookies, so sign-ins survive restarts
#   seed-password   initial password for the seeded users (change it after first sign-in)
#   accreta.snap    sealed data snapshot
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
LOCAL="$ROOT/.accreta-local"
mkdir -p "$LOCAL"
chmod 700 "$LOCAL"

GO="$(command -v go || true)"
[ -z "$GO" ] && [ -x "$HOME/sdk/go/bin/go" ] && GO="$HOME/sdk/go/bin/go"
[ -z "$GO" ] && { echo "Go 1.22+ is required (https://go.dev/dl/)"; exit 1; }

secret() { # file, generator
  [ -s "$1" ] || { (umask 077; eval "$2" > "$1"); }
  cat "$1"
}
export ACCRETA_MASTER_KEY="$(secret "$LOCAL/master.key" 'openssl rand -hex 32')"
export SESSION_SECRET="$(secret "$LOCAL/session.secret" 'openssl rand -hex 32')"
export ACCRETA_SEED_PASSWORD="$(secret "$LOCAL/seed-password" 'echo "Accreta-$(openssl rand -hex 4)-2026"')"
export AUTH_MODE=local
export DATA_FILE="$LOCAL/accreta.snap"
export PORT="${PORT:-8090}"
WEB_PORT="${WEB_PORT:-3100}"
export CORS_ORIGINS="${CORS_ORIGINS:-http://localhost:$WEB_PORT}"
export BACKEND_URL="http://127.0.0.1:$PORT"
for p in "$PORT" "$WEB_PORT"; do
  if lsof -nP -iTCP:"$p" -sTCP:LISTEN >/dev/null 2>&1; then echo "Port $p is already in use. Set PORT / WEB_PORT to free ports."; exit 1; fi
done

echo "Accreta local sign-in"
echo "  Initial password for every seeded user: $ACCRETA_SEED_PASSWORD"
echo "  (stored in .accreta-local/seed-password; only used for users that have no password yet)"
echo "  Users: priya.raman@helix.example (Deal Lead), marcus.chen@helix.example (Diligence Lead),"
echo "         aisha.okafor@helix.example (Reviewer), daniel.weiss@helix.example (Integration Lead),"
echo "         elena.rossi@helix.example (CFO), sam.patel@helix.example (Tenant Admin)"
echo "  Open http://localhost:$WEB_PORT/login  (API: http://127.0.0.1:$PORT)"
echo

cd "$ROOT/backend"
"$GO" build -o "$LOCAL/accreta-server" ./cmd/server
if [ "${1:-}" = "api" ]; then
  exec "$LOCAL/accreta-server"
fi

"$LOCAL/accreta-server" &
API_PID=$!
trap 'kill $API_PID 2>/dev/null' EXIT INT TERM
cd "$ROOT/frontend"
[ -d node_modules ] || npm install
if [ "${1:-}" = "dev" ]; then
  npx next dev -p "$WEB_PORT"
else
  # BACKEND_URL is baked into the /api proxy at build time.
  npx next build
  npx next start -p "$WEB_PORT"
fi
