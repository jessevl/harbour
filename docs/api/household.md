# Household, people and sign-in API

One household per server. People are PocketBase `users` records with a role. Signing in uses PocketBase's own `POST /api/collections/users/auth-with-password` (rate limited to five a minute per address); every other endpoint here needs `Authorization: <token>` unless it says otherwise. Errors use PocketBase's shape (`{"status", "message", "data"}`); a `400` for a field that breaks its rule names it in `data` by the body's own key (`{"data": {"timeZone": {…}}}`: `name`, `initial`, `hue`, `role`, `birthDate`, `timeZone`, `email`, `password`, `oldPassword`), and `POST /api/setup` and `POST /api/setup/claim` put the part of the body before it (`admin.email`, `household.timeZone`, `people.1.role`), so a form can mark the field.

## The person shape

```json
{
  "id": "u1a2b3c4d5e6f7g",
  "name": "Jelle",
  "initial": "J",
  "hue": "blue",
  "role": "adult",
  "admin": true,
  "owner": true,
  "email": "jelle@example.org",
  "hasSignIn": true,
  "birthDate": "",
  "schoolGroup": ""
}
```

- `role` is `adult` or `kid`. An adult is an **Admin** (`admin` true) or a **Member**; `admin` is only ever true for adults and at least one adult is always an admin. `owner` is true for the household's owner only (below), who stays an adult admin. A kid is a profile that never signs in: no e-mail, password, invitation, device password, session or push device.
- `hue` is one of the ten hues (`gray`, `brown`, `orange`, `yellow`, `green`, `teal`, `blue`, `purple`, `pink`, `red`), never coral. A new person gets the first hue not yet taken, starting at `blue` and going on in that order (blue, purple, pink, red, gray, …, teal); once all ten are taken, the least-used hue, ties broken by the same order.
- `initial` is the first letter of the name, upper case, unless set.
- `email` is shown only to adults and to the person themself; others get `""`. `hasSignIn` says whether the person can sign in (has an e-mail and a password).
- `birthDate` (`YYYY-MM-DD` or `""`) and `schoolGroup` (free text, e.g. "group 5") matter for kids.
- `quickActions` is in the person's own entry only, and only once they have chosen: `{"hover": ["archive", "read", "snooze", "delete"], "swipeRight": "read", "swipeLeft": "archive"}`, the actions of a mail row (up to four in the desktop row's hover tray, in order; one for each swipe on a phone, `null` for none). The ids are `archive`, `read`, `snooze`, `delete`, `star`, `move`, `remind` and `spam`. Without it the app shows its defaults (the ones above, `frontend/src/lib/quickActions.ts`), so a person who never chose follows a change of the defaults. It is kept on the person (`users.quickActions`, hidden from the record API), so every device they sign in on has the same row.

## First run

`GET /api/setup` (no auth) → `{"needsSetup": true}` while no household exists.

`POST /api/setup` (no auth; only while `needsSetup`, else 409; needs the header `X-Setup-Token`: with `HARBOUR_SETUP_TOKEN` set that token, otherwise, unless `HARBOUR_ADMIN_*` made the household, the one-time secret the server printed to stdout at start, valid 24 hours, new at every start; `401` without or wrong, `429` after five wrong tries; `GET /api/setup` and `/api/config` never carry it):

```json
{
  "household": { "name": "The Verbeek home", "timeZone": "Europe/Amsterdam" },
  "admin": { "name": "Jelle", "email": "jelle@example.org", "password": "at least 10 characters" },
  "people": [
    { "name": "Mila", "role": "adult" },
    { "name": "Nina", "role": "kid", "birthDate": "2017-03-02", "schoolGroup": "group 5" }
  ]
}
```

`household.timeZone` defaults to `UTC` when missing. Creates the household, the admin (an adult with `admin: true`, who becomes the owner, below) and the other people without sign-ins. Returns `{"token", "record", "household"}` as PocketBase's auth response does, so the app is signed in at once. `people` may be empty. Rate limited with the sign-in limiter (five a minute per address, shared with sign-in and accepting invitations).

### Setup claim

For a Harbour installed by Yard. The contract (header, body, answers) is Yard's `docs/api/suite.md`; this is Harbour's side.

