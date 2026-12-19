#!/usr/bin/env bash
# check-generated.sh — Fails if the generated property constants differ from what shared/harbour-properties.json produces.
#
# Runs `node scripts/gen-types.mjs --check`, which regenerates in memory and compares with the committed files.
# HARBOUR_ROOT overrides the repository root (used by scripts/gen-types.test.mjs).

set -euo pipefail

ROOT="${HARBOUR_ROOT:-$(cd "$(dirname "$0")/.." && pwd)}"
SCRIPT="$(cd "$(dirname "$0")" && pwd)/gen-types.mjs"

if ! node "$SCRIPT" --root "$ROOT" --check; then
    echo "check-generated: generated files are stale. Run \`make gen\` and commit the result." >&2
    exit 1
fi
