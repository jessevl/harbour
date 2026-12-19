# Security policy

## Supported versions

Only the latest release receives security fixes. Releases are listed on [GitHub Releases](https://github.com/jessevl/harbour/releases); the image is `ghcr.io/jessevl/harbour`.

## Reporting a vulnerability

Report it privately through GitHub: open the repository's **Security** tab and choose **Report a vulnerability**. Please do not open a public issue or pull request for a security problem.

Include the version, what you did, what happened and what you expected. A proof of concept helps.

## What to expect

You get an acknowledgement, then a fix in a new release, and a security advisory on GitHub that credits you if you wish. If a report turns out not to be a vulnerability, you get the reasoning.

## Security model

- **The first account owns the server.** The owner is also the PocketBase superuser with the same e-mail and password, so the owner can read and change every person's data through PocketBase's API. Complete first run before anyone else can reach a new server, or start with `HARBOUR_ADMIN_EMAIL` and `HARBOUR_ADMIN_PASSWORD` set. Installed from Yard, a one-time setup link creates the owner.
- **Harbour is meant to sit behind a reverse proxy with HTTPS.** Rate limits are keyed by client address, so the proxy must pass it on and PocketBase's trusted-proxy headers must be set (see [deploy/README.md](deploy/README.md)).
- **The superuser only works from home.** Superuser sign-ins (password, OTP, OAuth2, refresh), any request carrying a superuser token, and `/_/` answer 403 from public addresses; home is loopback, private, link-local, Tailscale. The client address is PocketBase's real IP, so behind your own proxy set `HARBOUR_TRUSTED_PROXY_HEADERS` or every client looks local. Use an SSH tunnel from outside.
- **First run of a standalone server needs a one-time secret** printed to stdout at start (24 hours, new at every start, compared in constant time, five wrong tries block for a minute), so a stranger cannot claim a fresh server.
- **PocketBase's admin UI is off** outside development unless `HARBOUR_ALLOW_ADMIN_UI=true`.
- **Sessions are PocketBase tokens in the browser, each tied to a row on the server.** Every token carries the id of its session (one per sign-in), and a token whose session was removed stops working at once. **Settings › Sign-in and security** lists your signed-in browsers with Sign out for each; sign-out ends the browser's session and clears the token and everything the device kept for that person. **Sign out everywhere** renews the person's token key, which ends every session of theirs on every device (a password change does the same). Cross-origin browser calls are refused unless they come from `HARBOUR_PUBLIC_URL`.
- **Every handler checks the caller's role, and one `visibility` package decides what each viewer sees** of a calendar, card or care item through every way out: the API, realtime, CalDAV and CardDAV, search, push, the family page and published calendar addresses (which store only a hash of their token). A kid never signs in: no password, invitation, device password, session or push device.
- **Backups hold `secret.key`** and so every sealed secret. Admins can make one in **Settings › Backups**; only the owner (the superuser) can download, remove or schedule them, through a one-time link. Keep downloaded backups as safe as the server.
- **Secrets are sealed at rest** with AES-GCM under `secret.key` in the data folder, and never logged. Device passwords for phones are hashed and can be revoked.
- **Outbound calls go through one guarded client** that refuses private, loopback, link-local, carrier-grade NAT and other special-purpose addresses (including IPv4 carried in NAT64 and 6to4 addresses) unless an admin allows a mail server on the local network. Mail HTML is sanitized on the server, shown in a sandboxed frame, and remote images load only through a signed proxy. Mail stays at the provider; CalDAV and CardDAV passwords go over https only; Harbour keeps a sealed cache that can be deleted at any time.
- **Dependencies are scanned** with `govulncheck` and `npm audit`. The checks before a release are in [docs/operations/SECURITY.md](docs/operations/SECURITY.md).