- **`HARBOUR_SETUP_TOKEN` unset:** nothing changes; `POST /api/setup/claim` answers 404.
- **Set (64 hex characters):** until a household exists, `POST /api/setup` answers 401 without the header `X-Setup-Token` carrying the token. The token is compared in constant time; five wrong ones make every token check answer `429` for a minute.
- `POST /api/setup/claim` (header `X-Setup-Token`; body `{household:{name,timeZone}, admin:{name,email}, publicUrl}`, at most 4 KiB) makes the household (with `publicUrl` as its address) and the admin in one transaction, with a random password nobody knows, and answers `200 {"url": "<publicUrl>/claim/<secret>", "expiresAt"}`. Errors: `400` (a field breaks its rule, nothing is spent), `401`, `404`, `409` (the admin has set a password, for every later call too; or a repeated call whose household or admin differs from the first), `429`, `503` (collections missing: still migrating).
- **A claim stays open until the admin has set a password through the link.** While it is open, another `POST /api/setup/claim` with the right token and the same household and admin answers `200 {url, expiresAt}` with a fresh link, and every earlier unused link stops working (the old rows are deleted). The only state is the link's `usedAt`; no flag exists. The ordinary `POST /api/setup` stays `409` while the claim is open. A household made by the ordinary setup has no claim link and is never an open claim.
- The link is a 32-byte secret kept only as its SHA-256, in `invitations`, valid for one hour and one use. `GET /api/claim/{token}` (no auth) → `{"person": {"name","email"}, "household": {"name","timeZone","publicUrl"}, "managed"}` (`managed` is true under Yard, where the page asks for no password), `404` when unknown, used or expired. `POST /api/claim/{token}/accept` with `{"password"}` (at least 10 characters; sharing the sign-in limiter) sets it, marks the link used and answers like PocketBase's auth response. **Under Yard** (`HARBOUR_YARD_URL` and `HARBOUR_SUITE_SECRET` set) the claim sets no password: the body may be empty, a `password` in it is ignored (not refused), the admin keeps the random unusable password from the claim, and the answer is the same session. The app page is `/claim/{token}`, which leads into first run; under Yard it shows the welcome and one "Open Harbour" button and no password field.
- The token and the link never reach a log: the request log masks `/claim/` and `/api/claim/` secrets like other link tokens, and the token travels in a header.

## The household

`GET /api/household` (any person) →

```json
{
  "id": "h1…",
  "name": "The Verbeek home",
  "timeZone": "Europe/Amsterdam",
  "weekStart": "monday",
  "people": [ /* person shapes, adults first, then kids by birth date */ ]
}
```

`weekStart` is the household's first day of the week, `monday` or `sunday` (Settings › Week and holidays, any adult: `PATCH /api/family/settings`, [family.md](family.md#family-space-settings)). Every screen that draws weeks starts them on it; week numbers stay ISO.

`PATCH /api/household` (admin): `{"name"?, "timeZone"?}` → the household. `timeZone` must be an IANA zone. When the zone changes, the answer also carries `"zoneJob": "<id>"`, the `household-zone` job (queued in the same transaction; follow it with `GET /api/jobs/{id}`, whose `done` and `total` count the calendar objects read). A job that is still waiting does the work of a second change, and its id is answered.

### A change of zone

Floating times, dates and the plan's wall-clock times are read in the household's zone. The job reads the zone when it runs, so it can run again with the same result, and rebuilds:

- **The care plan's events**: every `DTSTART`, `DTEND`, `RECURRENCE-ID`, `EXDATE` and `RDATE` written in another zone gets the household's zone with the same wall-clock value (a pick-up at 18:00 stays at 18:00), an `RRULE`'s `UNTIL` moves to the same wall-clock moment, and the plan is written again. One-off changes stay on their day and time.
- **Term days**: the `EXDATE;X-HARBOUR-AUTO=TERM` lines of term-only events are written again with the closed days of the new zone.
- **The calendar index**: `dtstart`, `dtend`, `rangeStart`, `rangeEnd`, `allDay` and `recurs` of every stored calendar object are read again from its text in the new zone (the text, the ETag and the modseq stay). Each collection where a row changed raises its `ruleEpoch`, so open screens and phones read it again.

