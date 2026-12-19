#!/usr/bin/env bash
# dev.sh — Start both frontend and backend dev servers
#
# Frontend: http://localhost:3070  (Vite, proxies /api and /_ to the backend)
# Backend:  http://localhost:8070  (PocketBase, with the fake household)
#
# Usage: ./scripts/dev.sh   (or: make dev)

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
FRONTEND_DIR="$ROOT_DIR/frontend"

if [[ ! -x "$FRONTEND_DIR/node_modules/.bin/vite" ]]; then
    echo "Frontend dependencies not found. Installing..."
    (cd "$FRONTEND_DIR" && npm ci)
fi

# Stop both servers. The trap is cleared first so `kill 0` (which signals this
# script too) cannot re-enter it.
cleanup() {
    trap - EXIT INT TERM
    echo ""
    echo "Shutting down..."
    kill 0 2>/dev/null || true
}
trap cleanup EXIT INT TERM

echo "═══════════════════════════════════════"
echo "  Harbour Development Server"
echo "═══════════════════════════════════════"
echo ""
echo "  Frontend: http://localhost:3070"
echo "  Backend:  http://localhost:8070"
echo "  Admin:    http://localhost:8070/_/"
echo "  Data:     the fake household (HARBOUR_FAKE=1)"
echo ""

echo "Starting backend..."
(cd "$ROOT_DIR/backend" && HARBOUR_DEV=true HARBOUR_FAKE=1 HARBOUR_PUBLIC_URL=http://localhost:3070 go run ./cmd/harbour serve --http=127.0.0.1:8070) &

echo "Starting frontend..."
(cd "$FRONTEND_DIR" && npm run dev) &

# Plain `wait` only: macOS ships bash 3.2, which has no `wait -n`.
wait
