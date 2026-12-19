#!/usr/bin/env bash
# e2e-visual.sh — Runs the screenshot tests (tagged @visual) in the official Playwright container, the one place baselines are rendered and compared (`make e2e-visual`, `make e2e-visual-update`).
#
# Only the browser runs in the container. The backend (fresh data, the fake household) runs on the host and serves a copy of the production build, as for `make e2e`, and the container reaches it with --network host. One worker, so one backend.
# Node modules: the container runs `npm ci` into a named Docker volume mounted over frontend/node_modules, never over the host's. Host modules may belong to another OS or Node version (esbuild and rollup ship native binaries), and the Playwright runner and its browsers must match what the container's image has.
# The volume is named after the lockfile's hash, so it is rebuilt exactly when package-lock.json changes (npm ci cannot clear a mount point, hence a fresh volume instead of a refresh).
#
# Usage: scripts/e2e-visual.sh [compare|update] [playwright args, e.g. e2e/home.spec.ts]
# Environment: E2E_BACKEND_PORT (default 8070), E2E_RETRIES (default 1), E2E_SKIP_BUILD=1 (reuse frontend/dist).
set -uo pipefail

# The image is pinned here, once; the Makefile, CI and CONTRIBUTING.md refer to this script. Its Chromium must be the revision of @playwright/test in frontend/package-lock.json (check with `npx playwright --version`; v1.64.0-noble carries the same Chromium, 1248, as 1.64.1).
PLAYWRIGHT_IMAGE="${PLAYWRIGHT_IMAGE:-mcr.microsoft.com/playwright:v1.64.0-noble}"

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
mode="${1:-compare}"
[[ $# -gt 0 ]] && shift
case "$mode" in
  compare) update_args=() ;;
  update) update_args=(--update-snapshots=changed) ;;
  *) echo "usage: $0 [compare|update] [playwright args]" >&2; exit 2 ;;
esac

backend_port="${E2E_BACKEND_PORT:-8070}"
retries="${E2E_RETRIES:-1}"
frontend="$ROOT/frontend"

command -v docker >/dev/null || { echo "Docker is required: screenshots are rendered only in the Playwright container." >&2; exit 1; }
[[ -x "$ROOT/backend/harbour" || -x "$ROOT/backend/harbour.exe" ]] || { echo "backend/harbour is missing; run make backend-build (make e2e-visual does)." >&2; exit 1; }
if curl -fs "http://localhost:$backend_port/api/health" >/dev/null 2>&1; then
  echo "Something already answers on port $backend_port; stop it or set E2E_BACKEND_PORT." >&2
  exit 1
fi

pids=()
cleanup() {
  trap - EXIT INT TERM
  for pid in "${pids[@]}"; do kill "$pid" 2>/dev/null || true; done
  wait 2>/dev/null || true
}
trap cleanup EXIT INT TERM

wait_for() {
  for _ in $(seq 1 300); do
    curl -fs "$1" >/dev/null 2>&1 && return 0
    sleep 1
  done
  echo "Timed out waiting for $1" >&2
  return 1
}

# The same backend as playwright.config.ts starts: empty data, the fake household, the clock fixed in the seed week, its own copy of the build.
cd "$frontend" || exit 1
[[ "${E2E_SKIP_BUILD:-}" == 1 ]] || npm run build --silent || exit 1
rm -rf ".e2e-data-$backend_port" ".e2e-dist-$backend_port"
cp -R dist ".e2e-dist-$backend_port"
binary="$ROOT/backend/harbour"
[[ -x "$binary" ]] || binary="$ROOT/backend/harbour.exe"
HARBOUR_SUITE_APPS="Drift=https://drift.test" HARBOUR_FAKE=1 HARBOUR_NOW=2026-11-09T07:42:00+01:00 HARBOUR_PUBLIC_URL="http://localhost:$backend_port" HARBOUR_FRONTEND_DIR="$frontend/.e2e-dist-$backend_port" \
  "$binary" serve --http="127.0.0.1:$backend_port" --dir ".e2e-data-$backend_port" &
pids+=($!)
wait_for "http://localhost:$backend_port/api/health" || exit 1

# Files the container writes (.auth, reports, baselines) must belong to the person running this; Docker Desktop maps ownership itself.
user_args=()
[[ "$(uname -s)" == Linux ]] && user_args=(--user "$(id -u):$(id -g)")

volume="harbour-pw-node-modules-$(git -C "$ROOT" hash-object "$frontend/package-lock.json" | cut -c1-12)"
docker volume ls -q --filter name=harbour-pw-node-modules- | grep -vx "$volume" | xargs -r docker volume rm >/dev/null 2>&1 || true
if ! docker volume inspect "$volume" >/dev/null 2>&1; then
  docker volume create "$volume" >/dev/null
  # A new volume is owned by root; hand it to the user the tests run as.
  docker run --rm --user 0 -v "$volume:/nm" "$PLAYWRIGHT_IMAGE" chown "$(id -u):$(id -g)" /nm
fi

# MSYS_NO_PATHCONV keeps Git Bash on Windows from rewriting the container paths.
export MSYS_NO_PATHCONV=1
docker run --rm --init --ipc=host --network host "${user_args[@]}" \
  -v "$ROOT:/work" -v "$volume:/work/frontend/node_modules" -w /work/frontend \
  -e HOME=/tmp -e npm_config_cache=/tmp/.npm -e CI="${CI:-}" \
  -e PW_VISUAL=1 -e E2E_EXTERNAL_SERVER=1 -e E2E_BACKEND_PORT="$backend_port" -e E2E_WORKERS=1 \
  "$PLAYWRIGHT_IMAGE" bash -c '
    set -e
    [ -f node_modules/.installed ] || { npm ci --no-audit --no-fund && touch node_modules/.installed; }
    exec npx playwright test --retries='"$retries"' --grep @visual --workers=1 "$@"
  ' bash "${update_args[@]}" "$@"
