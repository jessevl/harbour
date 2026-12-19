# Connectors

Implemented in `backend/internal/connectors` (the framework: accounts, flows, the sync loop, copy modes, Move into Harbour, Disconnect, states) with one package per provider: `connectors/msgraph` (Microsoft), `connectors/google`, `connectors/icloud` (iCloud and any other CalDAV and CardDAV server) and `connectors/icsfeed` (ICS links), and `connectors/fakes` with a fake of each. Setting up the admin side is in [guides/CONNECT.md](../guides/CONNECT.md). Mail accounts themselves are in [mail.md](mail.md); a Microsoft connector only lends them its token.

Every endpoint needs a signed-in household member and starts with `household.Require`; kids get `403` on all of them. Errors use PocketBase's shape (`{"status", "message", "data"}`). A connector belongs to the person who connected it (`user`). Other adults see that it exists and how it is doing (Connected accounts and Storage); only its owner changes it, and an admin may also Disconnect it.

**Only calling out**. Harbour never asks a provider to call it back: Microsoft signs in with a device code, Google returns the browser to the household's own address, iCloud and other DAV servers take an app password, and ICS links are fetched. Changes are found by polling. Every outbound call goes through `netguard`; tokens, passwords and feed links are sealed with `secrets` and never logged or returned.

## Providers

| `provider` | Sign-in | Calendars | Contacts | Mail |
| --- | --- | --- | --- | --- |
| `microsoft` | Device code (`login.microsoftonline.com/common`), public client, the admin's client ID | Graph, two-way | Graph, two-way | IMAP and SMTP with XOAUTH2 through `mail` (Outlook.com, Hotmail, Microsoft 365) |
| `google` | Authorization code with PKCE, returning to `<public address>/api/connect/google/return`; the admin's web client | Calendar API v3, two-way | People API v1, two-way | Not supported |
| `icloud` | Apple Account e-mail and an app-specific password | CalDAV at `caldav.icloud.com`, two-way | CardDAV at `contacts.icloud.com`, two-way | IMAP and SMTP at `imap.mail.me.com` and `smtp.mail.me.com` with the same app password, through `mail` |
| `caldav` | User name and password at a server found by `discover` | CalDAV, two-way | CardDAV, two-way | Through `mail`, when discover found it |
| `ics` | None: a link | Read-only copy | None | None |

The scopes asked for are the least that work and nothing else:

- **Microsoft:** `offline_access User.Read Calendars.ReadWrite Contacts.ReadWrite https://outlook.office.com/IMAP.AccessAsUser.All https://outlook.office.com/SMTP.Send`. One consent covers both resources. The refresh token is redeemed for a Graph token (`https://graph.microsoft.com/.default`) and, separately, for an Outlook token (`https://outlook.office.com/.default`) that mail uses for XOAUTH2. A connector set up without mail leaves out the two Outlook scopes; without calendar or contacts it leaves out that scope.
- **Google:** `https://www.googleapis.com/auth/calendar` always, and `https://www.googleapis.com/auth/contacts` when contacts are connected. No Gmail scope and no profile scope: the account's address is read from the primary calendar's id, so even a contacts-only sign-in asks for the calendar scope.

## The connector

```json
{
  "id": "c0nn3ct0r00001a", "user": "m4r4000000000aa", "provider": "microsoft",
  "account": "mila@outlook.com", "label": "Outlook.com",
  "state": "ok", "stateWords": "", "since": "2026-11-09T08:02:00+01:00",
  "lastSyncAt": "2026-11-09T09:30:00+01:00", "lastChangeAt": "2026-11-09T08:52:00+01:00",
  "permissions": {"calendar": "write", "contacts": "write", "mail": true},
  "copyMode": "copy", "newEventsTo": "family", "familyLevel": "titles",
  "schedule": {"every": "5m", "during": "always"},
  "collections": [
    {"id": "c0l1ect10n0001b", "kind": "calendar", "name": "Calendar", "remoteName": "Calendar", "selected": true, "reachable": true, "gone": false, "count": 412},
    {"id": "c0l1ect10n0001c", "kind": "addressbook", "name": "Contacts", "remoteName": "Contacts", "selected": true, "reachable": true, "gone": false, "count": 312}
  ],
  "mailAccount": "m41l4cc0unt001a",
  "moving": null
}
```

