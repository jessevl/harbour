#!/usr/bin/env bash
# dav-test.sh — CalDAV and CardDAV conformance, then a two-way vdirsyncer run. (`make dav-test`, part of CI's Go job.)
#
# What it runs:
#   1. The Go conformance suite (go-webdav's clients plus raw requests, RFC 4791, 6352, 6578, 6764), under a memory
#      limit and a timeout, one package at a time:
#        cd backend && go test -tags davint ./internal/dav/... ./internal/calstore/... ./internal/recur/...
#   2. A fresh Harbour with the fake household (HARBOUR_FAKE=1) built and started on a free port in a temporary
#      directory, a device password for Jelle, and vdirsyncer 0.21.0 two-way sync of `personal`, `family` and
#      `family-book`: sync, change on each side, sync again, and compare both sides by UID.
#
# The Go suite always runs. The vdirsyncer part needs Python 3.9+ and vdirsyncer on the PATH (CI installs the pinned
# version); without them it says so and the script still exits 0, so `make dav-test` never blocks a machine that cannot
# run it. Everything it creates is in one temporary directory that is removed at the end.
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT="$(pwd)"
PINNED_VDIRSYNCER="0.21.0"

echo "dav-test: Go conformance suite"
(
  cd backend
  GOMEMLIMIT="${GOMEMLIMIT:-1GiB}" GOFLAGS="${GOFLAGS:--p=1}" \
    go test -count=1 -timeout 5m -tags davint ./internal/dav/... ./internal/calstore/... ./internal/recur/...
)

PY="$(command -v python3 || command -v python || true)"
if [ -z "$PY" ] || ! "$PY" -c 'import sys; sys.exit(0 if sys.version_info >= (3, 9) else 1)' 2>/dev/null; then
  echo "dav-test: Go suite passed; vdirsyncer run skipped: Python 3.9 or newer is missing (CI runs it)"
  exit 0
fi
if ! command -v vdirsyncer >/dev/null 2>&1; then
  echo "dav-test: Go suite passed; vdirsyncer run skipped: vdirsyncer is not installed (pip install vdirsyncer==${PINNED_VDIRSYNCER}; CI pins it)"
  exit 0
fi
HAVE="$(vdirsyncer --version 2>/dev/null | awk '{print $NF}')"
if [ "$HAVE" != "$PINNED_VDIRSYNCER" ]; then
  echo "dav-test: warning: vdirsyncer $HAVE found, the run is pinned to $PINNED_VDIRSYNCER"
fi

TMP="$(mktemp -d)"
SERVER_PID=""
cleanup() {
  if [ -n "$SERVER_PID" ]; then kill "$SERVER_PID" 2>/dev/null || true; wait "$SERVER_PID" 2>/dev/null || true; fi
  rm -rf "$TMP"
}
trap cleanup EXIT

echo "dav-test: building the server"
(cd backend && CGO_ENABLED=0 go build -o "$TMP/harbour" ./cmd/harbour)

PORT="$("$PY" -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')"
BASE="http://127.0.0.1:$PORT"
HARBOUR_FAKE=1 HARBOUR_PUBLIC_URL="$BASE" "$TMP/harbour" serve --dir "$TMP/pb_data" --http "127.0.0.1:$PORT" >"$TMP/server.log" 2>&1 &
SERVER_PID=$!
for _ in $(seq 1 100); do
  if curl -fsS "$BASE/api/health" >/dev/null 2>&1; then break; fi
  if ! kill -0 "$SERVER_PID" 2>/dev/null; then echo "dav-test: the server stopped:"; cat "$TMP/server.log"; exit 1; fi
  sleep 0.3
done
curl -fsS "$BASE/api/health" >/dev/null || { echo "dav-test: the server did not start:"; cat "$TMP/server.log"; exit 1; }

# A device password for Jelle (the fake household's admin), through the same API the settings page uses.
export BASE TMP
"$PY" -I - <<'PY'
import json, os, urllib.request

