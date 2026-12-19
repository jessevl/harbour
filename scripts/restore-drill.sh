#!/usr/bin/env bash
# restore-drill.sh — Proves a Harbour backup restores: fill a running container, back it up, restore it into a fresh
# container and compare the household. Not part of `make check` (it needs Docker and takes a minute).
#
#   make restore-drill                      # PocketBase backup (hot, through the admin API)
#   BACKUP=copy make restore-drill          # cold copy of the pb_data volume (container stopped first)
#   scripts/restore-drill.sh --walk URL     # only fill and verify an instance you started yourself (compose file)
#
# The first-run admin is the household's owner and so also the PocketBase superuser with the same password, which the
# hot backup signs in as; no HARBOUR_ADMIN_* is needed.
#
# What the walk does against a Harbour at URL: first-run setup (a household, an admin and three people), sign in, read
# the household back and remember its people.
# The drill adds: back up container A, start container B on an empty volume restored from the backup, then check that B
# lists the same people, accepts the same admin sign-in and holds the same secret.key (without it every sealed provider
# token would be lost). The backup must include secret.key and must leave out mailcache/: mail lives at the
# provider and the cache refills. The drill fails when either is wrong.
#
# Environment: DRILL_IMAGE (default harbour:latest), DRILL_PORT_A / DRILL_PORT_B (8570 / 8571), DRILL_PREFIX (container
# and volume name prefix, default harbour-drill), BACKUP (pb or copy), DRILL_KEEP=1 (leave containers and volumes).
# Containers and volumes it creates are removed at the end; nothing else is touched.
set -euo pipefail

IMAGE="${DRILL_IMAGE:-harbour:latest}"
PORT_A="${DRILL_PORT_A:-8570}"
PORT_B="${DRILL_PORT_B:-8571}"
PREFIX="${DRILL_PREFIX:-harbour-drill}"
BACKUP="${BACKUP:-pb}"
USER_EMAIL="drill-$$@example.com"
USER_PASSWORD="drill-password-123"
WORK="$(mktemp -d)"
MANIFEST="$WORK/manifest.txt"

need() { command -v "$1" >/dev/null 2>&1 || { echo "restore-drill: $1 is required" >&2; exit 2; }; }
need curl; need jq

log() { printf '== %s\n' "$*"; }
fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }

wait_healthy() { # url
  for _ in $(seq 1 60); do
    curl -fs "$1/api/health" >/dev/null 2>&1 && return 0
    sleep 1
  done
  fail "$1 did not become healthy"
}

people() { # url token -> sorted "name role" lines
  curl -fs "$1/api/household" -H "Authorization: $2" | jq -r '.people[] | "\(.name) \(.role)"' | sort
}

# walk URL: sets the household up and writes $MANIFEST (the sorted people).
walk() {
  local url="$1" auth token
  log "first-run setup"
  auth="$(curl -fs -X POST "$url/api/setup" -H 'content-type: application/json' -d "{
    \"household\":{\"name\":\"Drill home\",\"timeZone\":\"Europe/Amsterdam\"},
    \"admin\":{\"name\":\"Drill\",\"email\":\"$USER_EMAIL\",\"password\":\"$USER_PASSWORD\"},
    \"people\":[{\"name\":\"Mila\",\"role\":\"adult\"},{\"name\":\"Nina\",\"role\":\"kid\",\"birthDate\":\"2017-03-02\"},{\"name\":\"Pip\",\"role\":\"kid\"}]
  }")" || fail "setup refused"
  token="$(jq -r .token <<<"$auth")"
  [ -n "$token" ] && [ "$token" != null ] || fail "setup returned no token"
  people "$url" "$token" >"$MANIFEST"
  [ "$(wc -l <"$MANIFEST" | tr -d ' ')" -ge 4 ] || fail "the household lists fewer than four people"
  log "walk ok: $(wc -l <"$MANIFEST" | tr -d ' ') people"
}

if [ "${1:-}" = "--walk" ]; then
  [ -n "${2:-}" ] || fail "usage: restore-drill.sh --walk URL"
  wait_healthy "$2"
  walk "$2"
  rm -rf "$WORK"
  exit 0
fi

need docker

cleanup() {
  if [ "${DRILL_KEEP:-}" != 1 ]; then
    docker rm -f "$PREFIX-a" "$PREFIX-b" >/dev/null 2>&1 || true
    docker volume rm "$PREFIX-a-data" "$PREFIX-b-data" >/dev/null 2>&1 || true
    rm -rf "$WORK"
  fi
}
trap cleanup EXIT

