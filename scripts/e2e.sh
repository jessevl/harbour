#!/usr/bin/env bash
# e2e.sh — Runs the Playwright suite (without screenshots) for `make e2e` with one local retry per test.
#
# Builds frontend/dist first: playwright.config.ts starts one fresh backend per worker (the seeded household, HARBOUR_FAKE=1), each
# serving its own copy of that build the way the container does, so each worker has its own household and every spec runs in
# parallel (frontend/e2e/ports.ts). The screenshot tests (tagged @visual) are skipped unless PW_VISUAL=1, which only
# scripts/e2e-visual.sh sets, inside the Playwright container (`make e2e-visual`): baselines are rendered in one place.
#
# Environment: E2E_BACKEND_PORT (first backend, default 8070; the others follow), E2E_WORKERS (default 4), E2E_RETRIES (default 1),
# E2E_SKIP_BUILD=1 (reuse frontend/dist while iterating on specs). Extra arguments go to Playwright (a spec file, --grep).
set -euo pipefail
cd "$(dirname "$0")/../frontend"

if [[ "${E2E_SKIP_BUILD:-}" != 1 ]]; then
  npm run build --silent
fi
exec npx playwright test --retries="${E2E_RETRIES:-1}" "$@"
