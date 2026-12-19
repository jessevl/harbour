# Suite accounts: Harbour managed by Yard

Harbour's side of the contract in Yard's `docs/api/suite-accounts.md`. The client id is `harbour`. Standalone (either variable missing, or a secret that is not 64 hex characters), every route below but `info` answers `404` as if absent.

## Env

| Name | Meaning |
| --- | --- |
| `HARBOUR_YARD_URL` | Yard's address for the browser, no trailing slash (`https://box.local`). The token's `iss`. |
| `HARBOUR_SUITE_SECRET` | 32 random bytes, hex. Never logged. The push key (`HMAC-SHA256(secret, "yard-suite-push-v1")`, hex) and the sign-in key (`HMAC-SHA256(secret, "yard-suite-signin-v1")`, raw) are derived at start. |

`deploy/yard.yml` takes both as `${NAME}`.

## Roles

| Yard | Harbour |
| --- | --- |
| `owner` | the owner (the first admin): an adult Admin who cannot be removed or changed to another role |
| `admin` | an adult with the admin flag: the household, kids and the Home mailbox |
| `member` | an adult without it: plans everything, reads their own mail |

`GET /api/suite/roles` answers `{"roles": {"admin": "Household, kids and the Home mailbox", "member": "Plans everything, reads their own mail"}}`.

## Routes

`GET /api/suite/info` (public): `{"managed": false}` or `{"managed": true, "yardUrl", "clientId": "harbour", "public"}`. `public` is `true`, and `yardUrl` is Yard's public sign-in address, when the request's Host is one of the public origins Yard pushed with `PUT /api/suite/config` (below); otherwise `false` and the home Yard address.

Push routes need `Authorization: Suite <push key>` (constant time): `401` without or with another key. They are exempt from PocketBase's reject-unknown-token check.

- `GET /api/suite/config` and `PUT /api/suite/config`: `{publicOrigins:["https://harbour.example.net"], signinUrl:"https://signin.example.net"}`. `https` origins without a path (at most 16), `signinUrl` an `https` origin or `""`; `[]` and `""` clear it. `PUT` answers `204`, `400` for bad input; `GET` returns what is stored. Kept in `_params` (key `suite_gate`). Optional `homeNets` (Yard detects the box's on-link global IPv6 prefixes): at most 16 masked IPv6 prefixes in `2000::/3`, `/48` to `/64` (`400` otherwise; omitted means none; `GET` returns it). Managed only, an address inside one of them counts as home for the superuser and `/_/` rule, held in memory (updated on `PUT`, loaded at start). A public Host stays `404`.
- `GET /api/suite/people`: every adult, `{sub, name, email, role, enabled}`; `sub` is `null` for an adult not linked to Yard. Kids are not listed.
- `PUT /api/suite/people/{sub}`: upsert by `sub` (1 to 64 of `[A-Za-z0-9_-]`); `name` 1 to 80, `email` valid, at most 254, unique case-insensitively (`409` with `data.email`), `role` owner, admin or member (`400` otherwise), `enabled`. `role: owner` links the existing owner whatever its e-mail (a second, different owner is `409`; the owner cannot be demoted, `409`; the owner is never disabled). A new person gets a random password nobody knows, a colour, the first-run onboarding offer and their own calendar and address book. A pushed adult is never the owner by being first. `enabled: false` renews the person's token key (their sessions end) and `devices.Verify` refuses their device passwords.
- `DELETE /api/suite/people/{sub}?data=keep|delete`: `204`. The household's own removal runs (mail accounts, connectors, own calendars and books). `keep` (default) hands the person's own calendars and address books to the owner as "<name> (kept)"; `delete` deletes them. The owner is `409`; `keep` before the owner exists is `409`; an unknown sub is `204`; any other `data` is `400`.
- `POST /api/suite/signin` (public, rate limited like password sign-in: five a minute per address) with `{idToken, nonce}`, checked by Frameer's `suitetoken`: strict base64url, alg exactly HS256, signature under the sign-in key, `iss` = `HARBOUR_YARD_URL`, `aud` = `harbour`, `exp` in the future and at most 10 minutes ahead, `iat` present, before `exp` and at most 5 minutes ahead, `sub` 1 to 64 of `[A-Za-z0-9_-]`, `nonce` equal, `jti` not seen in ten minutes. `400` malformed, `401` any other failure, `403` "You don't have access to Harbour. Ask your Yard admin." when the account is disabled (no session record is made). Otherwise the person is upserted as a `PUT` would (a missed push heals) and the answer is the one of password sign-in: `{token, record}`, the token carrying its session.

## Managed mode in the app

- `POST /api/collections/users/auth-with-password` and `POST /api/account/password` answer `403` "Sign in with Yard." for everyone, the owner included. `/api/suite/info` and `/api/suite/signin` stay open from any address.
- **Database admin.** Under Yard the PocketBase superuser is not the owner: it does not mirror the owner's e-mail or password and does not exist until the owner switches *Database admin* on in Yard. Yard pushes with the push key: `GET /api/suite/dbadmin` answers `{enabled, email}`; `PUT /api/suite/dbadmin {password}` (8 characters to 71 bytes) creates the superuser `dbadmin@harbour.yard.local` or sets its password and ends its sessions (`200 {email}`, `400` for a bad password); `DELETE /api/suite/dbadmin` removes it (`204`, also when there is none). It, its tokens and `/_/` work from home and Tailscale addresses only. `HARBOUR_RESET_ADMIN_PASSWORD` sets its password from the host, creating it if needed. While Yard is down nobody can start a new session; recovery is from the host.
- `POST /api/household/people` with `role: adult`, `POST /api/household/people/{id}/invitation`, `DELETE` of an adult, and `PATCH` of an adult's name, role or admin flag answer `403`; `POST /api/invitations/{token}/accept` answers `404`; `POST /api/account/password` answers `403` for anyone but the owner. Kids are unchanged.
- The id token travels in the browser's URL fragment to `/suite/callback`, which removes it from the address bar and checks `state` before posting it.

## The gate

- **Host matching.** The request's `Host` (Yard's proxy keeps the original) is lowercased, a trailing dot and `:443` are dropped, and it is compared with the host of each public origin. `X-Forwarded-Host` counts only when the connecting peer is a loopback address.
- **Sign-in page.** On a public Host the page goes straight to *Continue with Yard* once per tab (a `sessionStorage` flag, so a refusal does not loop); the button stays for a retry. `redirect_uri` is `window.location.origin` plus `/suite/callback`.
- **Superuser.** `/_/` and every superuser token or sign-in answer `404` on a public Host, from any client address (a second layer behind Yard's proxy); the home-address rule stays for other hosts. Under Yard, an address inside a `homeNets` prefix pushed with `PUT /api/suite/config` also counts as home (the owner's LAN has a global IPv6 prefix); the public-Host `404` is unchanged.
