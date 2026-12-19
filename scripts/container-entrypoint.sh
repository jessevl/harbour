#!/bin/sh
# container-entrypoint.sh — Fixes data-directory ownership, then drops root and starts Harbour.
set -eu

DATA_DIR="/app/pb_data"
WRITE_TEST="$DATA_DIR/.harbour-write-test"
HARBOUR_UID="10001"
HARBOUR_GID="10001"

mkdir -p "$DATA_DIR/storage"

if [ "$(id -u)" = "0" ]; then
  # Only what is not already the app user's: on a large files disk a chown -R at every start touches every file.
  # Same end result as chown -R (symlinks are changed, not followed). The bulk files folder (the mail cache, which the
  # app writes itself and backups leave out) is walked only when its top folder is wrong: a first run, or a disk
  # that was mounted from another system. Everything else is checked file by file, so restored state is always fixed.
  FILES_DIR="$DATA_DIR/mailcache"
  PRUNE=""
  if [ -d "$FILES_DIR" ] && [ "$(stat -c '%u:%g' "$FILES_DIR")" = "$HARBOUR_UID:$HARBOUR_GID" ]; then
    PRUNE="1"
  fi
  if [ -n "$PRUNE" ]; then
    find "$DATA_DIR" -path "$FILES_DIR" -prune -o \( ! -user "$HARBOUR_UID" -o ! -group "$HARBOUR_GID" \) -exec chown -h "$HARBOUR_UID:$HARBOUR_GID" {} +
  else
    find "$DATA_DIR" \( ! -user "$HARBOUR_UID" -o ! -group "$HARBOUR_GID" \) -exec chown -h "$HARBOUR_UID:$HARBOUR_GID" {} +
  fi
  exec su-exec "$HARBOUR_UID:$HARBOUR_GID" /app/entrypoint.sh "$@"
fi

if ! touch "$WRITE_TEST" 2>/dev/null; then
  cat >&2 <<'MSG'
Harbour cannot write to /app/pb_data.

If you are using a bind mount, make sure the host directory exists and is writable by UID/GID 10001:10001.

Example:
  mkdir -p /srv/harbour/pb_data
  chown -R 10001:10001 /srv/harbour/pb_data

Then restart the container.
MSG
  exit 1
fi

rm -f "$WRITE_TEST"

exec /app/harbour "$@"