Events with a `TZID` of their own keep it and their instant. Dinners, the Care calendar, birthdays, reminders, the connectors' work-day window and every answer about days are computed with the zone on each request and follow at once.

## People

| Endpoint | Who | Does |
| --- | --- | --- |
| `POST /api/household/people` | admin | Body: `name`, `role` (`adult` or `kid`), optional `hue`, `initial`, `birthDate`, `schoolGroup`, `admin` (adults only). Returns the person (no sign-in yet; a kid never gets one). |
| `PATCH /api/household/people/{id}` | admin, or the person for their own `name`, `initial`, `hue` and `quickActions` | Changes the fields above (admin only; `quickActions` only ever by the person themself, `403` for anyone else, an admin too). `quickActions` is the whole choice (`400` for an unknown id, more than four or a repeat on hover, or anything but one id or `null` for a swipe) or `null`, which forgets it (back to the defaults). Changing a role from adult drops `admin`. `409`: taking `admin` from the last admin or changing their role; taking `admin` or adult from the owner; making an adult who signs in a kid (a kid never signs in); changing the role of an adult who has a mail account or a connector of their own ("which only adults have"; they are removed first). A kid may become an adult, who is then invited. A role change raises every collection's `ruleEpoch`. The e-mail address cannot be changed here: PocketBase renews the token key on an address change. |
| `DELETE /api/household/people/{id}` | admin | Removes the person: `204`. `409` for yourself, the owner and the last admin, and while a message is being sent from one of their mail accounts (nothing is removed then). First their mail accounts are removed from Harbour (index, cache, drafts; nothing changes at the provider), their connectors disconnected (the grant ends at the provider where it can; copies are deleted) and their own calendars and address books deleted with their objects; then the row goes, and with it their devices, push subscriptions, sessions, visibility rules, invitations, jobs, drafts and outbox, and a kid's care rules and overrides. Their drop-offs and pick-ups from today on become open ([care.md](care.md#people-who-leave)). Events that named them stay; an event for nobody else is in the Everyone lane, and a handoff for nobody else is open. A step that fails answers its error and leaves the person, so the admin tries again. |

Realtime: changes publish on the `household` topic as `{"action": "update", "household": {…}}` with the full household shape, so open screens refresh their people.

## Invitations

An admin invites a person who has no sign-in yet; the link lets them set their e-mail and password ("Welcome, Mila").

`POST /api/household/people/{id}/invitation` (admin) → `{"url": "https://home.example.org/invite/<token>", "expiresAt": "…"}`. The token is 32 random bytes, base64url; only its SHA-256 is stored. It lasts 7 days. A new invitation replaces the person's previous one. A person who already has a sign-in gets 409, and so does a kid: a kid has no invitation.

`GET /api/invitations/{token}` (no auth) → `{"person": {"name", "initial", "hue"}, "household": {"name"}, "invitedBy": {"name"}}`, or 404 when the token is unknown, used or expired.

`POST /api/invitations/{token}/accept` (no auth): `{"email", "password"}` → the PocketBase auth response (`{"token", "record"}`). Marks the invitation used. 409 when the e-mail belongs to someone else. Rate limited with the sign-in limiter.

## The signed-in person

The app reads its own person from the auth record (`record`) and the household from `GET /api/household`. Sign out is client-side (clear the token).

### Onboarding progress