| Field | Meaning |
| --- | --- |
| `account` | The account at the provider, as the provider names it; for `ics` the feed's host (`outlook.office365.com`), never the link |
| `label` | What the sync dot and Settings call it ("Outlook.com", "Google", "iCloud", "Work"); the owner may rename it |
| `state` | `connecting`, `ok`, `syncing`, `failing`, `revoked`, `disconnected` (States, below) |
| `stateWords` | The words for a state that needs a look ("Outlook not reachable"), else `""` |
| `permissions` | What Harbour may do: `calendar` and `contacts` are `write`, `read` or `none`; `mail` is true when a mail account uses this connector |
| `copyMode` | `copy` (Keep a copy) or `live` (None, live only) |
| `newEventsTo` | Where the owner's new events go by default in Harbour: `family` (the Family calendar) or `account` (the connector's first selected calendar) |
| `familyLevel` | What the family sees of these calendars: `busy`, `titles` or `everything`. Written as each collection's rule for `role:adult` ([calendars.md](calendars.md#visibility)); kids stay capped at busy. It belongs to this connector alone: the level picked when a calendar is connected (the last question of onboarding) is saved on the connector just made, never on the person's other connectors, and each connected calendar's level is changed in Settings › Who sees what |
| `schedule` | How often it is checked. `every`: `5m`, `15m`, `30m`, `1h`, `3h` or `1d` (`ics` only below 5 minutes never). `during`: `always`, or `workdays` (Monday to Friday, 07:00 to 19:00 in the household's zone) |
| `collections` | The provider's calendars and books as Harbour keeps them. `selected: false` ones are known but not synced and have `id` `remote:<the provider's id>`; `PATCH` takes either form. `reachable` is false for a live-only collection whose provider did not answer, and for a `gone` one. `gone: true` marks a kept collection the provider no longer lists (The provider's list, below) |
| `moving` | While Move into Harbour runs: `{"job": "<id>", "done": 214, "total": 312}` |

Connected collections are ordinary `dav_collections` of the owner, with `source` `graph`, `google`, `icloud`, `caldav` or `ics` and `connector` set. They show in the calendar, in Contacts' Only mine area and over CalDAV and CardDAV like any other of the owner's collections, at the levels set for them (visibility applies unchanged). An `ics` collection is always read-only; a `read` permission makes a connected collection read-only too.

## Admin settings

| Request | Who | Answer |
| --- | --- | --- |
| `GET /api/connectors/apps` | Adults | `{"returnUrl": "https://home.example.org/api/connect/google/return", "microsoft": {"clientId": "…", "set": true}, "google": {"clientId": "…", "set": true}}`. Secrets are never returned; `set` says one is stored |
| `PUT /api/connectors/apps` `{"microsoft"?: {"clientId"}, "google"?: {"clientId", "clientSecret"?}}` | Admins | `200` with the same shape. A client ID is a GUID for Microsoft and ends in `.apps.googleusercontent.com` for Google (`400` otherwise). The Google secret is sealed. `null` removes a provider's settings; its existing connectors keep working until their tokens fail |

`returnUrl` is built from `HARBOUR_PUBLIC_URL` (else the household's public address). Without one, Google cannot be set up: `PUT` with a Google client answers `409` "Google needs the server address: set HARBOUR_PUBLIC_URL on the server first." Microsoft and iCloud need no return address.

## Connecting

A sign-in is a **flow**: a short-lived row (`connect_flows`, 15 minutes) that holds the device code or the PKCE verifier sealed, the purpose and where to go back to. The client follows it with `GET /api/connect/flows/{id}` (or the `connect/<flowId>` realtime topic) until it is `done`, `expired`, `denied` or `failed`.

```json
{"id": "f10w000000000aa", "provider": "microsoft", "state": "pending",
 "userCode": "HK4P-7QM2", "verificationUri": "https://microsoft.com/devicelogin", "expiresAt": "2026-11-09T08:17:00+01:00",
 "connector": null, "error": ""}
```

**Purpose.** Every start takes `{"calendar": true, "contacts": "keep" | "move" | "none", "mail": true, "returnTo": "/onboarding"}`. `contacts: "move"` connects the contacts read-only and starts Move into Harbour when the sign-in is done (onboarding's "Move them into Harbour"); `mail: true` creates the mail account in the same step. Leaving all three off is `400`. The flow's `error` is empty, or a short code when the sign-in finished with a part undone or failed: `mail` (the mail account's sign-in test failed; the calendar and contacts are set up), `move` (the move could not start), `profile` (Microsoft did not give the account), `refused`, `unreadable`, `stopped` (DELETE) or `error`. `returnTo` must be a path on this server (`400` otherwise). The parts it was asked for are kept with its tokens; a mail-only sign-in asks for no calendar or contacts scope.

| Request | Answer |
| --- | --- |
| `POST /api/connect/microsoft` `{purpose}` | `201` with a pending flow carrying `userCode`, `verificationUri` and `expiresAt`. A job polls Microsoft's token endpoint at the interval it gives (5 s by default, slower after `slow_down`) until a token arrives, the code expires (15 minutes) or the person declines. `409` "Ask your admin to add Microsoft under Connectors" without a client ID |
| `POST /api/connect/google` `{purpose}` | `201` with a flow and `authorizeUrl`; the app sends the browser there. `409` without a Google client or a public address. `400` with `mail: true`: Gmail is not in this version |
| `GET /api/connect/google/return?state&code` (or `&error`) | No sign-in needed: the flow's `state` is the proof. Exchanges the code with the PKCE verifier, creates the connector and answers `303` to the flow's `returnTo` (else `/settings/connectors`) with `?flow=<id>`; the flow ends `done`, `denied` (`error=access_denied` from Google) or `failed` (`refused`: Google gave no refresh token or refused the code; `profile`: the primary calendar could not be read). A missing, used or expired state answers `303` to `/settings/connectors?error=expired`; the state works once |
| `POST /api/connect/icloud` `{"email", "appPassword", purpose}` | `201` with the connector (its fields, plus `error`: `""`, `mail` or `move`, as a flow's) when Apple accepts the password (a `PROPFIND` of the principal and the home set); `422` "Apple did not accept this app-specific password." otherwise and nothing is stored. The password must look like `xxxx-xxxx-xxxx-xxxx` (`400` otherwise). `mail: true` creates the iCloud Mail account with the same password (`auth: "password"`). Connecting again with a new password replaces the connector's password and the mail account's |
| `POST /api/connect/caldav` `{"email", "password", "server"?, "lan"?, purpose}` | Like iCloud for the servers `discover` finds from the address ([mail.md](mail.md#finding-an-addresss-settings), `dav`), or `server`, an `https` URL used for both services (`400` otherwise). `422` when `discover` finds nothing, nothing answers CalDAV or CardDAV there, or the server refuses the password. The label is the server's host name. `lan: true` (admins only, `403` otherwise) allows the CalDAV and CardDAV hosts, and the mail account's, to resolve to private addresses (`netguard`), so a server at home works; the allowance is kept with the connector's sealed tokens. `mail: true` creates a mail account from `discover`'s settings |
| `POST /api/connect/ics` `{"url", "name"?, "schedule"?, "for": "me" \| "family", "work"?: true}` | `201` with the connector after the first download (at most 30 s; a slower feed answers `202` and finishes as a job). `url` must be `https`, or `webcal` (fetched as `https`). `for: "family"` (adults only) makes a family-space collection, used for a place's closed days ([care.md](care.md#places)). A work feed (`work: true`, the default for `for: "me"`) is a private work calendar with `leaveOut` on; `work: false` makes a calendar from a link that follows the person's default visibility rules. `hue` is one of the ten hues (default `gray`); another value gives `400`. A second copy of a link (https or webcal) gives `400` on `url`. `422` when the link does not give a calendar; `413` beyond 10 MiB |
| `DELETE /api/connect/flows/{id}` | `204`; stops a pending flow |

**What a finished sign-in sets up**, in one transaction after the token arrives:

1. The connector row, with its tokens sealed (context `connectors/<id>/tokens`).
2. The provider's calendars and books as collections: the primary calendar and the default book are `selected`, the others listed but not synced; for `calendar: false` or `contacts: "none"` none of that kind.
3. With `mail: true` (iCloud: the sign-in asks "Also add my iCloud mail", ticked by default; unticked, `mail` is `false` and no mail account is made), a mail account (`auth: "xoauth2"`, `connector` set) for Microsoft, or with the app password for iCloud and `caldav`, through `mail`'s account creation ([mail.md](mail.md)).
4. The first sync as a job (`connector-sync`), and with `contacts: "move"` the Move job after it.

Signing in again to the **same account** (the same provider and `account`) reuses the connector: its tokens are replaced and its state goes back to `ok`. That is Reconnect.

## Changing a connector

| Request | Who | Answer |
| --- | --- | --- |
| `GET /api/connectors` | Adults | The caller's connectors in full, then other people's with `id`, `user`, `provider`, `label`, `state`, `stateWords` and `permissions` only |
| `GET /api/connectors/{id}` | The owner; other adults get the short form | The connector |
| `PATCH /api/connectors/{id}` `{"label"?, "permissions"?, "copyMode"?, "newEventsTo"?, "familyLevel"?, "schedule"?, "collections"?: [{"id", "selected"}]}` | The owner | `200` with the connector. Turning `calendar` or `contacts` to `none` removes that kind's collections and their copies (the provider's are untouched). `selected: false` removes one collection and its copy, a `gone` one included; `selected: true` for a `gone` one that was removed is `400`. A `copyMode` change runs as a job (Copy modes, below). `familyLevel` writes the rules and raises `ruleEpoch` |
| `POST /api/connectors/{id}/sync` | The owner | `202`: checks now (Check now). Collapses into a sync already queued |
| `POST /api/connectors/{id}/move` `{"calendar": true, "contacts": true}` | The owner | `202` with `{"job"}` (Move into Harbour, below). `409` while a move runs |
| `DELETE /api/connectors/{id}` `{"keep": true \| false}` | The owner or an admin; any adult for a family feed | `200` with `{"data": {"revoke": "at-provider" \| "forget-only" \| "not-needed"}}` (Disconnect, below) |
| `GET /api/connectors/{id}/history` | The owner | The last 50 checks, newest first: `[{"at", "result": "unchanged" \| "changed" \| "failed", "status": 304, "changes": {"added": 0, "changed": 2, "removed": 0}, "error": "", "note": ""}]` (History). `error` is a short code (`unreachable`, `revoked`, `rate-limited`, `too-large`, `not-calendar`, `too-many`, `refused`, `incomplete`, `link-broken`, `error`), never the provider's text; `note` holds the lines a check adds: a conflict, an object the provider refused, a calendar that left or came back to the provider's list, a listing believed empty |

## Copy modes

**Keep a copy** (`copy`, the default). The provider's objects are stored in `dav_objects` like any other, so the week, search, phones and the offline app have them when the provider is slow or down.

**None, live only** (`live`). Nothing of the provider's is stored. The collections are computed (`computed: "connector"`): their objects live in memory, fetched on start and on every check, and are served to the API and to CalDAV and CardDAV from there. When the provider does not answer, the collection is empty and `reachable: false`; the range answer marks it the same way ([calendars.md](calendars.md#reading-a-window)), and the week says "Mila's calendar is not reachable". Writes in Harbour go straight to the provider and answer only when it has taken them (`503` "Outlook did not answer; nothing was changed" when it does not).

Switching `copy` to `live` deletes the stored copy; switching `live` to `copy` stores the next full fetch. Both run as the `connector-mode` job.

## Syncing both ways

A `connector-sync` job runs each selected collection on the connector's schedule, and two seconds after a write in Harbour to one of its collections. Checks are background work: they never take the last free job worker, so sending mail does not wait behind them, and one check stops after 15 minutes (what it stored stays; the next goes on from there). Per collection, in order:

1. **Pull.** Ask the provider for what changed since the stored cursor (Graph `@odata.deltaLink`, Google `nextSyncToken`, a DAV `sync-token`; for `ics`, the conditional download). An expired cursor (Graph `410 syncStateNotFound`, Google `410`, DAV `valid-sync-token`) starts a full listing. Each change is mapped to iCalendar or vCard text (Mapping) and stored with `calstore` (`Via: "connector"`):
   - `X-HARBOUR-*` properties carry over from the stored version, as for a DAV write ([dav.md](dav.md#writes-put)), so a person's `for`, `car` or folder survives the provider's next change;
   - an unchanged text writes nothing (the ETag and `modseq` stay);
   - a deletion becomes a tombstone.
2. **Push.** Every object of the collection changed in Harbour since the last push (by `modseq`, skipping the ones the pull itself wrote) is sent to the provider: created, updated with the provider's version as `If-Match`, or deleted. The provider's answer gives the new remote version. An object the provider **refuses** for good (a `4xx` other than `401`, `404`, `410`, `412` and `429`: Google's `forbiddenForNonOrganizer` for an event one was invited to, a `403` on a calendar shared read-only, a `400` or `409` for an object it will not take) is set aside: the history says so with the object's href, the calendar, the status and the provider's reason code ("Google refused a change to pottery.ics in Calendar (403 forbiddenForNonOrganizer); Harbour keeps its version and sends it again when it changes"), the push mark moves past it and the other objects go on. A later change to it in Harbour sends it again; a refused delete stays deleted in Harbour. An object the provider's mapping cannot turn into its format (no status to show) is set aside the same way, with the line "could not turn pottery.ics in Calendar into its format".
3. **Conflicts.** An object changed on both sides since the last sync: the provider's version wins and is stored, and the history lists "Changed at Outlook and here; Outlook's version kept". A `412` from the provider on push means it changed in between: the next pull brings it and the push is not retried.
4. The cursor, the push mark and `lastSyncAt` are stored; `lastChangeAt` when anything changed.

**The provider's list.** The first check and every sixth (every check while a collection is `gone`) read the provider's calendars and books in full: Google's `calendarList` with `showHidden=true` over every `nextPageToken` (a calendar the person hid in Google is still listed), Graph's `/me/calendars` over every `@odata.nextLink`, DAV's home sets. New ones are listed unselected (the first time, the primary calendar and the default book are selected). A listing is never taken as proof that a connected collection was deleted, whether it left out one or came back empty: a collection it leaves out is marked `gone`, keeps its copy (events, Harbour's lines, who-sees rules, edits not yet pushed), is no longer pulled or pushed, and the history and the server log say "Google no longer lists "Family"; its copy stays in Harbour, no longer synced, until you remove it". When a later listing has it again it syncs again ("Google lists "Family" again"). Only its owner removes it, with `PATCH` `selected: false` (Settings › Connected accounts shows it as "no longer at Google; untick to remove").

**An empty listing.** A full listing (a first pull, an expired cursor, a feed) that comes back empty while Harbour holds objects of the collection would delete them all. It fails the check instead (`incomplete`) and the copy stays; only when the listings have come back empty for a day is it believed, the copy emptied and the history says since when.

**One check, many collections.** A collection that fails (too many objects, an answer Harbour cannot read, an empty listing) does not stop the others; the check counts as failed. A failure of the whole connector (refused credentials, the provider unreachable, a `429`) ends the check. The next check is always scheduled, whatever ended this one: a failure, a database error (a connector that cannot be read is tried again after five minutes), a panic in a provider (recorded as a failed check, the buoy stops bobbing) or the check's deadline.

Each object's remote id, remote version and the ETag Harbour last synced live in `connector_items`, beside the text, never in it. A collection with `permissions` `read` is pulled only; a write to it in Harbour is `403`, and over DAV as for any read-only collection.

**Limits.** Calendars are kept from 1 year back to 2 years ahead (Graph's calendar view needs a window; Google and DAV keep everything the provider gives). At most 20,000 objects per collection; more fails the sync with "Too many events to copy" and the state `failing`. Provider rate limits (`429`, `Retry-After`) pause that connector's job until then.

## Mapping

**Microsoft Graph** events become one VCALENDAR per series: the series master's `patternedRecurrence` as `RRULE` (with `EXDATE` for cancelled occurrences) and each exception as an override with its `RECURRENCE-ID`. Graph's calendar view delta says which series changed; the master and its exceptions are then read by id.

| Graph | iCalendar |
| --- | --- |
| `iCalUId` | `UID` |
| `subject`, `body` (text; HTML reduced to text) | `SUMMARY`, `DESCRIPTION` |
| `start`, `end` with `originalStartTimeZone` | `DTSTART`, `DTEND` with `TZID` (Windows names mapped to IANA through `recur`); `isAllDay` as `VALUE=DATE` |
| `location.displayName` | `LOCATION` |
| `showAs` `free`, `tentative` | `TRANSP:TRANSPARENT`, `STATUS:TENTATIVE` |
| `sensitivity` `private`, `confidential` | `CLASS` |
| `isCancelled` | `STATUS:CANCELLED` |
| `isReminderOn`, `reminderMinutesBeforeStart` | One `VALARM` |
| `categories`, `organizer`, `attendees` | `CATEGORIES`, `ORGANIZER`, `ATTENDEE` with `PARTSTAT` |
| Anything else that is set (`onlineMeeting`, `importance`, `showAs` `oof` and `workingElsewhere`, an HTML `body`) | `X-HARBOUR-GRAPH;X-FIELD=<name>:<json>`, written back unchanged on push |

Graph contacts map `displayName`, `givenName`, `surname`, `emailAddresses`, `mobilePhone`, `homePhones`, `businessPhones`, `homeAddress`, `businessAddress`, `birthday`, `companyName`, `jobTitle` and `personalNotes` to vCard 4.0 (`FN`, `N`, `EMAIL`, `TEL;TYPE=cell|home|work`, `ADR`, `BDAY`, `ORG`, `TITLE`, `NOTE`); the rest goes to `X-HARBOUR-GRAPH`.

**Writes to Graph.** A change made in Harbour is sent with `If-Match` (the master's ETag; a `412` is left for the next pull). Times go back in the zone they carry (`TZID`, IANA names), an all-day event as midnight to midnight. A series is sent only what changed: Graph drops a series' exceptions when its start or recurrence is written, so an unchanged recurrence and start are left out. An override is written to the instance it replaces (found through `/instances` by its original start) and an `EXDATE` deletes that instance. Attendees and the organizer are never written, so editing in Harbour sends no invitation; `onlineMeeting` is read-only and stays in `X-HARBOUR-GRAPH`. A recurrence Graph has no pattern for (hourly, several month days, week numbers) is created as a single event and an edit of such a series stays in Harbour. A series' remote version is `<master ETag>#<hash of its exceptions and cancelled dates>`. A contact has no UID at Outlook: its card's UID is `urn:graph:<id>`, and a card made in Harbour keeps its own UID when it comes back.

**Google** events keep their `recurrence` lines as they are (they are RFC 5545 already). Instances with a `recurringEventId` become overrides of their master by `originalStartTime`. `iCalUID` is the `UID`; `transparency`, `visibility`, `status`, `reminders.overrides` and `attendees` map as above; `conferenceData`, `colorId`, `hangoutLink` and `reminders.useDefault` go to `X-HARBOUR-GOOGLE`. People map `names`, `emailAddresses`, `phoneNumbers`, `addresses`, `birthdays`, `organizations` and `biographies` to vCard 4.0; `resourceName` is the remote id and `etag` the version.

**iCloud and CalDAV** objects are stored as the server sent them and sent back as Harbour stores them: no mapping, the text is the truth on both sides. Harbour uses its own small DAV client (`connectors/icloud/davclient`, on `dav/davxml`) because go-webdav's client re-encodes objects through go-ical. Only calendars whose `supported-calendar-component-set` has `VEVENT` are offered (iCloud's Reminders lists hold tasks only and are not). A calendar that holds events and tasks is offered for its events: its tasks are skipped on pull and never pushed or deleted. The remote id of an object is its path on the server and its version its ETag. Changes are found with `sync-collection` (RFC 6578) and read with `calendar-multiget` or `addressbook-multiget` in batches of 100; a sync token the server no longer knows lists the collection in full. A server without `sync-collection` is read through its `getctag` (unchanged means nothing to do) and a listing of ETags compared with the ones seen last time; one with no ctag either lists the ETags at every check. A write is `PUT` with `If-Match` (an update) or `If-None-Match: *` (a new object, named by a random id), a delete is `DELETE` with `If-Match`, a `412` is left for the next pull, and an answer without an ETag is followed by a `PROPFIND` for it. The home sets of iCloud move to a `pNN` host and are followed from the principal.

