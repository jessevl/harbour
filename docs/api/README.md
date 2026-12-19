# API reference

Endpoint contracts, one file per area. All `/api` endpoints need a signed-in person (`Authorization: <token>`) unless a file says otherwise; errors use PocketBase's shape. Calendars and contacts are also served over CalDAV and CardDAV under `/dav/`. Every handler starts with `household.Require`, and every response that carries calendar, contact, care or search data passes through `visibility`.

| File | Covers |
| --- | --- |
| [suite-accounts.md](suite-accounts.md) | Harbour managed by Yard: the env, the push routes for people, sign-in with Yard |
| [household.md](household.md) | First-run setup, the household, people and roles, invitations, sign-in, signed-in browsers (sessions), `/api/config`, `/api/health`, `/api/suite/apps` (the app switcher's list), the fake household |
| [dav.md](dav.md) | CalDAV and CardDAV: addresses, well-known redirects, supported methods, reports and properties, sync-collection |
| [devices.md](devices.md) | Device passwords for phones and desktop clients, listing and revoking devices |
| [calendars.md](calendars.md) | Calendars and events through the API: ranges, recurrence, visibility |
| [contacts.md](contacts.md) | Address books, contacts, homes and their members |
| [family.md](family.md) | The family space: meals and Plan dinner, Today, family settings |
| [mail.md](mail.md) | Mail: accounts and discovery, folders, the Inbox and its Updates, threads, reading, the image proxy, findings and their actions, Add to Drift, search, rules, the mail cache |
| [push.md](push.md) | Push: subscriptions and what each device chooses to be told, the payload, new-mail notices |
| [backups.md](backups.md) | Backups of the server over PocketBase's own: the list, making one, the one-time download, removal, the nightly backup |
| [compass.md](compass.md) | Compass, the local AI: status, address and token, Test, per-feature switches |
| [compose.md](compose.md) | Writing mail: drafts, recipients by home, sending with Undo and Send later, the outbox, free times, invitations (iMIP) |
| [care.md](care.md) | The care plan: places, rules, the week, handoffs, sick days, asks and their answer links |
| [connectors.md](connectors.md) | Calendars and contacts kept with Microsoft, Google, iCloud, CalDAV servers and calendar links |
| [sharing.md](sharing.md) | The family home page |

**Error messages.** Errors use PocketBase's shape (`{"status", "message", "data"}`); a refused field is named in `data.fields` (`{"legs": "name at least one leg"}`) or, from PocketBase's own record rules, as `data.<field>.message`. The app never shows a field name or the message of a `400`, `403`, `404` or `5xx`: those are for whoever debugs (it logs them to the browser's console) and the screen says what failed in its own words, with the form's sentence for a field it knows, and a form marks the field it shows, so a handler that refuses a field names it by the body's own key. The message of a `409`, `412` or `422` is written for the person ("This e-mail address belongs to someone else.", "Apple did not accept this app-specific password.", "There is no Home mailbox yet. Add one in Settings, Mail accounts.") and is shown as it is, so a handler that answers one of those writes a full sentence that says what to do.

Also: `GET /api/config` (version, `serverName`, `needsSetup`, `fake`, `davUrl`, `publicUrl`, `contact`) and `GET /api/health`, described in [household.md](household.md). Per-package behavior is also documented in the Go file headers.