base, tmp = os.environ["BASE"], os.environ["TMP"]

def call(method, path, body=None, token=None):
    req = urllib.request.Request(base + path, method=method, data=json.dumps(body).encode() if body is not None else None)
    req.add_header("Content-Type", "application/json")
    if token:
        req.add_header("Authorization", token)
    with urllib.request.urlopen(req) as r:
        return json.loads(r.read())

auth = call("POST", "/api/collections/users/auth-with-password", {"identity": "jelle@harbour.test", "password": "harbour-dev-only"})
dev = call("POST", "/api/devices", {"name": "vdirsyncer", "platform": "other", "books": "all"}, auth["token"])
with open(os.path.join(tmp, "account.json"), "w") as f:
    json.dump({"user": auth["record"]["id"], "username": dev["username"], "password": dev["password"]}, f)
PY
USER_ID="$("$PY" -c 'import json,sys; print(json.load(open(sys.argv[1]))["user"])' "$TMP/account.json")"
USERNAME="$("$PY" -c 'import json,sys; print(json.load(open(sys.argv[1]))["username"])' "$TMP/account.json")"
PASSWORD="$("$PY" -c 'import json,sys; print(json.load(open(sys.argv[1]))["password"])' "$TMP/account.json")"

mkdir -p "$TMP/status" "$TMP/local"
{
  echo '[general]'
  echo "status_path = \"$TMP/status/\""
  for spec in "personal:caldav:calendars:.ics" "family:caldav:calendars:.ics" "family-book:carddav:addressbooks:.vcf"; do
    IFS=: read -r name type home ext <<<"$spec"
    # vdirsyncer allows only letters, digits and _ in pair and storage names; the collection keeps its own name.
    vname="${name//-/_}"
    mkdir -p "$TMP/local/$name"
    cat <<EOF

[pair $vname]
a = "${vname}_local"
b = "${vname}_remote"
collections = null
conflict_resolution = "b wins"

[storage ${vname}_local]
type = "filesystem"
path = "$TMP/local/$name"
fileext = "$ext"

[storage ${vname}_remote]
type = "$type"
url = "$BASE/dav/$home/$USER_ID/$name/"
username = "$USERNAME"
password = "$PASSWORD"
EOF
  done
} >"$TMP/vdirsyncer.conf"
export VDIRSYNCER_CONFIG="$TMP/vdirsyncer.conf"

stamp() { date -u +%Y%m%dT%H%M%SZ; }
ics() { # uid summary
  printf 'BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//dav-test//EN\r\nBEGIN:VEVENT\r\nUID:%s\r\nDTSTAMP:%s\r\nDTSTART:20261110T090000Z\r\nDTEND:20261110T100000Z\r\nSUMMARY:%s\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n' "$1" "$(stamp)" "$2"
}
vcf() { # uid name
  printf 'BEGIN:VCARD\r\nVERSION:3.0\r\nUID:%s\r\nFN:%s\r\nN:%s;;;;\r\nEND:VCARD\r\n' "$1" "$2" "$2"
}
remote_put() { # path content-type body
  curl -fsS -u "$USERNAME:$PASSWORD" -X PUT -H "Content-Type: $2" --data-binary "$3" "$BASE$1" -o /dev/null
}