**Google calendar events** are one object per series, named by the master's id; its version is `<master etag>#<hash of the instances' etags>`. A change to an instance (a moved or cancelled one, a separate event with `recurringEventId`) reads the whole series again through `events.list?iCalUID=`. A new event is written with `events.import`, which keeps Harbour's UID. A write sends only the fields that differ from what Google holds (and the recurrence only when it differs, because Google drops a series' changed instances when it is written), with `If-Match` and `sendUpdates=none`; attendees and the organizer are never written. An override is written to its instance (`<master id>_<start in UTC>`) and an `EXDATE` that Google does not have deletes that instance. A series Google holds at another version than Harbour last saw is not written: the next pull brings it. `reminders` that are not plain pop-ups, `colorId`, `conferenceData`, `hangoutLink`, guest settings and attachments are kept in `X-HARBOUR-GOOGLE`.

**Google contacts** are the account's connections (`people/me/connections`, `requestSyncToken`, pages of 500); a deleted contact arrives with `metadata.deleted` and an expired sync token (`400 EXPIRED_SYNC_TOKEN`) lists in full. A write is `createContact`, `updateContact` with the person's `etag` and every mapped field (empty when the card lacks it, so a removed number is removed) or `deleteContact`; an `etag` Google no longer knows (`400 FAILED_PRECONDITION`) is left for the next pull. Fields the mapping does not own (`urls`, `relations`, `events`, `imClients`, `userDefined` and the like) are kept in `X-HARBOUR-GOOGLE` and sent back unchanged.

**ICS feeds** are split by `UID`: each UID's components (master and overrides, with the `VTIMEZONE`s they use) become one object named `<sha256(uid)[:32]>.ics`. A UID gone from the feed is deleted.

## The work ICS feed

A feed is a connector with `provider: "ics"` and one read-only collection. Its link is a secret (anyone holding it reads the calendar), so it is sealed like a token and shown only as `outlook.office365.com/owa/calendar/••••••/calendar.ics` (the host and the last path segment).

| Request | Who | Answer |
| --- | --- | --- |
| `GET /api/connectors/{id}` | The owner | Adds `"feed": {"display", "every", "during", "suggestedEvery": "1h" \| null, "lastCheckedAt", "lastChangedAt", "details": "all" \| "busy", "lastStatus": 304}` |
| `PATCH /api/connectors/{id}` `{"url"?, "schedule"?, "label"?}` | The owner | `url` replaces the link (Replace) and fetches it at once; `label` renames the connector and the feed's calendar |

The short form other adults get also carries `"for"` for a feed, so a family feed is listed for every adult. The origin line of a feed that is not a work calendar reads "<name> · from a link · read-only" (`calendar/origin.go`).

- **Conditional requests.** Each check sends `If-None-Match` with the stored `ETag` and `If-Modified-Since` with the stored `Last-Modified`. A `304` writes nothing, raises nothing and costs no download: only `lastCheckedAt` and the history change. A `200` whose body hashes to the stored hash writes nothing either (feeds without validators).
- **The suggestion.** `X-PUBLISHED-TTL` or `REFRESH-INTERVAL` in the feed becomes `suggestedEvery`, rounded to the nearest choice. The person's choice wins.
- **Details.** `details` is `busy` when every event's summary is the same ("Busy", "Bezet"): Office 365 was published with free/busy only. The app then says "published with free/busy only".
- **Only during.** `workdays` skips checks on Saturday and Sunday and outside 07:00 to 19:00; the first check of a work day runs at 07:00.
- **Office 365 republishes slowly.** The page says so; Harbour cannot speed it up.
- **A feed must be whole.** A body that ends before `END:VCALENDAR` (cut off mid-download, or mid-write at the publisher) fails the check (`incomplete`) and removes nothing; what follows the first `END:VCALENDAR` is not read. An empty calendar where there were events is believed only after a day (An empty listing, above), so the term calendar's term-only events are not rewritten twice by a publisher's hiccup.
- **A link that stops working.** `401`, `403`, `404` and `410` (a bot check, a redeploy, a link that was replaced) are failed checks (`link-broken`), never a sign-in: the feed keeps its events and is checked on its schedule with backoff, is `failing` after three ("Work not reachable"), and after a day of it the words read "Work link no longer works"; Replace mends it. A feed is never `revoked` (a link has no sign-in to renew; links holding a password are refused), and one an older version marked `revoked` is checked again. Check now always checks a feed.

## Move into Harbour

`POST /api/connectors/{id}/move` copies the connector's calendars and contacts into Harbour once, and from then on they are kept here:

1. The `connector-move` job makes a new local calendar per selected connected calendar (same name and hue, the owner's), and copies each object with a new href, keeping its text, `UID` and `X-HARBOUR-*` lines. Contacts are copied into the owner's Only mine book, not filed.
2. It reports progress through the job (`GET /api/jobs/{id}`, `done` and `total`) and on the connector (`moving`): "Moving 214 of 312".
3. When every object is copied, the connector's permission for each moved kind becomes `none` and its collections of that kind are removed. Visibility rules of a moved calendar are copied to the new one.
4. **The provider is never written to** during a move. Its copy stays as it was; the fake records every request, and the move test asserts no write reached it.

A failed move leaves what was copied and keeps the connector as it was; running it again skips objects whose `UID` is already in the target collection. A connector whose permissions are all `none` and that has no mail account is removed when the move ends.

## Disconnect

`DELETE /api/connectors/{id}` with `{"keep": false}`:

1. Revokes the token at the provider where that is possible: Google's revoke endpoint. Microsoft has none for this kind of app, and iCloud's app password is revoked by the person at Apple; both are only forgotten here, and the answer's `data.revoke` says `"at-provider"`, `"forget-only"` or `"not-needed"` so the app can say where to finish ("Remove Harbour at account.microsoft.com").
2. Deletes the connector's collections and their copies (or forgets the live mirror), its items and cursors, and its sealed tokens.
3. Disconnects its mail account (`mail` marks it `disconnected`; [mail.md](mail.md)).

With `{"keep": true}` the copies stay as local collections, as after a move, and only the link to the provider ends. Disconnect is always available, whatever the state.

## States and the sync dot

| `state` | When | Dot and words |
| --- | --- | --- |
| `connecting` | Between the sign-in and the first finished sync | Breathing |
| `ok` | The last check worked | Faint |
| `syncing` | A check runs | Breathing |
| `failing` | Three checks in a row failed for reasons that can pass (network, `5xx`, timeouts, `429` beyond an hour, an incomplete answer, a feed's link answering `401` to `410`), or one failed more than 30 minutes ago and none has worked since | Coral: "Outlook not reachable"; for a feed whose link has refused for a day, "Work link no longer works" |
| `revoked` | The provider refused the token or password (`invalid_grant`, `401` on refresh, Apple's `401`), or the admin removed the client ID. Never an ICS feed | Coral: "Outlook needs you to sign in again", with Reconnect in Settings |
| `disconnected` | After Disconnect; the row is gone right after the answer, so clients only see it on the realtime message | — |

A `revoked` connector stops checking until it is reconnected; a `failing` one keeps its schedule with backoff (at most every 30 minutes). Mail accounts that use the connector follow it: a mail account of a `revoked` Microsoft connector is `reconnect` ([mail.md](mail.md#accounts)), and Reconnect on either fixes both.

`GET /api/sources/status` gives what the sync dot shows for the caller: `{"sources": [{"id", "kind": "connector" | "mail", "label", "state", "words", "since", "action": "reconnect" | "open" | null}]}`, the caller's own connectors and mail accounts, and for adults the family-space feeds (a school's closed days). Words come from the server, so every screen says the same. The rail's buoy, the phone's tools pill and the status lines read it through `syncStore.errors`.

## Realtime

| Topic | Payload | Delivered to |
| --- | --- | --- |
| `connectors` | `{"id", "state", "stateWords", "lastSyncAt", "moving"}` | The owner; adults get `{"id", "state", "stateWords"}` |
| `sources` | `{"changed": true}` | Each person whose `GET /api/sources/status` changed |
| `connect/<flowId>` | The flow | The person who started it |
| `calendar/<collectionId>`, `contacts/<collectionId>` | As in [calendars.md](calendars.md#realtime) | As there: a pull is an ordinary write |

## Visibility

Connectors add no new way out for calendar or contact data: connected collections leave through the existing exits (range, objects, search, preview, realtime, CalDAV, CardDAV), each already passing through `visibility`. The matrix test gains rows for a connected calendar at `titles` for adults (the default), for the work feed at Mila `busy-place`, Kids `busy`, the family page `busy` and the sitter page `hidden`, and for a live-only collection (served from memory through the same redaction). Connector endpoints carry no event or card data: counts and names only.

## Fakes

Every provider has a fake in `connectors/fakes`, used by the tests and by `HARBOUR_FAKE=1`; real accounts are used only by the nightly job for Google and iCloud when their secrets exist, and never for Microsoft (checked by hand). In fake mode the connectors' HTTP client routes the providers' real host names to the fakes inside the process, so nothing leaves the machine and `netguard` keeps its rules for every other host.

| Fake | Behaves like | Controls for tests |
| --- | --- | --- |
| Microsoft (`login.microsoftonline.com`, `graph.microsoft.com`) | Device code (`authorization_pending` twice, then a token; `slow_down` on request; `expired_token`, `authorization_declined`), refresh tokens per resource, calendars, calendar view delta with two pages and a `deltaLink`, events by id with exceptions, contacts delta, writes with `@odata.etag` and `412` on a stale one, `410 syncStateNotFound`, `429` with `Retry-After` | `Approve`, `Decline`, `Revoke` (refresh gives `invalid_grant`), `Down` (connections refused), `Change` (a remote edit), `CalendarPage` (the calendar list in pages with `@odata.nextLink`), `Writes()` (every write it received) |
| Google (`accounts.google.com`, `oauth2.googleapis.com`, `www.googleapis.com`, `people.googleapis.com`) | Authorization with PKCE (a wrong verifier is `invalid_grant`), refresh, revoke, calendar list, events with `syncToken` and pages, `410` for an expired token, writes with `If-Match` and `412`; People connections with `syncToken`, an expired token as `400 EXPIRED_SYNC_TOKEN`, `etag` checks | `Deny`, `RevokeAll`, `ExpireAccessTokens`, `Down`, `ChangeEvent`, `AddEvent`, `DeleteEvent`, `ChangeContact`, `DeleteContact`, `ExpireCalendarSyncTokens`, `ExpirePeopleSyncTokens`, `AddCalendar` (hidden ones listed only with `showHidden`), `RemoveCalendar`, `RefuseWrites` (`403 forbiddenForNonOrganizer`), `Writes()`, `Requests()`, `RevokeCalls()`; a series with a moved and a cancelled instance, three contacts, pages of three (the calendar list too) |
| iCloud and CalDAV (`caldav.icloud.com`, `contacts.icloud.com`, `p42-caldav.icloud.com`, `p42-contacts.icloud.com`; `dav.fake.harbour.test` for any other server) | Basic auth with an app password, principal and home discovery that moves to a `p42-` host as Apple does, a Home and a Work calendar, a Reminders list (tasks only), a calendar that mixes events and tasks and an address book; `sync-collection` with tokens that expire, `getctag`, multigets, `PUT` and `DELETE` with ETags and `412`, `/.well-known/caldav` and `carddav` redirects | `Password(p)`, `Revoke`, `Restore`, `Down`, `NoSyncCollection`, `NoCTag`, `NoPutETag`, `ExpireSyncTokens`, `RefuseWrites` (`403` for one object), `Set`, `Remove`, `Object`, `Writes()`, `Requests()` |
| ICS (`outlook.office365.com/owa/calendar/…`, `calendar.google.com/calendar/ical/…`, `*.fake.harbour.test`) | Serves a feed with `ETag` and `Last-Modified`, answers `304` to matching validators, can drop its validators, can serve `X-PUBLISHED-TTL` | `Set(text)`, `NoValidators`, `Status` (answer `401` to `410`), `Requests()` and `NotModified()` counts |

In fake mode (`make dev`, e2e) the Microsoft device code is approved on the third poll, Google's consent page (`GET /api/fake/google/authorize`, in place of accounts.google.com, which the browser cannot reach) answers at once with a code, iCloud accepts any password shaped `xxxx-xxxx-xxxx-xxxx`, and Jelle's Work calendar is a feed on the fake ([household.md](household.md#the-fake-household)). `POST /api/fake/connectors/{provider}/{action}` (`approve`, `decline`, `revoke`, `down`, `up`, `change` for `microsoft` and `google`; `down`, `up`, `revoke`, `restore`, `change` for `icloud` and `caldav`; `down` and `up` for `ics`) exists only with `HARBOUR_FAKE=1`, for the e2e suite and for trying the buoy by hand.

## Errors

| Status | When |
| --- | --- |
| `400` | Invalid fields (`data.fields`), a purpose with nothing in it, a link that is not `https` or `webcal`, a malformed client ID or app password |
| `403` | Not the owner (or an admin, for Disconnect); kids; a write to a `read` connected collection |
| `404` | No such connector or flow, or another person's in full form |
| `409` | No client ID or public address for that provider; a move already running |
| `413` | A feed over 10 MiB |
| `422` | The provider refused the password, the link is not a calendar, discover found no CalDAV or CardDAV |
| `503` | A live-only write the provider did not take |
