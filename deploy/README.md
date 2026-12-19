# Deploying Harbour

| File | What it runs |
| --- | --- |
| `docker-compose.yml` | Harbour alone: one container, one volume (`harbour-data` at `/app/pb_data`), port 8070. It passes the variables of the table below through (all but the two that only Yard sets) from your shell or a `.env` file beside it; each is empty unless you set it, and empty means Harbour's own default. |
| `yard.yml` | Harbour as an app on Yard: pinned image, health check, port on `127.0.0.1` only, `./data` bind, `yard.*` labels. Yard fills its variables and makes the one claim call (see below). |

```sh
export HARBOUR_PUBLIC_URL=https://home.example.org   # where people reach Harbour
export TZ=Europe/Amsterdam                           # the household's zone when HARBOUR_ADMIN_* makes it
docker compose -f deploy/docker-compose.yml up -d
```

On a fresh server Harbour prints a one-time setup link to stdout at start (`docker logs <container>`, a line starting "Open … to set up Harbour"). Open the link, or open the address and paste the secret; the first-run screen then makes the household and its first admin. The secret is new at every start while no household exists, works for 24 hours and is never written to the log database. Without `HARBOUR_PUBLIC_URL`, invitation links, QR codes and device setups use whatever address the browser that makes them used, and Google cannot be set up; the log warns at every start, as it does for an address that is plain `http://` to another machine or not an address at all, and admins see a line about it in Settings › People and storage. Put the container behind HTTPS before phones connect: iOS and Android refuse to sync over plain HTTP outside your own network, and Google's sign-in needs a public address.

**The first account owns the server.** The first person to complete first run becomes the household's owner, and the owner is also the PocketBase superuser with the same e-mail and password, which reads and changes every person's data through PocketBase's API (the dashboard at `/_/` stays off unless `HARBOUR_ALLOW_ADMIN_UI=true`). First run needs that secret, so a stranger cannot claim a fresh server that is reachable from the internet; or start it with `HARBOUR_ADMIN_EMAIL` and `HARBOUR_ADMIN_PASSWORD` set. **The superuser only works from home:** sign-ins as superuser, superuser tokens and `/_/` are refused (403) from public addresses. Home means loopback, 10/8, 172.16/12, 192.168/16, link-local, fc00::/7 and Tailscale (100.64/10). Behind your own reverse proxy set `HARBOUR_TRUSTED_PROXY_HEADERS` (below), or every client looks like the proxy and is treated as local; from outside, reach the dashboard through an SSH tunnel (`ssh -L 8070:localhost:8070 server`). Installed from Yard, the setup link creates the owner and first run stays closed until then.

## Environment

