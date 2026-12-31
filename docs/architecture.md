# Architecture

How Harbour is put together and the rules that keep it correct and fast. What each part does for a user is in [product.md](product.md), the endpoint contracts are in [api/](api/README.md). Each Go and TypeScript file starts with a header that says what it is for; this document covers what the files do not say on their own.

## Overview

One Go binary (PocketBase plus Harbour's packages, `CGO_ENABLED=0`) serves the API, realtime events, CalDAV and CardDAV, and the built React app. Data lives in PocketBase's SQLite database under `pb_data`. The browser keeps a copy in IndexedDB and works offline through a sync engine; phones sync their own apps over CalDAV and CardDAV. Everything ships as one container with one volume (`/app/pb_data`).

```text
browser: React app ─ stores ─ sync engine ─ IndexedDB (Dexie)
                                  │  /api/*, PocketBase records, SSE
phones:  Calendar, Contacts, DAVx⁵, Thunderbird ── CalDAV/CardDAV /dav
server:  Go + PocketBase ─ internal/* packages ─ SQLite (pb_data)
                                  │  outbound only, through netguard
providers: IMAP, SMTP, JMAP, Microsoft Graph, Google, iCloud, ICS feeds, web push
```

The server never needs a callback from outside: every provider is called out to, so a home server behind a router works. Outbound calls go through `internal/netguard` (HTTP client and TCP dialer with time, size and redirect caps), which refuses private addresses unless an admin allows a host.

`cmd/harbour/main.go` starts PocketBase and calls `server.Setup`, which wires hooks, middleware, routes, jobs and realtime. Configuration is read from `HARBOUR_*` environment variables (`internal/config`).

**Fake mode.** With `HARBOUR_FAKE=1` the server seeds a demo household (`internal/seed`) and every provider is an in-process fake. `make dev` and the e2e suite use it. `HARBOUR_NOW` fixes the clock of the family and calendar code, only together with fake mode; jobs, tokens and mail's due times keep the real clock.

## Repository layout

```text
backend/     cmd/harbour, internal/*, migrations/
frontend/    Vite app; frameer/ is the Frameer submodule; e2e/ holds the Playwright specs
  src/routes     file routes (TanStack Router)
  src/shell      rail, pane, docked bar, phone header and tab bar, service worker registration
  src/features   one folder per section; features never import each other
  src/ui         Harbour's shared components
  src/stores     Zustand, one concern per store
  src/api        typed clients, the only way to the server
  src/sync       the offline engine (see its README)
  src/lib        pure helpers and selectors
  src/generated  generated from shared/
shared/      custom properties, care kinds and the test vectors that Go and TypeScript both run
deploy/      compose files and the deployment guide
scripts/     dev, e2e, code generation, DAV conformance, restore drill
```

## State

| What | Where | Backup |
| --- | --- | --- |
| People, settings, care, meals, rules, connectors | PocketBase collections in `data.db` | PocketBase backup |
| Calendars and contacts | `dav_objects`: iCalendar and vCard text plus index columns | Same |
| Mail | At the provider. Harbour holds an index of envelopes, threads and findings | Not needed: it rebuilds |
| Mail cache | `pb_data/mailcache/`: whole messages, sealed, capped by `HARBOUR_MAIL_CACHE_GB` (default 2) | Left out: it refills |
| Drafts and outbox | Sealed rows and `pb_data/drafts/` | Same as the database |
| Provider tokens, mail passwords | Sealed in their rows | Needs `secret.key`, which the backup includes |

## Rules that never break

- **Text is the truth.** The iCalendar or vCard text in `dav_objects.data` is what is stored. Index columns are rebuilt from it and written only together with it.
- **Unknown properties and parameters survive every write**, because phones put things in objects Harbour does not model. Golden files written like what each client sends prove it (`internal/calstore/testdata/clients`).
- **A UID never changes, an href is stable, the ETag changes on every write and only then, and every write bumps the collection's `modseq`.**
- **Times keep their TZID.** Floating and all-day values stay so. Conversion happens only for display.
- **Mail belongs to the provider.** Harbour works with an empty mail cache, and an action on mail is applied at the provider first.
- **Findings are suggestions.** Nothing is created from mail without a person's action.
- **Care is computed** from places, rules and overrides, and changed only through the `care` package.
- **Secrets** are sealed with `internal/secrets` (AES-256-GCM, key in `<data dir>/secret.key`) and never logged.

## Data model

PocketBase collections have no client rules, except `meals` and the rule that lets people read their own `users` record. The app reaches everything else through the endpoints of the owning package. Migrations live in `backend/migrations`; they are append-only and idempotent, and each has a test that runs it twice.

| Tables | Purpose |
| --- | --- |
| `household`, `users`, `invitations`, `sessions`, `devices` | The one household, its adults and kids, invitation links, browser sign-ins, device passwords (hashes) |
| `dav_collections`, `dav_collection_prefs`, `dav_objects`, `dav_objects_fts`, `deleted_objects` | Calendars and address books, per-viewer name and colour, every stored object with its index columns and tombstones, full-text search, deleted events kept 30 days |
| `contact_folders`, `dav_contact_keys`, `dav_contact_dismissals` | Folders of an address book, duplicate keys, pairs marked as not the same |
| `visibility_rules`, `calendar_feeds` | The level each viewer gets; published calendar links (token hash) |
| `meals` | One dinner a day |
| `places`, `care_rules`, `care_overrides`, `care_closures`, `handoffs`, `handoff_marks`, `helper_away`, `care_asks`, `care_ask_links` | The care plan and what changes it on a day |
| `mail_accounts`, `mail_folders`, `mail_messages`, `mail_threads`, `mail_findings`, `mail_rules`, `mail_senders`, `mail_reminders`, `mail_saved_searches`, `mail_saved_replies`, `mail_drafts`, `outbox`, `mail_ai` | Mail accounts and their index, findings, rules, drafts, the outbox and cached AI answers |
| `connectors`, `connector_items`, `connector_cursors`, `connector_log`, `connect_flows`, `connector_apps` | Connected provider accounts, remote ids and versions, cursors, history, sign-ins in progress, the household's client IDs |
| `jobs`, `rate_limits`, `push_subscriptions`, `push_keys`, `push_reminders`, `compass_config` | Queue, limiter windows, web push, the Compass connection |

A household is **adults** (an admin or a member) and **kids** (profiles that never sign in). A person who looks after the children without an account is a contact card in the Family book. This keeps permissions to one question per role.

## Backend packages

All under `backend/internal`. Dependencies point downward; there are no cycles.

| Package | What it does |
| --- | --- |
| `contentline` | Lossless parser and writer for iCalendar and vCard lines |
| `props` | The `X-HARBOUR-*` property registry, generated from `shared/` |
| `recur` | Recurrence expansion, time zones, term time |
| `calstore` (`ical`, `vcard`, `idx`, `patch`, `live`) | The only writer of DAV objects and collections; models, validation and index reading; realtime messages |
| `visibility` | What any viewer sees of any object |
| `household`, `sessions`, `devices` | People and roles (`Require`), browser sessions, device passwords and phone setup |
| `dav` | The CalDAV and CardDAV server |
| `calendar`, `contacts`, `family`, `share` | The calendar, contacts and family APIs; published calendar links |
| `holidays` | Public holidays by rule (Netherlands, Belgium, Germany) and the Dutch school holidays as data |
| `care` (`engine`, `model`, `kinds`) | The care plan: a pure engine, its store, API and Care calendar |
| `mailsrc` (`imap`, `smtp`, `jmap`, `memsrc`) | The provider interface of mail and its adapters |
| `mail` | Accounts, index, reading, search, rules, findings, compose, outbox, AI worker |
| `extract`, `extract/when` | Findings from mail text; the typed-entry grammar (English and Dutch) |
| `sanitize`, `itip`, `videolink`, `logos`, `discover` | Mail HTML, invitations by mail, video call links, sender logos, finding a provider's servers |
| `connectors` (`msgraph`, `google`, `icloud`, `icsfeed`, `mailbridge`, `fakes`) | Calendars and contacts kept with a provider |
| `push`, `compass`, `suite`, `backup` | Web push, the local AI service, running under Yard, backups |
| `jobs`, `realtime`, `secrets`, `netguard`, `zonechange`, `stamp`, `config`, `server`, `seed`, `testutil` | Queue, custom topics, sealing, guarded outbound calls, a change of the household's zone, versions of computed answers, environment, wiring, demo data, test helpers |

Parts that every app of the suite needs (home-network checks, the log mask, sign-in through Yard, the job queue, the rate limiter, the setup claim, static file policy, the test harness) come from Frameer's Go kit, `github.com/jessevl/frameer/go`. `backend/go.mod` replaces it with `frontend/frameer/go`, so the submodule pins its version.

## Calendars and contacts

### Store

`contentline` reads a tree of components and lines, keeps the original bytes of every line and writes unchanged lines back byte for byte. General-purpose iCalendar libraries are used for values only, because they re-encode objects and drop what they do not know.

`calstore` is the only writer of `dav_objects`. `Put`, `Edit`, `Delete` and `Move` are each one transaction that keeps text, index, ETag and `modseq` consistent.

- **Tombstones.** A delete keeps the row with its text emptied for 90 days, which is what sync needs. Older sync tokens then fail and clients resync. The last text of an event that a person deleted goes to `deleted_objects`, a separate table, because a tombstone can be revived by any `PUT`.
- **Visibility changes** alter what a viewer sees without a write, so each collection has a `ruleEpoch` inside its sync tokens. An old epoch is an invalid token.
- **Carry-over.** Some phones drop properties they do not know. When a `PUT` over DAV drops an `X-HARBOUR-*` property, the store puts it back, and the answer leaves out the ETag so the client fetches again.
- **Only VEVENT and VCARD.** Tasks live in Drift; a VTODO is refused.
- **Computed collections** (Dinners, Birthdays, Public holidays, Care) keep no rows. They are built on request; their sync token and ETags are hashes of their inputs.

Contact folders are a column beside the card, not separate address books or `CATEGORIES`: iOS shows one book per account and drops `CATEGORIES` on edit.

### Recurrence, zones and term time

`recur` expands a series into the instances that overlap a window and resolves IANA names, Windows names and custom `VTIMEZONE` blocks. Expansion happens only on the server. A second expander in the browser would have to match it across daylight saving changes, overrides and term time; the browser keeps expanded windows instead.

Events marked term-only skip the closed days of the household's term calendar. Those days are also written as marked `EXDATE` lines 400 days ahead, because phones cannot know the term calendar.

Do not use `time.Time.ZoneBounds`: on Windows, Go can return an end that lies before the time asked about. Zone work goes through `recur`.

### API

- `GET /api/calendar/range` returns the instances of a window of at most 62 days, redacted for the viewer. The answer's version is its ETag, so a repeat costs a `304`.
- A `PATCH` carries, for each changed field, the value it started from and the new value. The server changes only those lines; the last writer wins and conflicts are listed in the answer. Whole-object changes need `If-Match`.
- A change to a series applies to one occurrence, all, or this and following. The last one ends the series and starts a new one with a new UID, because other calendar apps read two plain series without special support.
- A typed line is parsed in the browser and again on the server. Both run the vectors in `shared/when-vectors.json`.

### Visibility

`internal/visibility` decides what any viewer sees, and every way out calls it: the API, realtime, DAV, search, push, the family page and published links. The levels are `hidden`, `busy`, `busy-place`, `titles` and `everything`. The owner of a collection sees everything; for others the first match counts: the collection's rule for the person, for the role, the owner's defaults, then the built-in default. Kids see an adult's personal and work calendars at `busy` at most. `CLASS:PRIVATE` caps at `busy`. The full table is in [api/calendars.md](api/calendars.md#visibility).

`visibility_matrix_test.go` runs every declared exit for every kind of viewer against objects with a marker in each part; a marker that leaks fails the test, and so does an exit that is not declared.

### CalDAV and CardDAV

Harbour has its own DAV server on the text layer, because it needs `sync-collection`, free-busy, `MKCALENDAR` and `PROPPATCH` without re-encoding stored objects. The contract is [api/dav.md](api/dav.md).

Phones sign in with a **device password** (`<id>.<secret>`, stored as a hash); the account password never works there, so one lost phone can be cut off alone. Cards are stored as sent and served as vCard 3 unless the client asks for 4. Apple devices show only the first address book of an account, so they get a second device password for the private book.

## Mail

### Accounts and index

`mailsrc.Source` and `Sender` are all that the rest of Harbour sees of a mail server. IMAP with SMTP, JMAP and an in-memory provider implement them, and one test suite (`mailsrc/sourcetest`) runs against each.

One worker per account signs in, syncs folders and waits on IDLE or push. Twelve months of the Inbox, Sent, Archive, Spam and Trash are indexed, other folders when a person opens them. The bodies of recent Inbox mail are fetched ahead. A folder that fails is retried alone and does not stop the account; a refused password sets the account to `reconnect`.

`mail_messages` holds envelope data, flags and a short snippet, never a body. Words of cached bodies are indexed as keyed hashes, so search finds them without readable text outside the sealed cache. Search also asks the provider and merges its hits.

A conversation is in the Inbox or under Updates. A move by hand decides first, then mute, then the first rule that matches. The built-in rule for automated mail is an ordinary rule row that can be moved or turned off, and it leaves mail that asks something of the reader in the Inbox (`attention.go`); blocking a sender also makes an ordinary rule.

Snoozed mail moves to a folder at the provider and Harbour keeps the wake time, so the thread is away in the person's other mail apps too.

### Reading

HTML mail is reduced to a safe fragment on the server (`sanitize`), wrapped in a document with a strict content security policy and shown in a sandboxed frame. The one script that runs is Harbour's own and only reports the page's height. Remote images stay blocked until the person allows the sender, then load through a signed proxy that sends no cookies or referrer. Trackers are removed and counted. `sanitize/testdata/hostile` is the corpus of hostile mail.

Sender logos come from the organisation's own DNS (BIMI) and web site. No icon service is asked and nothing is looked up for a person, so no third party learns who writes to the household.

### Findings

`extract` is pure: no database, clock, network or model. It reads the new text of a message (quotes and signatures removed) and returns events and invitations, each with the sentence it came from. A later message in a thread replaces an earlier finding. `shared/extract-vectors.json` pins its behaviour; when a rule and a vector disagree, the vector wins. Optional AI features are described in [ai.md](ai.md).

### Writing and sending

Drafts are saved sealed as a person types and copied to the provider's Drafts folder. Two people on one shared draft are merged field by field; when both changed the same field, the version saved first stays and the other is offered back.

The compose set (paragraphs, one heading, lists, quotes, links, marks, colours, sizes, pictures) is defined twice, in `sanitize/compose*.go` and `frontend/src/lib/rich*.ts`, and pinned by `shared/compose-vectors.json`.

Send writes a sealed message to `outbox` and queues a job: after ten seconds, or at the chosen time for Send later. Undo and the sender claim the row with one statement each, so whichever runs first wins. A message that was handed to a provider is never sent again: after a crash in that moment it is reported as uncertain.

Invitations (`itip`) are sent from the organizer's own mail account and answers are read from incoming mail. An answer counts only when its sender is the guest it names.

## Care

Places, rules, overrides and handoffs are native rows, because half days, alternating weeks and term time do not fit iCalendar without losing meaning. `care/engine` takes the rows and a date and returns blocks, handoffs and clashes; it reads no clock and no database. `shared/care-vectors.json` pins it.

The plan writes its drop-offs and pick-ups as weekly events in the Family calendar, so people change them where they plan the rest of the day. One event covers siblings with the same person, place and time. `plansync.go` reconciles these events with the plan after every care write and once a night, and keeps the changes people made to single days. Changes to these events are read back as that day's handoff. The Care calendar itself is a read-only projection.

An ask to a contact goes out by e-mail with two answer links. A link is 32 random bytes, stored as a hash, and works once. Opening it answers nothing until a button is pressed.

## Connectors

A connector is a row with sealed tokens; its calendars and books are ordinary collections of the owner, so visibility, DAV and search need no special cases. Remote ids and versions are kept beside the objects, never in their text. A provider implements `Collections`, `Pull`, `Push` and `Revoke`; the framework owns scheduling, retries, states and history. The contract is [api/connectors.md](api/connectors.md).

- **Sync** pulls changes since a cursor, then pushes what changed in Harbour. On a conflict the provider wins and the history says so.
- **A provider's listing never deletes a calendar.** Lists can be short or empty by mistake, so a missing calendar is marked and kept until its owner removes it, and an empty full listing is believed only after a day.
- **Live only** keeps nothing in the database: a mirror in memory answers reads, and a write goes to the provider first.
- **Sign-ins** use a device code (Microsoft), PKCE (Google) or an app password (iCloud, CalDAV). Harbour does not write attendees to a provider, so the provider never sends invitations in a person's name.

## Realtime and jobs

Realtime messages say what changed, never what it contains. Clients fetch the change, so visibility applies in one place. Messages are folded to one per 250 ms per topic.

`jobs` is a durable queue on a table: deduplication, retries with backoff, recovery after a restart, and a deadline for every type. Background work such as connector checks always leaves a worker free, so sending mail never waits behind an import.

## Sessions and accounts

PocketBase tokens are stateless and can only be ended all at once. Harbour keeps a row per sign-in and puts its id in the token (`sid`), so one browser can be signed out alone; a token whose row is gone counts as no token.

The owner is the first admin and, on a standalone server, also the PocketBase superuser. The superuser is accepted only from the home network, because it can read every person's data. With `HARBOUR_YARD_URL` and `HARBOUR_SUITE_SECRET` set, adults and their sign-in come from Yard and password sign-in is closed ([api/suite-accounts.md](api/suite-accounts.md)).

There is no password reset by e-mail: a self-hosted server has no mail server of its own to send it. The owner resets with `HARBOUR_RESET_ADMIN_PASSWORD` or through Yard.

Backups are PocketBase backups without the mail cache. They hold `secret.key`, so any admin can make one but only the owner can download, remove or schedule them. The security model is summarised in [SECURITY.md](../SECURITY.md).

## Frontend

React 19, TypeScript, Vite, TanStack Router, Zustand, Dexie and Tailwind v4 on Frameer, imported as `@frameer/...`. The shell (rail, docked pane, stage, side panel, phone header and tab bar) and the settings kit are Frameer's; Harbour fills them with its sections.

- **Sync engine** ([sync/README.md](../frontend/src/sync/README.md)). A write gets a hybrid logical clock stamp, joins an ordered queue in IndexedDB and is replayed oldest first. Network errors and an ended session pause the queue and keep every write; a permanent refusal drops the write and refetches. Queued writes are drawn onto the cached answer, so a change shows at once.
- **Loading.** A screen shows what memory or the device holds and refreshes behind it. A store never clears what it shows in order to load. Calendar windows and address books are conditional requests.
- **A device's data belongs to one person.** Signing in as someone else empties the database, and signing out empties it after asking about unsent changes. A queued write is sent only as the person who made it.
- **Mail on the device** is sealed with a non-exportable WebCrypto key, capped at 25 MB or 500 bodies, and replaced by the server's answer whenever there is one.
- **Service worker** (`src/sw`). It keeps the app shell and shows push messages; it caches no data and never handles `/api/` or `/dav/`. A new version waits for the person to press Reload.
- **Shortcuts** are rows in the keymap in `lib/shortcuts.ts`; there is one `keydown` listener.
- **Errors.** The server's own words are shown only for `409`, `412` and `422`, which are written for people; other failures get the app's sentence (`api/requestError.ts`).
- **Chunks.** Pictures, settings pages and heavy views load lazily, so the entry chunk stays small.

## Performance rules

- Hot paths (range queries, `sync-collection`, listings, counters) use `app.DB()` with bound parameters, and a query-plan test asserts index use.
- Listings never carry object text.
- DAV expansion stops at 1,000 instances per object and a multiget at 1,000 hrefs.
- Versions of computed answers come from fingerprints of their inputs (`internal/stamp`), so an unchanged answer is a `304` before anything is loaded. A new input must be added to the stamp, with a test that moves it.
- API JSON and DAV reports are compressed; static files are served from copies compressed at build time.
- A change on screen starts within 100 ms and a view from the network shows within 300 ms on the seeded household (`e2e/speed*.spec.ts`). `make bench` runs the server benchmarks.

## Testing

- `testutil.NewApp` copies a migrated template, so every Go test gets a fresh PocketBase app cheaply. Every endpoint and hook has a test.
- Matrix tests in `internal/server` check who may call what and who sees what.
- Golden files written like what iOS, macOS, DAVx⁵, Thunderbird, Outlook and Google send cover round trips; the vectors in `shared/` pin logic that exists in both Go and TypeScript; parsers and the sanitizer have fuzz tests.
- Providers are tested against in-process fakes (`connectors/fakes`, `imapfake`, `smtpfake`, `jmapfake`, `fakepush`).
- `make dav-test` runs CalDAV and CardDAV conformance and a two-way vdirsyncer sync. Playwright specs run against one fresh backend per worker.
