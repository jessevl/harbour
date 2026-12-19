# CalDAV and CardDAV

Implemented in `backend/internal/dav`, over `calstore` (storage, ETags, sync tokens), `recur` (expansion), `visibility` (what each viewer sees) and `devices` (sign-in). Setting up phones is in `docs/guides/PHONES.md`; device passwords are in [devices.md](devices.md).

Harbour speaks CalDAV (RFC 4791), CardDAV (RFC 6352), WebDAV sync (RFC 6578) and well-known discovery (RFC 6764) to iOS and macOS, DAVx⁵ and Thunderbird. The XML layer is Harbour's own: go-webdav v0.7.0's server handlers have no `sync-collection`, `free-busy-query`, `MKCALENDAR` or `PROPPATCH`. They also report every collection as writable, and they re-encode stored objects through go-ical's encoder, which sorts properties and refuses objects without `DTSTAMP`. Harbour still uses go-webdav's `caldav` and `carddav` clients in the conformance tests, and for iCloud.

## Addresses

| Path | What it is |
| --- | --- |
| `/.well-known/caldav`, `/.well-known/carddav` | Any method answers `301` to `/dav/`. No credentials are needed. |
| `PROPFIND /` | Answered as `/dav/`, for clients given only the host name. Other methods on `/` are the app. |
| `/dav/` | The root. It gives `current-user-principal` and nothing else. |
| `/dav/principals/<user>/` | The signed-in user's principal. |
| `/dav/calendars/<user>/` | Their calendar home. |
| `/dav/calendars/<user>/<collection>/` | A calendar. |
| `/dav/calendars/<user>/<collection>/<name>` | An event (`.ics`). |
| `/dav/addressbooks/<user>/` | Their address book home. |
| `/dav/addressbooks/<user>/<book>/` | An address book. |
| `/dav/addressbooks/<user>/<book>/<name>` | A card or a home (`.vcf`). |

- **`<user>`** is the user's record id, which never changes.
- **Other people's paths:** a principal, home or collection path with another user's id answers `404`. So does any path the viewer may not see, so ids cannot be probed.
- **Object names** are the client's choice on `PUT`: 1 to 255 bytes after percent-decoding, with no `/` and no control characters. Objects that Harbour creates are named `<uid>.ics` or `<uid>.vcf`, and Harbour's UIDs are lowercase UUIDs.

### Collections in a calendar home