# Compare both sides: the UIDs and summaries in the local directory against what the server holds.
compare() { # name home ext
  "$PY" -I - "$1" "$2" "$3" <<'PY'
import base64, os, re, sys, urllib.request, xml.etree.ElementTree as ET
name, home, ext = sys.argv[1:4]
base, tmp = os.environ["BASE"], os.environ["TMP"]
import json
acct = json.load(open(os.path.join(tmp, "account.json")))
auth = "Basic " + base64.b64encode(f"{acct['username']}:{acct['password']}".encode()).decode()

def request(method, url, body=None, headers=None):
    req = urllib.request.Request(url, method=method, data=body)
    req.add_header("Authorization", auth)
    for k, v in (headers or {}).items():
        req.add_header(k, v)
    with urllib.request.urlopen(req) as r:
        return r.read().decode()

coll = f"{base}/dav/{home}/{acct['user']}/{name}/"
listing = request("PROPFIND", coll, b'<D:propfind xmlns:D="DAV:"><D:prop><D:getetag/></D:prop></D:propfind>', {"Depth": "1", "Content-Type": "application/xml"})
hrefs = [h.text for h in ET.fromstring(listing).iter("{DAV:}href") if h.text and not h.text.endswith("/")]
def key(text):
    uid = re.search(r"^UID:(.*)$", text, re.M).group(1).strip()
    label = re.search(r"^(?:SUMMARY|FN):(.*)$", text, re.M).group(1).strip()
    return uid, label
remote = {key(request("GET", base + h)) for h in hrefs}
local_dir = os.path.join(tmp, "local", name)
local = set()
for f in os.listdir(local_dir):
    if f.endswith(ext):
        with open(os.path.join(local_dir, f), encoding="utf-8") as fh:
            local.add(key(fh.read()))
if local != remote:
    print(f"dav-test: {name}: the two sides differ\n  only local:  {sorted(local - remote)}\n  only server: {sorted(remote - local)}")
    sys.exit(1)
print(f"dav-test: {name}: {len(local)} objects, both sides equal")
PY
}

run_sync() { vdirsyncer sync >"$TMP/sync.log" 2>&1 || { echo "dav-test: vdirsyncer failed:"; cat "$TMP/sync.log"; echo "--- server log"; tail -30 "$TMP/server.log"; exit 1; }; }

# vdirsyncer records each pair once with discover before its first sync (it asks nothing with collections = null, so it reads no input).
vdirsyncer discover </dev/null >"$TMP/discover.log" 2>&1 || { echo "dav-test: vdirsyncer discover failed:"; cat "$TMP/discover.log"; echo "--- server log"; tail -30 "$TMP/server.log"; exit 1; }

echo "dav-test: vdirsyncer round 1: an object on each side"
for name in personal family; do
  ics "local-$name" "From the phone" >"$TMP/local/$name/local-$name.ics"
  remote_put "/dav/calendars/$USER_ID/$name/remote-$name.ics" "text/calendar" "$(ics "remote-$name" "From the server")"
done
vcf "local-card" "Local Card" >"$TMP/local/family-book/local-card.vcf"
remote_put "/dav/addressbooks/$USER_ID/family-book/remote-card.vcf" "text/vcard" "$(vcf "remote-card" "Remote Card")"
run_sync
for spec in "personal:calendars:.ics" "family:calendars:.ics" "family-book:addressbooks:.vcf"; do IFS=: read -r n h e <<<"$spec"; compare "$n" "$h" "$e"; done

echo "dav-test: vdirsyncer round 2: change on each side, delete one"
for name in personal family; do
  ics "local-$name" "Edited on the phone" >"$TMP/local/$name/local-$name.ics"
  remote_put "/dav/calendars/$USER_ID/$name/remote-$name.ics" "text/calendar" "$(ics "remote-$name" "Edited on the server")"
done
rm -f "$TMP/local/family-book/local-card.vcf"
remote_put "/dav/addressbooks/$USER_ID/family-book/remote-card.vcf" "text/vcard" "$(vcf "remote-card" "Remote Card Edited")"
run_sync
for spec in "personal:calendars:.ics" "family:calendars:.ics" "family-book:addressbooks:.vcf"; do IFS=: read -r n h e <<<"$spec"; compare "$n" "$h" "$e"; done

echo "dav-test: vdirsyncer round 3: nothing changed, nothing to do"
run_sync
for spec in "personal:calendars:.ics" "family:calendars:.ics" "family-book:addressbooks:.vcf"; do IFS=: read -r n h e <<<"$spec"; compare "$n" "$h" "$e"; done

echo "dav-test: ok"