| Variable | What it does |
| --- | --- |
| `HARBOUR_PUBLIC_URL` | The address people use, with `https://` and no trailing slash. Used for invitation links, device setups and their QR codes, the DAV addresses shown in Settings, push and Google's sign-in return. Empty by default: Harbour then uses the household's own address (set by Yard), else the address of each request, and logs a warning at start. |
| `TZ` | The time zone of the household that `HARBOUR_ADMIN_*` creates, such as `Europe/Amsterdam`. Empty or not a zone name: UTC, with a warning in the log. The first-run screen asks the browser instead. |
| `HARBOUR_SETUP_TOKEN` | Set by Yard: 64 hex characters. While it is set and no household exists, the first-run setup answers 401 unless the request carries it in `X-Setup-Token`, and `POST /api/setup/claim` can make the household once. Leave it unset everywhere else: first run is the screen above, guarded by the one-time secret printed at start. |
| `HARBOUR_TRUSTED_PROXY_HEADERS` | Comma-separated headers PocketBase reads the client address from behind a proxy, such as `X-Forwarded-For` (Yard sets it). Saved into PocketBase's trusted proxy setting at start; empty keeps the setting as it is. Without it every client has the proxy's address for the rate limits (below). |
| `HARBOUR_ADMIN_EMAIL`, `HARBOUR_ADMIN_PASSWORD` | Both set, on a database with no people and no `HARBOUR_SETUP_TOKEN`: create the household ("Home", time zone from `TZ` or UTC) and its owner, an adult admin named after the part of the address before the `@`, with this password (at least 10 characters, at most 71 bytes; otherwise an error is logged and nothing is created). The owner is also the PocketBase superuser with the same e-mail and password. On a database that has people, or with a setup token, they do nothing and the log says why. |
| `HARBOUR_RESET_ADMIN_PASSWORD`, `HARBOUR_RESET_ADMIN_EMAIL` | Recovery. At start, sets the password of the person with `HARBOUR_RESET_ADMIN_EMAIL`, or of the owner when that is not set (the owner's superuser follows). The password follows the same rules (10 to 71 bytes). Every session of that person ends, an open setup claim counts as spent, and a warning in the log tells you to remove the variable; the value is never logged. Works with or without a setup token. Remove it after the start, or it sets the same password on every start. |
| `HARBOUR_SERVER_NAME` | How the sign-in screen names this server. Empty: the host the browser asked for. |
| `HARBOUR_CONTACT` | How people reach whoever runs this server, such as `Jelle, jelle@example.org`. The sign-in page shows it under "Forgot your password? Ask the person who runs this server". Empty: no name. |
| `HARBOUR_SUITE_APPS` | The other suite apps installed beside Harbour, `Name=https://address` pairs separated by commas (`Drift=https://drift.home,Yard=https://yard.home`). Yard sets it; the rail's app switcher lists them. Empty: no switcher. |
| `HARBOUR_DAV_LOG` | `1` logs one line per CalDAV or CardDAV request (method, path, status, time, device, client). Errors are always logged. |
| `HARBOUR_DAV_RATE` | Requests a second per device password, default 200 ([dav.md](../docs/api/dav.md#rate-limits)). |
| `HARBOUR_JOB_WORKERS` | How many background jobs run at once, default 2. One is always kept for sending mail. |
| `HARBOUR_ALLOW_ADMIN_UI` | Set to `true` to open the PocketBase dashboard at `/_/`, from home addresses only. Off by default: the dashboard is blocked outside dev mode. |
| `HARBOUR_FAKE` | Set to `1` to serve the fake household (the demo family) instead of an empty one. For trying Harbour out; never on a real household. |
| `HARBOUR_MAIL_CACHE_GB` | Size cap of the sealed mail cache, default 2. |
| `HARBOUR_IMAGE` | Compose only: use this image instead of building (`ghcr.io/<owner>/harbour:latest`). |

## Setup from Yard

Yard deploys `yard.yml`, then calls `POST /api/setup/claim` once on `127.0.0.1:8070` with the token. Harbour makes the household and its first admin, with no password anyone knows, and answers with a link, `<HARBOUR_PUBLIC_URL>/claim/<secret>`, that works for one hour and once. The person opens it, sees their name, e-mail and household already filled, chooses a password, is signed in and lands in first run (mail, calendar, contacts). The claim is spent for good as soon as the household exists; if the link expires unused, ask Yard for a fresh one while the claim is open. Afterwards the way back in is Yard's "Reset the admin password" or the reset variables above; there is no reset by e-mail, because a home server has no mail server. The token and the link are never logged. The contract is Yard's `docs/api/suite.md`; [docs/api/household.md](../docs/api/household.md#setup-claim) has the endpoints.

## Recovery and database access

- **A forgotten password:** Yard's "Reset the admin password", or start the container once with `HARBOUR_RESET_ADMIN_PASSWORD` (and `HARBOUR_RESET_ADMIN_EMAIL` for anybody but the owner), then remove it.
- **The owner's superuser** signs in at `/_/` (when `HARBOUR_ALLOW_ADMIN_UI=true`) and to PocketBase's API with the owner's e-mail and password. To create or reset a superuser by hand: `docker exec -u 10001:10001 <container> /app/harbour superuser upsert <email> <password>` (the container's user is 10001; `docker exec` defaults to root, which would write files the app cannot read).

## Reverse proxy

Harbour speaks plain HTTP on 8070. The proxy terminates TLS and passes everything through.

- **Pass the DAV methods.** CalDAV and CardDAV use `PROPFIND`, `PROPPATCH`, `REPORT`, `MKCALENDAR`, `MKCOL`, `COPY`, `MOVE`, `PUT`, `DELETE` and `OPTIONS` on `/dav/`. A proxy that allows only the usual HTTP methods breaks phone sync with errors that look like bad passwords. Do not let the proxy cache or rewrite `/dav/`, and do not cap request bodies below a few MB (photos on contacts).
- **Answer the well-known addresses.** Phones find the server from the bare domain, so `/.well-known/caldav` and `/.well-known/carddav` must reach Harbour, which redirects them to `/dav/`. If the proxy cannot forward them, give it a redirect of its own to `https://<host>/dav/`.
- **Pass live updates.** `/api/realtime` is a server-sent event stream: turn off response buffering for it (`proxy_buffering off` in nginx) and allow a long read timeout.
- **Compression.** Harbour compresses API answers and its own files when the client accepts it (gzip for the API and DAV listings, brotli or gzip for the app). Leave it to Harbour, or if the proxy compresses, keep it off for `/api/realtime`, which must not be buffered.
- **Pass the client address and the scheme.** Rate limits and the sign-in blocks are keyed by client address. Send `X-Forwarded-For` and set `HARBOUR_TRUSTED_PROXY_HEADERS=X-Forwarded-For`; otherwise every client shares the proxy's address. Failed phone sign-ins count per address and user name, so one stale device does not lock out the rest of the house, but the cap of 100 a minute per address is then shared by everyone. Send `X-Forwarded-Proto` too: links made without `HARBOUR_PUBLIC_URL` follow it.

An nginx server block, as a starting point:

```nginx
server {
    server_name home.example.org;
    client_max_body_size 50m;

    location / {
        proxy_pass http://127.0.0.1:8070;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_buffering off;
        proxy_read_timeout 1h;
    }
}
```

nginx forwards every method by default, including the DAV ones, and the `location /` also covers the well-known paths.

## Behind Yard

In the usual setup Harbour runs as an app on Yard and is reached at `home.<domain>` through Yard's proxy. Yard's proxy already forwards all methods, the well-known paths and the event stream; register Harbour as an app with port 8070 and set `HARBOUR_PUBLIC_URL` to the `home.<domain>` address.

## Backups

Everything Harbour stores is in `pb_data`: `data.db` (people, calendars, contacts, care, rules), `auxiliary.db` and `secret.key`. Two ways to back it up:

- **PocketBase's backup** (preferred, safe while Harbour runs): in the app, **Settings › Backups** (an admin makes one; the owner downloads it, removes old ones and can turn on a nightly backup with a kept count; see [docs/api/backups.md](../docs/api/backups.md)). The same backups are in PocketBase's dashboard at `/_/` (needs `HARBOUR_ALLOW_ADMIN_UI=true`), Settings, Backups, and behind `POST /api/backups` with a superuser token. They are kept in `pb_data/backups` unless S3 is set in the dashboard, so download one now and then and keep it off the server. Restoring is unzipping one into an empty `pb_data` before the first start: stop Harbour, move the old `pb_data` aside, unzip the backup into a new empty one (so `data.db` and `secret.key` are at its top) and start Harbour. There is no restore button, because a restore has to happen before Harbour opens the database.
- **A cold copy**: stop the container, copy the volume, start it again.

Two rules for both:

- **Keep `secret.key`.** It is made on the first start, so even a backup of a fresh install holds it. Provider tokens and mail passwords are sealed with it. A restore without it asks every person to reconnect their accounts.
- **Mail needs no backup.** It lives at the provider. `pb_data/mailcache/` is left out and refills.

`make restore-drill` (`scripts/restore-drill.sh`; needs Docker, `curl` and `jq`) proves it: it fills a container, backs it up, restores into a fresh container and checks that the household, the admin sign-in and `secret.key` come back and the mail cache does not. `BACKUP=copy make restore-drill` uses the cold copy.

## Files folder and its marker

`yard.files` names the bulk-files folder, `/app/pb_data/mailcache` (the sealed mail cache). Yard may mount it from another disk. On the first start Harbour writes `.harbour-files` into it, holding the instance id kept in `pb_data/.instance-id`. On every later start, if the marker names another instance (a different disk or box mounted there), Harbour logs one line saying why and exits non-zero. The cache is rebuildable, so a missing marker never stops the start: an empty folder gets a fresh marker (after a restore, the cache ledger is cleared and mail syncs again, with one log line), and a folder that already holds files is adopted.