| Segment | Collection | Component | Who may write | Notes |
| --- | --- | --- | --- | --- |
| `personal` | The user's own calendar | VEVENT | The owner | Made with the user |
| `<slug>` | Further calendars of the user's own | VEVENT | The owner | Made in Settings or with `MKCALENDAR` |
| `family` | The Family calendar | VEVENT | Adults | The same collection in every member's home |
| `meals` | Dinners | VEVENT | Nobody | Computed from the `meals` rows (one timed event at the household's dinner time, transparent) |
| `birthdays` | Birthdays | VEVENT | Nobody | Computed from the `BDAY` of the cards the viewer can read (a yearly all-day event, transparent) |
| `public-holidays` | Public holidays | VEVENT | Nobody | Computed from the household's country by rule (an all-day transparent event per day, last year to two years ahead; [calendars.md](calendars.md#public-holidays)) |
| `_<owner>_<slug>` | Another person's calendar | VEVENT | Nobody | Redacted to the viewer's level; absent when Hidden |

Harbour serves events (VEVENT) and contacts (VCARD) only. It has no task lists: `supported-calendar-component-set` of every calendar is VEVENT alone. Tasks and chores live in Drift. A `PUT` of an object with a VTODO into a calendar is refused like any other component the collection does not support: `403` with `C:supported-calendar-component`. `MKCALENDAR` and extended `MKCOL` for a VTODO calendar are refused the same way.

`care` is the Care calendar (computed, read-only: see "The Care calendar" in [care.md](care.md)); `work` is an ICS feed, the owner only, read-only. Slugs match `^[a-z][a-z0-9-]{0,39}$`; an underscore never appears in a slug, so shared names cannot collide with them.

### Address books in an address book home

| Segment | Book | Who may write | Who sees it |
| --- | --- | --- | --- |
| `family-book` | The Family book | Adults | Every adult and kid; kids read-only |
| `contacts` | Only mine | The owner | Adults, each their own |

The Family book is always listed first. iOS and macOS show one address book per account. A device password can therefore be scoped to one book ([devices.md](devices.md#address-books-on-apple-devices)); the address book home then lists only that book.

Folders (Our household, Relatives and the others) are not collections. They are Harbour's own sorting, kept beside each card, and phones see one flat book ([contacts.md](contacts.md#folders)).

## Sign-in

- **Credentials:** HTTP Basic with the account's e-mail address (case-insensitive) or user id, and a **device password** (`<id>.<secret>`, [devices.md](devices.md)). The account password is never accepted here, even when it is right.
- **Failures:** missing or wrong credentials, a revoked device and a device of a removed person all answer `401` with `WWW-Authenticate: Basic realm="Harbour", charset="UTF-8"`. A revoked device fails on its next request.
- **No credentials needed:** `OPTIONS` and the well-known redirects.
- **Device bookkeeping:** a successful request updates the device's `lastSeenAt` at most once a minute. It also records the client family (`ios`, `macos`, `davx5`, `thunderbird`, `other`), read from `User-Agent`.

## Rate limits

| Limit | Value | Answer |
| --- | --- | --- |
| Requests per device password | `HARBOUR_DAV_RATE` a second (default 200), a bucket of four seconds | `429` with `Retry-After` |
| Failed sign-ins per client address and user name | 20 a minute; only credentials that were sent and refused count, and that user name is held from that address for the rest of the minute even with the right password. The name is compared without case, as sign-in does. Other people behind the same address (home NAT, a proxy) are not held | `429` with `Retry-After` |
| Failed sign-ins per client address | 100 a minute, whatever the user names; the address is then held for every request, with or without credentials | `429` with `Retry-After` |
| Size of an object | 1 MiB (`max-resource-size`) | `403` with `max-resource-size` |
| Size of a request body (`REPORT`, `PROPFIND`, `PROPPATCH`) | 1 MiB | `413` |
| Hrefs in one multiget | 1,000 | `403` with `D:number-of-matches-within-limits` |
| Results in one `sync-collection` page | `nresults` up to 1,000; 500 when unset | A truncated page (below) |
| Instances expanded per object in one request | 1,000 | Expansion stops; the response is still `207` |

Both limiters live in memory and are kept in `rate_limits` across restarts (buckets `dav-tokens` and `dav-failures`).

## Methods

| Method | Where | Behaviour |
| --- | --- | --- |
| `OPTIONS` | Everywhere | `DAV: 1, 3, calendar-access, addressbook, extended-mkcol`, and `Allow` for the resource |
| `PROPFIND` | Everywhere | `Depth: 0` or `1`. A missing `Depth` is read as `1`. `infinity` answers `403` with `D:propfind-finite-depth` |
| `PROPPATCH` | Collections | Stored per viewer (below). Protected properties answer `403`, and the rest of the request then answers `424` |
| `REPORT` | Collections, principals | Below |
| `GET`, `HEAD` | Objects | The object as the viewer may see it, with `ETag` and `Last-Modified`. Collections answer `405` |
| `PUT` | Objects | Writes, below |
| `DELETE` | Objects; the user's own calendars other than `personal` | An object becomes a tombstone; an event is also kept 30 days in Recently deleted, from where the app restores it ([calendars.md](calendars.md#recently-deleted)). A deleted calendar goes with its objects |
| `MKCALENDAR`, extended `MKCOL` | The user's calendar home | A new local VEVENT calendar. The last segment becomes its slug when valid; otherwise `403` with `C:calendar-collection-location-ok`. A name that already exists in the home, including `family`, `meals`, `birthdays`, `care` and `public-holidays`, answers `405`; a reserved name that does not exist yet (`work`) answers `403` like an invalid one. A calendar for VTODO answers `403` with `C:supported-calendar-component`. An address book answers `403`, because the two books are fixed |
| `MOVE` | Objects | To a collection of the same component that the viewer may write, in the same home. The source gets a tombstone and the destination a new object with the same UID. `Overwrite: F` onto an existing name answers `412` |
| `COPY`, `LOCK`, `UNLOCK` | | `405` |

`PROPPATCH` never changes the shared collection. A `displayname`, `calendar-color`, `calendar-order` or `calendar-description` set from a phone is kept for that viewer only (`dav_collection_prefs`), so a kid's iPhone recolouring Family changes nothing for anyone else. Unknown dead properties are kept the same way, up to 4 KiB per collection and viewer (`507` beyond). Read-only and computed collections take per-viewer properties too. Names and hues for everyone are set in the app ([calendars.md](calendars.md#collections)).

## Properties

| Resource | Properties |
| --- | --- |
| Root `/dav/` | `D:current-user-principal`, `D:resourcetype` (collection) |
| Principal | `D:displayname` (the person's name), `D:resourcetype` (principal), `D:principal-URL`, `D:current-user-principal`, `D:principal-collection-set` (`/dav/principals/`), `C:calendar-home-set`, `CR:addressbook-home-set`, `C:calendar-user-address-set` (`mailto:<email>`), `CS:email-address-set` |
| Home | `D:resourcetype` (collection), `D:displayname`, `D:owner`, `D:current-user-principal`, `D:current-user-privilege-set` (read, plus bind and unbind on a calendar home) |
| Calendar | `D:resourcetype` (collection, calendar), `D:displayname`, `D:owner`, `D:current-user-privilege-set`, `D:supported-report-set`, `D:sync-token`, `CS:getctag` (the same string), `C:supported-calendar-component-set`, `C:supported-calendar-data` (`text/calendar` 2.0), `C:calendar-description`, `C:calendar-timezone` (the household's zone as a VTIMEZONE), `C:max-resource-size`, `C:schedule-calendar-transp` (transparent for the computed collections), `A:calendar-color` (the hue as `#RRGGBBFF`), `A:calendar-order` |
| Address book | `D:resourcetype` (collection, addressbook), `D:displayname`, `D:owner`, `D:current-user-privilege-set`, `D:supported-report-set`, `D:sync-token`, `CS:getctag`, `CR:supported-address-data` (`text/vcard` 3.0 and 4.0), `CR:addressbook-description`, `CR:max-resource-size` |
| Object | `D:getetag`, `D:getcontenttype` (`text/calendar; charset=utf-8; component=VEVENT`, or `text/vcard; charset=utf-8`), `D:getcontentlength`, `D:getlastmodified`, `D:resourcetype` (empty) |

Namespaces: `D` is `DAV:`, `C` is `urn:ietf:params:xml:ns:caldav`, `CR` is `urn:ietf:params:xml:ns:carddav`, `CS` is `http://calendarserver.org/ns/`, and `A` is `http://apple.com/ns/ical/`. Unknown properties answer `404` in their own `propstat`.

**Privileges.** `D:current-user-privilege-set` is the truth about writing:

- a collection the viewer may write: `read`, `write`, `write-content`, `write-properties`, `bind`, `unbind`;
- a read-only collection: `read`, plus `write-properties`, because per-viewer `PROPPATCH` works everywhere.

Clients that honour it (iOS, DAVx⁵, Thunderbird) then show read-only calendars as read-only.

**Default reminder.** A calendar offers `C:default-alarm-vevent-datetime` and `C:default-alarm-vevent-date`, the VALARM (iCalendar text, `ACTION:DISPLAY`, `TRIGGER` a duration from the start) a client adds to a new event with a time and to a new all-day event; empty text says there is none. They are not part of `allprop`; a client asks for them by name. They are the calendar's own, not per viewer: a `PROPPATCH` from the owner (an adult, for the Family calendar) sets or removes them, and the web app applies the same values to new events ([calendars.md](calendars.md#creating-an-event)). Anyone else, a trigger counted from the end or at an absolute time, or text that is not one VALARM answers `403`, and the request changes nothing. Phones that do not read the property keep their own default alert, and a vdirsyncer sync carries only events, so neither is affected.

**Hue colours.** `calendar-color` is the hue's stroke colour from Frameer's tokens, never coral. A colour that a phone sets with `PROPPATCH` is kept for that viewer only.

## Reports

| Report | On | What is supported |
| --- | --- | --- |
| `C:calendar-query` | A calendar | `comp-filter` on VCALENDAR, then VEVENT, with `time-range` (recurring objects are matched through `recur`, overrides and term time included). `prop-filter` with `text-match` (`i;ascii-casemap` or `i;unicode-casemap`, contains or equals, negation) or `is-not-defined`. `param-filter`. `calendar-data` returns the whole object. `C:expand` returns the instances in the range as separate VEVENTs in UTC, without RRULE, at most 1,000 per object. All-day instances keep `VALUE=DATE` instead of being moved to UTC. `limit-recurrence-set` and partial `comp`/`prop` selections are read as "the whole object" |
| `C:calendar-multiget` | A calendar | Up to 1,000 hrefs. An unknown or invisible href gets its own `404` response |
| `C:free-busy-query` | A calendar | A `text/calendar` VFREEBUSY for the range, `200`. Objects at Busy or above count. Transparent and cancelled instances are left out, and tentative ones are `BUSY-TENTATIVE` |
| `D:sync-collection` | A calendar or an address book | Below |
| `CR:addressbook-query` | An address book | `prop-filter` on any property (FN, N, NICKNAME, EMAIL, TEL, ORG, UID, CATEGORIES, X-…) with `text-match` (equals, contains, starts-with, ends-with, negation, the two collations), `is-not-defined`, `param-filter`, `test="anyof"` or `"allof"`, and `limit`/`nresults`. `address-data` returns the whole card in the negotiated version |
| `CR:addressbook-multiget` | An address book | Up to 1,000 hrefs |
| `D:expand-property` | A principal | Answered with each requested property as `404`, because Harbour has no delegation (iOS asks for proxies this way) |
| `D:principal-property-search`, `D:principal-search-property-set` | `/dav/principals/` | An empty answer |

Any other report answers `403` with `D:supported-report`.

## Sync tokens and ETags

Every write to a local collection takes the next number of that collection's `modseq` and gives it to the object, in one transaction with the write. A deleted object keeps its row as a **tombstone** (`deletedAt` set, text emptied) with the new `modseq`.

**The token** is a URI:

- local collections: `urn:harbour:sync:<collectionId>:<modseq>.<ruleEpoch>`;
- computed collections: `urn:harbour:sync:<collectionId>:c.<version>`.

`ruleEpoch` grows whenever something changes what viewers may see of the collection: a visibility rule, the leave-out setting, a person's role. An old token then fails, and clients resync everything they hold under the new levels. The token is also the collection's `CS:getctag`.

**`sync-collection`** (`sync-level` 1 only; `infinite` answers `403` with `D:sync-traversal-supported`):

- **No token:** every live object the viewer may see.
- **A valid token:** every object with a `modseq` above it. Objects that are live and visible to the viewer answer `200` with the properties asked for (usually `getetag`, sometimes `calendar-data`). Tombstones, and objects the viewer may no longer see, answer `404`. A viewer may get a `404` for an object they never had; clients ignore it.
- **Paging:** changes come in `modseq` order. When there are more than the page size, the page ends with a `507` response for the collection itself, and its token points at the last object sent. The client asks again with that token (RFC 6578 §3.6).
- **An invalid token** answers `403` with `D:valid-sync-token`. A token is invalid when it is malformed, belongs to another collection, is older than the collection's `purgedModseq`, carries another `ruleEpoch`, or, for a computed collection, is not the current version. Clients then do a full resync.

**Tombstones** are purged after 90 days by the daily `dav-purge` job, except the deletes a connector has not yet sent to its provider (a connected collection's object that still has its `connector_items` row): those stay until the push takes them, however long the connector is failing, so the provider's copy is never brought back by the next pull. The job raises `purgedModseq` to the highest number it removed, so a phone that was away longer resyncs in full.

**Computed collections** keep no rows. Their version is a hash of their inputs:

- `meals`: the newest `updated` and the row count of `meals`, and the dinner time;
- `birthdays`: the `modseq` of every book the viewer reads, and the rule epoch.
- `holidays`: the household's country, the years held (so the token changes on 1 January), the zone and a fingerprint of the rules (so a release with changed rules changes it).
- `care`: a hash of the care inputs of the window (rules, overrides, closures, handoffs, marks, away days, asks, places, the term calendar), the viewer, and today's date, so the token also changes once a day (the window runs from 14 days back to 120 ahead of today);

Any other token fails as above, and the client lists the collection with `PROPFIND Depth: 1`. Their ETags are stable hashes of each object's inputs, so only what changed is fetched again.

**ETags:**

| Object | ETag |
| --- | --- |
| Local, seen at Everything | `"<SHA-256 hex of the stored bytes>"` |
| Local, seen redacted | `"r<first 32 hex of SHA-256(stored ETag, level, redaction version)>"` |
| Computed | `"c<first 32 hex of SHA-256(inputs)>"` |
| A card served in the other vCard version | The stored card's ETag |

- **When an ETag changes:** on every write and only then, since an unchanged `PUT` writes nothing. `PROPPATCH` never changes an object's ETag.
- **Redaction version:** the constant `visibility.RedactionVersion`. It is raised whenever the redaction rules change, so redacted copies are fetched again.

## Writes (`PUT`)

1. **Checks before parsing:**
   - a collection the viewer may not write: `403` with `D:need-privileges`;
   - over 1 MiB: `403` with `C:max-resource-size` (or `CR:max-resource-size`);
   - another media type: `403` with `C:supported-calendar-data` (or `CR:supported-address-data`).
2. **Conditions:** an `If-Match` that does not match answers `412`. So does `If-None-Match: *` when the name exists.
3. **Parsing.** The text must parse as one VCALENDAR or one VCARD (`403` with `C:valid-calendar-data` or `CR:valid-address-data`). A UTF-8 byte-order mark is dropped.
   - **Calendars:**
     - no `METHOD`;
     - one component type, and it must be the collection's (`C:supported-calendar-component`);
     - one UID across all components;
     - overrides (`RECURRENCE-ID`) carry the master's UID (`C:valid-calendar-object-resource`).
   - **Cards:** version 3.0 or 4.0, with a UID (`CR:supported-address-data`, `CR:valid-address-data`).
   - **The UID:** used by another name in the same collection, it answers `403` with `C:no-uid-conflict` (or `CR:no-uid-conflict`) holding the other href. A changed UID under an existing name answers `403` with `C:valid-calendar-object-resource`, because a UID never changes.
   - **`DTSTAMP`** is not required.
4. **Keeping the text.** The text is kept as sent, with line endings normalised to CRLF. There are two exceptions:
   - **Harbour's properties are sticky.** For each component (the master, and each override by its `RECURRENCE-ID`), every `X-HARBOUR-*` line of the previous version that the new text lacks is carried over. No phone edits Harbour's properties, so a missing one means a client dropped what it did not know. Harbour's own API is the only way to change or remove them.
   - **Term time.** A term-only event gets its `EXDATE;X-HARBOUR-AUTO=TERM` lines rewritten (see [calendars.md](calendars.md#term-time)).
5. **Saving.** The index is rebuilt from the stored text, the ETag is set, the collection's `modseq` goes up by one, and realtime is told (`calendar/<id>` or `contacts/<id>`).
6. **The answer:** `201` for a new name, `204` for a replaced one. `ETag` is sent only when the stored bytes equal the bytes received; after a carry-over or a term rewrite it is left out, so the client fetches the object again (RFC 4791 §5.3.4).

An unchanged `PUT` (the same bytes as stored) writes nothing and answers `204` with the current ETag. `DELETE` takes `If-Match` the same way.

## What a viewer sees

Levels come from `visibility` ([calendars.md](calendars.md#visibility)). Over DAV:

| Level | The collection | Each object |
| --- | --- | --- |
| Hidden | Absent from the home | (none) |
| Busy | Read-only, named `<Owner> · <name>` | Times and recurrence only, `SUMMARY:Busy` |
| Busy and place | As Busy | As Busy, plus `LOCATION` reduced to `online`, `office` or `out` |
| Titles | As Busy | As Busy with the real `SUMMARY`, plus who it is for |
| Everything | Read-only unless the viewer may write it | The stored text |

- **Per-object levels:** an object can sit lower than its collection.
  - With **leave out free, tentative and private** on, such an event is absent for everyone but the owner.
  - Without it, `CLASS:PRIVATE` and `CLASS:CONFIDENTIAL` cap the event at Busy.
- **Overrides:** a left-out override becomes an `EXDATE` of the redacted master.
- **Free-busy:** `free-busy-query` and the calendar API apply the same rules.

The exact lists of what each level keeps are in `visibility`'s file header. The visibility matrix test checks every one of them over DAV.

## vCard versions

Cards are stored as sent, in vCard 3.0 or 4.0. Cards that Harbour makes are vCard 4.0 (`KIND:group` and `MEMBER` for homes). The version served is negotiated:

- the `Accept` header of `GET` (`text/vcard; version=4.0`);
- the `content-type` and `version` attributes of `address-data` in a report;
- vCard 3.0 when neither says.

iOS and macOS read only 3.0, so 3.0 is the default; DAVx⁵ and Thunderbird ask for 4.0. A card in the other version is converted on the way out:

- `KIND:group` and `MEMBER` become `X-ADDRESSBOOKSERVER-KIND` and `X-ADDRESSBOOKSERVER-MEMBER`, and back;
- a `BDAY` without a year becomes Apple's `1604` form with `X-APPLE-OMIT-YEAR`, and back;
- anything the converter does not know is copied line for line.

A card written back in the other version is stored in that version. Its Harbour properties survive by the sticky rule.

## Errors

| Status | When |
| --- | --- |
| `301` | The well-known paths |
| `400` | A malformed XML body, or a `Depth` that is not `0`, `1` or `infinity` |
| `401` | No credentials, wrong credentials, a revoked device |
| `403` | A failed precondition (the element names it): `D:need-privileges`, `D:propfind-finite-depth`, `D:valid-sync-token`, `D:supported-report`, `D:sync-traversal-supported`, `C:`/`CR:` `supported-calendar-data`, `supported-address-data`, `valid-calendar-data`, `valid-address-data`, `valid-calendar-object-resource`, `supported-calendar-component`, `no-uid-conflict`, `max-resource-size`, `calendar-collection-location-ok` |
| `404` | Not there, or not visible to the viewer |
| `405` | A method the resource does not take (`Allow` lists the ones it does) |
| `412` | `If-Match`, `If-None-Match` or `Overwrite: F` failed |
| `413` | A request body over 1 MiB |
| `424` | The rest of a `PROPPATCH` after one property failed |
| `429` | A rate limit, with `Retry-After` |
| `507` | Dead properties over 4 KiB; the truncation marker inside a `sync-collection` answer |

Error bodies are `D:error` documents with the precondition element when there is one, and plain text otherwise.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `HARBOUR_DAV_RATE` | 200 | Requests a second per device password |
| `HARBOUR_DAV_LOG` | off | `1` logs one line per DAV request (method, path, status, ms, device, client). Errors are always logged |
| `HARBOUR_PUBLIC_URL` | | The address phones use. It goes into setup profiles and the `/dav/` address shown in Settings; without it they use the address the browser used |
| `HARBOUR_TRUSTED_PROXY_HEADERS` | | The headers the client address is read from behind a proxy (such as `X-Forwarded-For`); without it every client has the proxy's address for the limits above |

A reverse proxy in front of Harbour must pass the DAV methods (`PROPFIND`, `PROPPATCH`, `REPORT`, `MKCALENDAR`, `MKCOL`, `MOVE`) and `/.well-known/caldav` and `/.well-known/carddav` through unchanged. `deploy/README.md` has Caddy and nginx examples.
