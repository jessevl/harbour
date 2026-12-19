# Device passwords

Implemented in `backend/internal/devices`; the collection is `devices`. Phones, Macs and Thunderbird sign in to CalDAV and CardDAV ([dav.md](dav.md)) with a device password, never with the account password. The settings page is Settings › Phones and apps.

The `devices` collection has no API rules. It is reached only through these endpoints, so a hash never leaves the server. Every endpoint needs a signed-in household member (`household.Require`), except the setup profile, which takes a one-time token instead.

## Endpoints

| Request | Response |
| --- | --- |
| `GET /api/devices` | The caller's devices, newest first: `[{"id", "name", "platform", "books", "created", "lastSeenAt", "lastClient", "revokedAt", "companion"}]`. `lastSeenAt` is `""` until the device signs in and is updated at most once a minute. `lastClient` is `ios`, `macos`, `davx5`, `thunderbird` or `other`, read from `User-Agent`. Revoked devices stay listed for 30 days with `revokedAt` set, then disappear |
| `POST /api/devices` `{"name", "platform", "books"?}` | `201` with the new device and its secret, once (below). `400` for an empty or over-100-character name (naming `name` in `data`, as the rename does), an unknown platform or books value, or more than 20 live devices for the person |
| `PATCH /api/devices/{id}` `{"name"}` | `200` with the device. Renames only; `400` naming `name` for an empty or over-100-character name |
| `DELETE /api/devices/{id}` | `204`. Sets `revokedAt` and clears the hash; the next DAV request with it fails (`401`). Revoking a device revokes its companion too. `404` when the device is not the caller's, unless the caller is an admin of the household (a lost phone of a kid) |
| `GET /api/household/devices` | Admins only: every person's live devices, `[{"user", "id", "name", "platform", "lastSeenAt", "lastClient"}]`, for Settings › Phones and apps (the household list, admins), where an admin revokes one with `DELETE /api/devices/{id}` |
| `GET /api/devices/setup/{token}` | No sign-in. The Apple configuration profile of a device made in the last 10 minutes, once (below). `404` for an unknown, used or expired token |

`platform` is one of `ios`, `macos`, `android`, `thunderbird`, `other`. It chooses the setup path and the QR code, and nothing else. `books` is `all` (the default), `family` or `mine`. It limits which address books the device sees ([dav.md](dav.md#address-books-in-an-address-book-home)); calendars are never limited. Kids, who have no Only mine, always get `family`.

### The answer to `POST /api/devices`

```json
{
  "device": {"id": "d3v1c3x8k2m4n5p", "name": "Fold phone", "platform": "android", "books": "all", "created": "2026-11-09 08:12:44.000Z", "lastSeenAt": "", "lastClient": "", "revokedAt": "", "companion": ""},
  "username": "jelle@example.org",
  "password": "d3v1c3x8k2m4n5p.mfrggzdfmztwq2lknnwg23tpobyxe43u",
  "server": "https://home.example.org/dav/",
  "qr": {"kind": "davx5", "text": "davx5://jelle%40example.org:d3v1c3x8k2m4n5p.mfrggzdfmztwq2lknnwg23tpobyxe43u@home.example.org/dav/"},
  "profileUrl": ""
}
```

`password` is shown this once; only its hash is stored. `server` is the server address with `/dav/`: `HARBOUR_PUBLIC_URL`, else the household's own, else the address the browser used for this request (its scheme from the connection or the proxy's `X-Forwarded-Proto`), as invitation links do. The QR code and the Apple profile name the same address; a profile fetched without a set address names the address the phone fetched it from, which is the one in its QR code. The server logs a warning at start when no address is set (deploy/README.md).

## The password

A password is `<device id>.<secret>`: the record id, a dot, and 160 random bits in lowercase base32 without padding. The server stores a bcrypt hash of the secret.

- **Checking.** The id finds the row with one primary-key lookup.
- **The cache.** A successful check is remembered in memory as a SHA-256 of the whole string together with the hash it matched. A request then does not pay for bcrypt each time; the row is read on every request, so revoking takes effect at once.
- **The user name.** It must be the owner's e-mail address (case-insensitive) or user id.


## QR codes

The page draws the QR code in the browser from `qr.text` (with `qrcode-generator` 2.0.4, MIT, no dependencies). The QR code needs the password, and the server never holds it after this answer.

| `platform` | `qr.kind` | `qr.text` | What the phone does |
| --- | --- | --- | --- |
| `ios`, `macos` | `apple-profile` | `https://home.<domain>/api/devices/setup/<token>` | The camera opens Safari, which downloads the configuration profile; Settings installs it |
| `android` | `davx5` | `davx5://<user>:<password>@home.<domain>/dav/`, user and password percent-encoded | DAVx⁵ opens with the server, user and password filled in |
| `thunderbird`, `other` | `url` | `https://home.<domain>/dav/` | Nothing to scan into; the page shows the server, user name and password with copy buttons |

How to use the `davx5://` link and the profile on a phone is in [PHONES.md](../guides/PHONES.md).

## The Apple setup profile

`GET /api/devices/setup/{token}` answers `200` with `Content-Type: application/x-apple-aspen-config` and `Content-Disposition: attachment; filename="Harbour.mobileconfig"`. It holds:

- **CalDAV:** one `com.apple.caldav.account` payload, with host, port 443, SSL, the principal URL `/dav/principals/<user>/`, the user name, the password, and the description "Harbour".
- **CardDAV:** one `com.apple.carddav.account` payload for the Family book. A second one, for Only mine, comes with an adult's device whose `books` is `all`.

The profile is unsigned, so iOS shows it as "Unverified"; `PHONES.md` says so.

**The token** is 128 random bits; the row stores only its SHA-256 (`setupHash`) and an expiry 10 minutes ahead. The password waits sealed with the household key (`setupSealed`). The first fetch, or the expiry, clears all three. A second fetch answers `404`, and so does any fetch after the device is revoked.

### Address books on Apple devices

iOS and macOS show only the first address book of a CardDAV account. An adult creating an `ios` or `macos` device with `books: all` therefore gets two device rows in one transaction:

1. the device itself, with `books: family`;
2. its **companion**, named "`<name>` · Only mine" (a name past 88 characters is cut so the whole fits the 100), with `books: mine` and `companion` pointing at the first row.

The profile holds three accounts: CalDAV with the first password, CardDAV with the first password (the Family book), and CardDAV with the companion's password (Only mine). The list shows the companion indented under its device. Renaming or revoking the device does the same to its companion.

## Data

| Field | Type | Notes |
| --- | --- | --- |
| `user` | relation `users`, cascade delete | The owner |
| `name` | text, 1 to 100 | |
| `kind` | select `dav` | The kind of access; only `dav` exists |
| `platform` | select `ios`, `macos`, `android`, `thunderbird`, `other` | |
| `books` | select `all`, `family`, `mine` | |
| `companion` | relation `devices`, cascade delete | Set on the Only mine row of an Apple device |
| `hash` | text | The bcrypt hash; empty once revoked |
| `lastSeenAt` | date | |
| `lastClient` | text | |
| `revokedAt` | date | |
| `setupHash`, `setupSealed`, `setupExpiresAt` | text, text, date | The one-time profile; empty after use |
| `created`, `updated` | autodate | |

Indexes: `(user, revokedAt)` for the list and the count, and `(setupHash)` for the profile. The daily `dav-purge` job also deletes devices revoked more than 30 days ago.