`PUT /api/me/onboarding` `{"step", "status"?, "choices"?}` keeps where the signed-in person is in the first-run flow, in `users.preferences.onboarding`, so it follows them across devices (the app reads it back from the signed-in person's auth record, `preferences.onboarding`, after `authRefresh`; there is no `GET`). `step` is a lower-case name (`welcome`, `email`, `calendar`, `contacts`, `sign-in`, `done`), `status` is `in-progress` (the default), `later` ("I'll do this later") or `done`, `choices` is a small object (at most 2 KB) of what they picked. Any signed-in person may call it, for themself only; the answer is the stored object. An adult who is given a sign-in by `POST /api/setup`, `HARBOUR_ADMIN_EMAIL`, a claim (`POST /api/claim/{token}/accept`) or an invitation (`POST /api/invitations/{token}/accept`) starts with `{"step": "welcome", "status": "in-progress"}` unless they already have progress: the app opens onboarding when such a person signs in on the start page, and offers "Finish setting up" until the status is `done`. `400` for a bad `step` or `status` or oversized `choices`, `401` without a sign-in. The flow itself is client-orchestrated over the existing endpoints (mail discover, connect, accounts, visibility defaults, devices).

## Configuration

`GET /api/config` (no auth) → `{"version", "serverName", "needsSetup", "fake", "davUrl", "publicUrl", "contact"}`. `fake` is true when the server runs with `HARBOUR_FAKE=1` (the demo household, for development and e2e). `davUrl` is the CalDAV and CardDAV base address, the server address (`HARBOUR_PUBLIC_URL`, else the household's own) with `/dav/`, for the "Use Harbour in other apps" card before any device exists; it is `""` when no address is set. `publicUrl` is that server address itself (`""` when none is set): an admin whose browser uses another origin, or none is set, sees a notice in Settings › People. `contact` is `HARBOUR_CONTACT`, how to reach the person who runs the server; the sign-in page shows it under "Forgot your password?". Addresses and a contact line are not household data, so they need no sign-in.

The PocketBase dashboard `/_/` answers 404 outside dev mode unless `HARBOUR_ALLOW_ADMIN_UI` is set.

## Suite apps

Under Yard the account routes of the suite contract are in [suite-accounts.md](suite-accounts.md).

`GET /api/suite/apps` (signed-in people) → `{"apps": [{"id": "drift", "name": "Drift", "url": "https://drift.home"}]}`: the other suite apps installed beside Harbour, for the rail's app switcher. It reads `HARBOUR_SUITE_APPS`, "Name=https://address" pairs separated by commas, which Yard writes and keeps current. `id` is the lowercased name; a pair without a name or `=`, with an address that is not an absolute http(s) URL, or with a name already listed is skipped. The list is `{"apps": []}` when the variable is not set, so an app installed by hand shows no switcher. Signed out is 401.

## Owner and recovery

The first admin (the person first run or Yard's claim makes) is the **owner**: `users.owner`, a hidden flag that only server code and superusers write; there is one, and it never leaves the server. Standalone, the owner is also the PocketBase superuser with the same e-mail address and the same password hash (under Yard the superuser is a separate account that Yard switches on): after every save of the owner (first run, the claim's password, the account route, an e-mail change, a reset) the matching `_superusers` record is created or brought in step, found by the owner's previous or current address; an owner without an address has none. Nothing else creates or changes that superuser, and a server that has an owner without one gets one at start. Other admins are app admins only. The superuser opens PocketBase's dashboard and API, never a person's session.

- `POST /api/account/password` (any signed-in person) `{"oldPassword", "password"}` changes your own password. `400` for a wrong old password or a new one under 10 characters or over 71 bytes; rate limited with the sign-in limiter. Every other session of the person ends; the answer is a fresh auth response (`{token, record}`) so this one continues. When the person is the owner, the superuser follows. Every push subscription of the person is removed ([push.md](push.md#subscriptions)); the app subscribes the device that made the change again.
- `POST /api/account/sign-out-everywhere` (any signed-in person) ends every session of yours on every device, this one too: the server renews your token key, so each token issued to you stops working, and the answer is `204` with no fresh token. When you are the owner, the superuser sessions end with yours. Every push subscription of yours is removed ([push.md](push.md#subscriptions)). Device passwords for DAV stay (revoke them in Devices). Every row in `sessions` of yours goes with it. The app asks first, in Settings › Profile and in Settings › Sign-in and security.
- **No reset by e-mail.** `POST /api/collections/{users,_superusers}/request-password-reset` and `.../confirm-password-reset` answer `404`: a home server has no mail server. People ask whoever runs the server, who uses Yard's "Reset the admin password" or `HARBOUR_RESET_ADMIN_PASSWORD` (see `deploy/README.md`).
- `HARBOUR_ADMIN_EMAIL` and `HARBOUR_ADMIN_PASSWORD` create the household and the owner on an empty database when no `HARBOUR_SETUP_TOKEN` is set.
- `HARBOUR_RESET_ADMIN_PASSWORD` with `HARBOUR_RESET_ADMIN_EMAIL` (the owner when empty) sets that person's password at start, ends their sessions, marks their unused invitations used (an open setup claim is spent) and logs a warning to remove the variable, never the value. Under Yard it sets the password of the database admin superuser (`dbadmin@harbour.yard.local`, created if needed) and no one else's. It changes nothing, and logs why, for a password under 10 characters or over 71 bytes, an address nobody has, or a server with no owner yet.
- **Superuser access outside Yard:** `docker exec -u 10001:10001 <container> /app/harbour superuser upsert <email> <password>` (PocketBase's own command; the container runs as 10001).

`GET /api/health` (no auth) → `{"status": "ok", "version"}`.

## Signed-in browsers

Each sign-in is a **session** (`internal/sessions`): a row with the browser's User-Agent, its address, when it signed in and when it was last seen. Every token PocketBase hands to a person (sign-in, first run, an invitation, the claim, a password change, `auth-refresh`) is minted by Harbour with PocketBase's own claims, key and lifetime plus a `sid` claim, the session's id; a refresh keeps it, every other sign-in makes a new session. A request whose token names a session that no longer exists (or another person's) is treated as having no token, as an expired one is: protected routes answer `401`, public ones still answer. When the check itself cannot read the sessions (a database error, not a missing row), the request answers `503` instead, so it fails closed without showing the session-expired prompt (the app treats only `401` as an ended session). `lastSeen` and the address are written at most once every five minutes. Tokens without `sid` keep working until they expire; their first refresh (the app refreshes when it opens) gives them a session. Sessions not seen for longer than a token lives plus a day are deleted each night. Superuser impersonation tokens have no session.

- `GET /api/account/sessions` (any signed-in person) → `{"sessions": [{"id", "userAgent", "ip", "signedInAt", "lastSeenAt", "current"}]}`, your own, the most recently seen first. `current` marks the session of the calling token. The address is the one the server saw (behind a proxy, the one its trusted headers give); there is no lookup of where it is.
- `DELETE /api/account/sessions/{id}` (any signed-in person) signs one of your browsers out: `204`; its token stops working at once and realtime clients that subscribed with it lose their sign-in. `404` for an unknown session or one that is not yours.
- `POST /api/account/sign-out` (any signed-in person) ends the calling token's session at the server, `204` (also for a token without a session). The app calls it when you sign out.

## The fake household

With `HARBOUR_FAKE=1` the server seeds, once, the demo household: "The Verbeek home" in Europe/Amsterdam with Jelle (adult, admin, blue), Mila (adult, orange), Nina (kid, teal, group 5, born 2017-03-02), Tim (kid, purple, group 3, born 2019-06-14), and Pip (kid, pink, born 2024-01-20). Jelle (the admin and owner) and Mila have sign-ins: `jelle@harbour.test` and `mila@harbour.test` with the password from `HARBOUR_FAKE_PASSWORD` (default `harbour-dev-only`); the kids never sign in. Oma Rie and Opa Hans are cards of the Family book (contacts), who hold the helpers' care of the plan by their card UIDs (`seed.CardRie`, `seed.CardHans`): Opa Hans's card holds `hans@verbeek.example` and Oma Rie's `oma@verbeek.example`, so an ask to them is e-mailed (from the Home mailbox) with real answer links, which `GET /api/fake/mail/outbox` shows. The same seed writes the household's care: four places, the usual week of the three children, a sports day, four stored handoffs and the helpers' away days (`care.WriteBase`).

Jelle's Work calendar (`work`) is an ICS feed connector on the in-process fake ([connectors.md](connectors.md#fakes)): `https://outlook.office365.com/owa/calendar/fake0000/calendar.ics`, checked every 30 minutes on work days, its first download made by the seed, read-only, with Mila at busy-place. Its events are on Tuesday 17, Wednesday 18 and Friday 20 November 2026 (a Roadmap review at 10:00 and a 1:1 with Lieke at 14:00) and a weekly Team stand-up on weekdays from 16 November, so none falls in the seed's week of 9 to 15 November. The admin's Microsoft and Google apps are set with fake client IDs, so Settings › Connected accounts is filled. Mila has no connector, so onboarding can be walked from her invitation.