URL_A="http://127.0.0.1:$PORT_A"
URL_B="http://127.0.0.1:$PORT_B"

log "container A ($IMAGE) on $PORT_A"
docker run -d --name "$PREFIX-a" -p "127.0.0.1:$PORT_A:8070" -v "$PREFIX-a-data:/app/pb_data" "$IMAGE" >/dev/null
wait_healthy "$URL_A"
walk "$URL_A"
# A stand-in for a warm mail cache: the backup must leave it out.
docker exec "$PREFIX-a" sh -c 'mkdir -p /app/pb_data/mailcache && echo cached > /app/pb_data/mailcache/marker.sealed'
KEY_A="$(docker exec "$PREFIX-a" sha256sum /app/pb_data/secret.key | cut -d' ' -f1)"
[ -n "$KEY_A" ] || fail "container A has no secret.key"
# Let the background jobs settle so the backup is quiet.
sleep 3

mkdir -p "$WORK/backup"
if [ "$BACKUP" = pb ]; then
  log "PocketBase backup through the admin API"
  SU="$(curl -fs -X POST "$URL_A/api/collections/_superusers/auth-with-password" -H 'content-type: application/json' \
    -d "{\"identity\":\"$USER_EMAIL\",\"password\":\"$USER_PASSWORD\"}" | jq -r .token)"
  [ -n "$SU" ] && [ "$SU" != null ] || fail "the superuser could not sign in"
  curl -fs -X POST "$URL_A/api/backups" -H "Authorization: $SU" -H 'content-type: application/json' -d '{"name":"drill.zip"}' >/dev/null \
    || fail "backup was refused"
  FT="$(curl -fs -X POST "$URL_A/api/files/token" -H "Authorization: $SU" | jq -r .token)"
  curl -fs "$URL_A/api/backups/drill.zip?token=$FT" -o "$WORK/backup/drill.zip" || fail "backup download"
  ls -l "$WORK/backup/drill.zip"
  docker volume create "$PREFIX-b-data" >/dev/null
  # busybox unzip is in the Alpine base of the Harbour image; the files are then owned by the Harbour user by the entrypoint.
  LISTING="$(docker run --rm -v "$WORK/backup:/backup:ro" --entrypoint sh "$IMAGE" -c 'unzip -l /backup/drill.zip')"
  grep -q 'secret\.key' <<<"$LISTING" || fail "the backup does not include secret.key"
  if grep -q 'mailcache/' <<<"$LISTING"; then fail "the backup includes the mail cache"; fi
  docker run --rm -v "$PREFIX-b-data:/app/pb_data" -v "$WORK/backup:/backup:ro" --entrypoint sh "$IMAGE" \
    -c 'cd /app/pb_data && unzip -q /backup/drill.zip && ls'
else
  log "cold copy of pb_data (container A stopped), without the mail cache"
  docker stop "$PREFIX-a" >/dev/null
  docker volume create "$PREFIX-b-data" >/dev/null
  docker run --rm -v "$PREFIX-a-data:/from:ro" -v "$PREFIX-b-data:/to" --entrypoint sh "$IMAGE" \
    -c 'cd /from && tar cf - --exclude=./mailcache . | tar xf - -C /to'
fi

log "container B on $PORT_B, started on the restored volume"
docker run -d --name "$PREFIX-b" -p "127.0.0.1:$PORT_B:8070" -v "$PREFIX-b-data:/app/pb_data" "$IMAGE" >/dev/null
wait_healthy "$URL_B"

log "verify B"
TOKEN_B="$(curl -fs -X POST "$URL_B/api/collections/users/auth-with-password" -H 'content-type: application/json' \
  -d "{\"identity\":\"$USER_EMAIL\",\"password\":\"$USER_PASSWORD\"}" | jq -r .token)"
[ -n "$TOKEN_B" ] && [ "$TOKEN_B" != null ] || fail "the admin cannot sign in on B"
people "$URL_B" "$TOKEN_B" | diff -u "$MANIFEST" - || fail "the household differs on B"
KEY_B="$(docker exec "$PREFIX-b" sha256sum /app/pb_data/secret.key | cut -d' ' -f1)"
[ "$KEY_B" = "$KEY_A" ] || fail "secret.key differs on B"
if docker exec "$PREFIX-b" test -e /app/pb_data/mailcache/marker.sealed; then fail "the mail cache was restored"; fi
log "restore drill passed ($BACKUP): $(wc -l <"$MANIFEST" | tr -d ' ') people equal, secret.key restored, mail cache left out"
