# Calendars

Implemented in `backend/internal/calendar` (collections, the window, events from JSON, dinners, birthdays, public holidays, the status line, term time) over `calstore`, `recur` and `visibility`. Phones reach the same data over CalDAV ([dav.md](dav.md)).

Every endpoint needs a signed-in household member and starts with `household.Require`. Every answer that carries calendar data passes through `visibility` for the caller, so a field the caller may not see is absent, never empty. Errors use PocketBase's shape (`{"status", "message", "data"}`).

**Times.**
- Instants in answers are RFC 3339 with the offset of the display zone, for example `"2026-11-11T16:45:00+01:00"`.
- Dates are `"YYYY-MM-DD"`, and all-day ends are exclusive.
- The display zone is the household's (`household.timeZone`) unless a request passes `tz`.
- Stored events keep their own TZID (data rule); conversion happens only in answers.

## Collections

`GET /api/calendar/collections` lists the calendars the caller can see, in this order: the caller's own, Family, the computed ones, then other people's.

```json
[
  {"id": "c0l1f4m1ly00001", "kind": "calendar", "slug": "family", "name": "Family", "hue": "teal", "description": "",
   "owner": "", "family": true, "source": "local", "computed": "", "component": "VEVENT", "work": false,
   "leaveOut": false, "readOnly": false, "level": "everything", "order": 1,
   "davPath": "/dav/calendars/k2v8n3x9q4w7e1r/family/", "modseq": 412, "ruleEpoch": 3, "origin": "Family calendar"}
]
```

| Field | Meaning |
| --- | --- |
| `owner` | The owning user; `""` for the family space |
| `family` | True for collections of the family space |
| `source` | `local`, `computed` (later also `ics`, `graph`, `google`, `icloud`) |
| `computed` | `meals`, `birthdays`, `care`, `holidays` (Public holidays), `connector` (a live-only connector calendar), else `""` |
| `work` | A private work calendar. Its default levels are lower |
| `leaveOut` | Leave out events marked free, tentative or private for everyone but the owner |
| `alarmTimed`, `alarmDay` | The calendar's default reminder for events with a time and for all-day events: a duration such as `-PT15M` (`-PT15H` is 09:00 the day before an all-day event), `""` for none. A new web event gets it unless its body carries `reminders` |
| `readOnly` | For the caller |
| `level` | The caller's level for the collection (Visibility, below) |
| `davPath` | Where the caller's phone finds it |
| `modseq`, `ruleEpoch` | The collection's version; both are part of its sync token |
| `origin` | The origin line of the calendar's events for the caller, below |

| Request | Who | Answer |
| --- | --- | --- |
| `POST /api/calendar/collections` `{"name", "hue", "work"?}` | Adults | `201` with the collection: a local VEVENT calendar of the caller's own. The slug comes from the name, made unique |
| `PATCH /api/calendar/collections/{id}` `{"name"?, "hue"?, "description"?, "work"?, "leaveOut"?, "order"?, "alarmTimed"?, "alarmDay"?}` | The owner; an adult for Family | `200`. A `work` or `leaveOut` change raises `ruleEpoch`. A bad `alarmTimed` or `alarmDay` (not empty and not a duration) is `400` |
| `DELETE /api/calendar/collections/{id}` `{"name"}` | The owner | `204` when `name` equals the collection's name. Deletes the collection and its objects. `409` for a collection that cannot be deleted (the built-in `personal`, the family space and the computed collections), `400` when `name` does not match |

**The origin line** (`origin`) says where the events of a calendar come from, for the caller, in the event panel's one fixed place:

| Calendar | `origin` |
| --- | --- |
| The caller's own | "Your calendar"; a work calendar kept in Harbour "Your work calendar" |
| The family space's | "Family calendar" |
| Another person's | "Mila’s calendar", "Mila’s work calendar" |
| A connected one (`connector` set) | The provider: "Outlook" (Microsoft, or an ICS feed from an Outlook or Office 365 host), "Google", "iCloud", else the connector's label; then " (work)" for a work calendar, and "Mila’s " before it when it is someone else's: "Outlook (work)", "Mila’s Google" |
| Dinners, Birthdays, Care, Public holidays | "Dinners", "Birthdays from Contacts", "From the care plan", "Public holidays" |

Every line but "Your calendar" ends in " · read-only" when the caller may not write the calendar: "Outlook (work) · read-only". An event's own origin (a mail, the care plan) comes before its calendar's; see `source` and `plan` on instances.

Hues are the ten of Frameer: `gray`, `brown`, `orange`, `yellow`, `green`, `teal`, `blue`, `purple`, `pink`, `red`. Coral is never a hue.

## The event model

Events travel as JSON whose fields map to iCalendar properties one to one. Harbour **models** these fields; everything else in the stored object (other properties, parameters, VALARMs it does not model, X- properties of other clients) is kept untouched by every JSON write.

| Field | iCalendar | Notes |
| --- | --- | --- |
| `uid` | `UID` | Set on create, never changed |
| `summary` | `SUMMARY` | |
| `description` | `DESCRIPTION` | |
| `location` | `LOCATION` | The text phones show |
| `place` | `X-HARBOUR-PLACE` | A card or home UID (`urn:uuid:…`) |
| `start` | `DTSTART` | `{"date": "2026-11-14"}`, `{"dateTime": "2026-11-11T16:45:00", "tzid": "Europe/Amsterdam"}`, `{"dateTime": "2026-11-11T15:45:00Z"}` (UTC) or `{"dateTime": "2026-11-11T16:45:00"}` (floating) |
| `end` | `DTEND` | Same shapes. A stored `DURATION` is read as `end` and written back as `DURATION` |
| `allDay` | | Read-only: true when `start` is a date |
| `rrule` | `RRULE` | The value without `RRULE:`, for example `"FREQ=WEEKLY;BYDAY=WE"` |
| `exdates` | `EXDATE` | In `start`'s form. Lines with `X-HARBOUR-AUTO=TERM` are not listed and not editable |
| `rdates` | `RDATE` | In `start`'s form |
| `for` | `X-HARBOUR-FOR` | User ids |
| `termOnly` | `X-HARBOUR-TERM-ONLY` | |
| `car` | `X-HARBOUR-CAR` | `true` when the event needs the household's car: `TRUE` is written, and the line is removed when it is `false`. Kept from `titles` up. In a `PATCH`: `{"car": {"from": false, "to": true}}` |
| `travel` | `X-HARBOUR-TRAVEL` | Minutes of travel before the start: `1` to `1440`, written as `X-HARBOUR-TRAVEL:30`, and the line is removed for `0`. When the event has no `X-HARBOUR-TRAVEL`, Apple's `X-APPLE-TRAVEL-DURATION` (an ISO duration such as `PT45M`) is read as the same number; when a change is written and Apple's line is there, it is rewritten (`PT1H`) or removed with ours, so a phone and the web agree. Parameters on either line survive. Kept from `titles` up; below that the field is absent. Answered as `travel` on instances. In a `PATCH`: `{"travel": {"from": 0, "to": 30}}`. More than a day is `400` |
| `reminders` | `VALARM` with `ACTION:DISPLAY` or `AUDIO` | `[{"id", "trigger": "-PT15M" \| "2026-11-11T07:00:00Z", "related": "start" \| "end"}]`. `id` is the alarm's `UID` (or `X-WR-ALARMUID`); a new one gets a UUID. Other alarms are kept and not listed |
| `status` | `STATUS` | `confirmed`, `tentative`, `cancelled` |
| `transp` | `TRANSP` | `opaque`, `transparent` |
| `class` | `CLASS` | `public`, `private`, `confidential` |
| `url` | `URL` | |
| `attendees`, `organizer` | `ATTENDEE`, `ORGANIZER` | `[{"email", "name", "partstat", "role"}]`. Stored and shown; saving an event with guests sends the invitation by mail (see Invitations) |
| `source` | `X-HARBOUR-SOURCE` | The Message-ID of the mail the event was made from. Written when an event is created (Add to calendar from a mail, or a `POST /api/calendar/events` whose `event` carries `source`, as the mail list's "Make an event from this mail…" does), never changed by a PATCH. Answered as `{"messageId", "thread", "label"}` on instances, below. The store keeps it, without angle brackets, in the index column `sourceMessage` of `dav_objects` (partial index `idx_dav_objects_source`), rebuilt from the text on every write and emptied by a delete; a thread finds its events through it (mail.md, `events`) |
| `sequence`, `created`, `lastModified` | `SEQUENCE`, `CREATED`, `LAST-MODIFIED` | Read-only. A JSON write sets `DTSTAMP` and `LAST-MODIFIED`, and raises `SEQUENCE` when a time or the rule changes |

An **object** is a master with its overrides:

```json
{
  "id": "0bj3ct00000f001", "collection": "c0l1f4m1ly00001", "href": "7c1e…-football.ics", "uid": "7c1e2a90-…",
  "etag": "\"9f2c…\"", "level": "everything", "readOnly": false, "updated": "2026-11-09 08:14:02.512Z",
  "master": {"uid": "7c1e2a90-…", "summary": "Football", "for": ["s3m00000000000a"], "start": {"dateTime": "2026-11-11T16:45:00", "tzid": "Europe/Amsterdam"},
             "end": {"dateTime": "2026-11-11T18:15:00", "tzid": "Europe/Amsterdam"}, "rrule": "FREQ=WEEKLY;BYDAY=WE", "termOnly": true,
             "location": "VV Parkland", "place": "urn:uuid:0b9f3c2e-…", "...": "..."},
  "overrides": [{"recurrenceId": "2026-11-18T16:45:00+01:00", "location": "Sporthal De Kuip", "...": "..."}]
}
```

**`conference` of a master (`master.conference`):** the one video call a person added, an RFC 7986 `CONFERENCE;VALUE=URI;FEATURE=VIDEO` property; a change writes it (an `http` or `https` address) or removes the `CONFERENCE` lines with an empty value, and nothing else on the component is touched. Invitations sent by mail carry it and repeat it as a "Join: ..." line in the description.

**`conference` of an object:** the join address the provider gave the master, at Everything only and left out when there is none: an RFC 7986 `CONFERENCE`, the `X-GOOGLE-CONFERENCE` and `X-MICROSOFT-SKYPETEAMSMEETINGURL` lines other clients write, and on a connected event Google's `hangoutLink` and the `video` entry points of its `conferenceData` (`X-HARBOUR-GOOGLE`) or Microsoft's `onlineMeeting.joinUrl` (`X-HARBOUR-GRAPH`), several joined by spaces. The panel finds the call in it and in the fields it edits (`frontend/src/lib/videoLink.ts`).

**Lower levels.** Below Everything, `master` and `overrides` hold only what the level keeps (Visibility, below), and `readOnly` is true. `GET /api/calendar/objects/{id}` returns one object.

## Publish a calendar as a link

A calendar the caller owns (a kid's too), or the Family calendar for an adult, can be published as a secret, read-only `.ics` address that any calendar app can subscribe to. Only local calendars can be: not feeds, connected or computed ones. Every request below starts with `household.Require` (adults and kids); a helper or guest is `403`, someone else's calendar `403`, an unknown one `404`.

| Request | Answer |
| --- | --- |
| `GET /api/calendar/collections/{id}/feed` | `200` `{"active", "level", "url", "created", "fetches", "lastFetched"}`; `{"active": false}` when there is none. The `url` is the same address each time |
| `PUT /api/calendar/collections/{id}/feed` `{"level": "busy"\|"everything"}` | `201` with the same shape. A new secret replaces any live one, which stops working at once. `400` names `level` for any other value, and for `everything` on a work calendar (a work calendar goes out as busy times only) |
| `DELETE /api/calendar/collections/{id}/feed` | `204`. The address answers `404` from then on |
| `GET /api/feed/{token}/calendar.ics` | No sign-in. `200` `text/calendar` with one VCALENDAR of the calendar's events, `404` for an unknown, revoked or replaced token (one answer for all, no body that tells them apart), `429` over 60 requests a minute per address |

**The token** is 32 random bytes, base64url; the SHA-256 is stored and looked up (`calendar_feeds.tokenHash`, unique), and the token is also sealed (AES-GCM under the server's secret, bound to the row) so its owner can copy the link again. The request log shows `[token]` for the segment. A fetch counts in `fetches` and `lastFetched`; nothing about who fetched is kept. The answer is never cached (`Cache-Control: no-store`, `Referrer-Policy: no-referrer`).

**What is served** passes through `visibility` as a reader who is not the owner, at the link's level: `busy` gives every event as "Busy" with its times and repeat; `everything` gives titles, places and notes. A private or confidential event is `busy` even at `everything`; an event a leave-out calendar leaves out stays out. Reminders (`VALARM`), guests (`ATTENDEE`) and every `X-HARBOUR-*` property are removed from every event. The link follows its maker: if they may no longer publish the calendar, it answers `404`. The route is declared as the exit `GET /api/feed/{token}/calendar.ics` in the visibility matrix, with rows for a full link, a busy link, a revoked one and unknown tokens.

## Reading a window

`GET /api/calendar/range?from=2026-11-09&to=2026-11-16&tz=Europe/Amsterdam&collections=<id>,<id>`

| Parameter | Meaning |
| --- | --- |
| `from`, `to` | Dates in `tz`. The window is `[from 00:00, to 00:00)`, at most 62 days (`400` beyond, with `data.fields`) |
| `tz` | Display zone; defaults to the household's |
| `collections` | Optional; all visible calendar collections when left out |

The answer:

```json
{
  "tz": "Europe/Amsterdam", "from": "2026-11-09", "to": "2026-11-16",
  "version": "b41c…",
  "collections": [{"id": "c0l1f4m1ly00001", "modseq": 412, "ruleEpoch": 3, "level": "everything"}],
  "objects": [{"id": "0bj3ct00000f001", "...": "the object, as above"}],
  "instances": [
    {"key": "0bj3ct00000f001/2026-11-11T16:45:00+01:00", "object": "0bj3ct00000f001", "collection": "c0l1f4m1ly00001",
     "recurrenceId": "2026-11-11T16:45:00+01:00", "override": false,
     "start": "2026-11-11T16:45:00+01:00", "end": "2026-11-11T18:15:00+01:00", "allDay": false,
     "summary": "Football", "location": "VV Parkland", "place": "urn:uuid:0b9f3c2e-…",
     "for": ["s3m00000000000a"], "car": false, "lanes": ["s3m00000000000a"],
     "status": "confirmed", "transp": "opaque", "level": "everything", "hue": "teal", "readOnly": false,
     "reminders": [], "source": null, "open": true, "plan": {"children": ["n00r00000000000"]}}
  ],
  "meals": [{"id": "m3al000000000a1", "date": "2026-11-09", "dish": "Pasta pesto", "cook": "j3ll30000000000", "verb": "cooks", "anyone": false, "noCooking": false, "reason": ""}],
  "birthdays": [{"card": "urn:uuid:…", "book": "c0l1b00k0000001", "name": "Opa Hans", "shortName": "Opa", "date": "2026-11-15", "turns": 74, "user": "0pa0000000000hk"}],
  "holidays": [{"date": "2026-12-25", "name": "Eerste Kerstdag", "note": "", "country": "NL"}],
  "status": {"events": 23, "dinners": {"days": 7, "planned": 6}}
}
```

**Instances.**
- **What is listed:** every instance of every object in the requested collections that overlaps the window, expanded by `recur`. That includes RRULE, RDATE, EXDATE, overrides (moved ones by their own times), term time and the time zones (recur-vectors).
- **Order:** by start, then all-day before timed, then collection order.
- **`key`:** stable across requests, so the views can keep selection and animation.
- **`recurrenceId`:** the original start of a recurring instance, or `null` for a single event.
- **Cancelled instances** come with `status: "cancelled"`; the views hide them.
- **`lanes`:**
  - the people in `for` who are still in the household, when there are any (a person who was removed has no lane, and a handoff only theirs is `open`);
  - otherwise the owner of a personal collection;
  - otherwise everyone in the household (Family with nobody named).
  The Lanes view uses it.
- **`car`:** whether the event needs the household's car, always present; the views show a small car icon. The server does not flag two overlapping events that both need the car; the client finds them in the window and marks both (Free and busy below).
- **`reminders`:** the absolute times of the instance's alarms, at Everything only, so the web app can show them while open.
- **`hue`:** an event for exactly one person takes that person's hue; an event for two or more people is `"gray"` (the views draw a dot per person); an event for nobody takes the collection's hue, or `"gray"` in the family space.
- **`source`:** `null`, or `{"messageId": "<…@rozenhoek.example>", "thread": "thr…", "label": "From a mail from De Rozenhoek school"}` for an event made from a mail. `label` is the whole origin line, "From a mail from <sender>": the sender's card in the Family book names them (an organisation by its name, a person who works at a known place by the place, anyone else by their own name), else the name in the message's From, else its address; "From a mail" when the message is no longer in the mail cache. `thread` is the thread's id only for a viewer who reads that mail; everyone else gets the same line without it. At Everything only.
- **`open`:** `true` for an event that still needs a person: it carries `X-HARBOUR-HANDOFF` (a drop-off or pick-up) and names nobody in `for`: neither a person still in the household nor a person card of the Family book (a contact who holds care, named by the card's UID). Left out when false. From Titles up.
- **`plan`:** `{"children": [<user id>, …], "legs": ["r:<rule>:2026-11-19:pick", …]}` for an event the care plan wrote ("From Nina’s care plan"), else left out. `legs` are the care leg keys of the occurrence on its day, which care's handoff endpoints take (an ask to a contact: `POST /api/care/asks`); a series of several weekdays lists every weekday's, and care uses those that happen that day. The care package tells the calendar which events are its own through `calendar.Service.SetPlanResolver` (`care.PlanOf`: an event with `X-HARBOUR-CARE-PLAN`, its children from `X-HARBOUR-CHILDREN`, an occurrence's own when it has them). `readOnly` is `true` on these events for kids and helpers. From Titles up.
- **`handoff`:** `"drop"` or `"pick"` for a drop-off or pick-up (`X-HARBOUR-HANDOFF`), else left out, so the status line can say "1 pick-up without a person". From Titles up.
- **`video`:** the join address of the instance's video call, else left out: the first address on Teams, Meet, Zoom, Whereby or Jitsi in its component's conference data (`conference` above), `URL`, `LOCATION` and `DESCRIPTION`, in that order (`internal/videolink`; the rules and their cases are `shared/video-vectors.json`, which the web app's `lib/videoLink.ts` runs too). An override reads its own component. Nothing is fetched. At Everything only.
- **`guests`:** how many people are invited besides the organiser (the `ATTENDEE` lines the viewer may see), left out when none. The Work view reads it: an event with guests or a video call on the person's own calendar counts as work.

**Objects.** `objects` holds every object that has an instance in the window, so the panel opens without another request.

**Live-only connector calendars** ([connectors.md](connectors.md#copy-modes)) are read from memory through the same levels. Their entry in `collections` adds `"reachable": true`, or `false` when the provider did not answer the last check (the collection is then empty and the week says so); their events have the id `live:<collection>:<href>` and cannot be opened or patched by id (a write goes over CalDAV or creates an event, and the provider takes it first).

**Holidays.** `holidays` are the public holidays of the household's country in the window ([Public holidays](#public-holidays)), whatever `collections` names, and `[]` for a caller who does not see the Public holidays calendar.

**`version` and caching.** `version` is a hash of every listed collection's `modseq` and `ruleEpoch` (and, for a live-only collection, what its memory holds), the term calendar's version (a built-in one: its id and the shipped data's date), the meals' version, the birthdays' version and the public holidays' (the country and the rules). It is also the answer's `ETag`, sent quoted as `ETag: "<version>"` with `Cache-Control: private, no-cache`; an `If-None-Match` that equals it (quoted, weak or not) answers `304` with no body. The client keys its cache by the window and the collections.

### Free and busy when planning

Making or moving an event shows the free and busy time of the people on it. The strips need no endpoint of their own: the client reads the window it already has (or, for a day outside it, that day's week through the same `range`), so visibility applies once, on the server. Finding a time that suits everyone is the slot engine below:

- **Who is busy:** a person is busy during every instance in their `lanes` that is not cancelled and not `transparent` (an all-day event is `transparent` unless its `TRANSP` says `OPAQUE`, as in Google and Apple, so a reminder or a bin day busies nobody, and an OPAQUE day off or trip busies its whole days; the same rule answers CalDAV free-busy-query), on any calendar the caller sees, their work calendar included and whatever the People toggles show. The household's own items (Family, for nobody) and the event being moved do not count.
- **What is said:** the instance's `summary` where the caller sees titles; at `busy` and `busy-place` the server already answers "Busy".
- **Travel:** an instance with `travel` keeps its people busy for that many minutes before its start as well (the strips and Find a time count the lead-in; the Day and Week grids draw it hatched).
- **The car:** while an event needs the car, the other instances with `car` that overlap it are listed ("Mila also needs the car 08:30–10:00"); two overlapping events that both need the car carry a mark on the calendar. Nothing is blocked.

The selectors are `frontend/src/lib/freeBusy.ts`.

### Find a time

`GET /api/calendar/free?from&days&minutes&people&start&end&workdays` answers `{"slots": [{"start", "end"}]}`: the stretches in which the caller and the `people` (household person ids, comma separated) have nothing on.

| Parameter | Meaning |
| --- | --- |
| `from` | First day, `2026-11-10`; today in the household's zone when left out. A bad value is a `400` naming `from`. |
| `days` | 1 to 31, 7 without a valid value. |
| `minutes` | The shortest stretch, 15 to 480, 60 without a valid value. |
| `people` | Further household people who must be free. The caller always counts. |
| `start`, `end` | The hours searched each day, `HH:MM`, 08:00 to 20:00 by default; `end` must come after `start`. |
| `workdays` | Present (and not `0` or `false`) skips Saturday and Sunday. |

- **Slots** are whole free stretches, not cut to `minutes`, in the household's zone with its offset (so a day across the clocks changing keeps 08:00 to 20:00 local). Today starts at the next quarter hour; a stretch that has begun is not offered. At most 120 come back.
- **Who is busy** is the rule of the strips above (travel time before an event counts), read by the same range query at the caller's own level: every not cancelled, not `transparent` instance (an all-day one only when its `TRANSP` says `OPAQUE`) in the lanes asked about, on any calendar the caller sees. What the caller may not see (a tentative or private event on a `leaveOut` calendar, a kid's view of the details) does not hold a stretch back. The answer carries times only, never a title.
- The slot engine is `calendar.FreeSlots`. `GET /api/mail/free` (Insert a free time) calls it with its own hours (09:00 to 17:00 on weekdays, 10:00 to 16:00 on Saturday, three slots) and answers as before.

### The status line

`status` counts the window as the views show it:

| Count | Definition |
| --- | --- |
| `events` | Instances not cancelled, in calendar collections other than the computed ones, all-day included; drop-offs and pick-ups (`handoff`) are left out: the line names the open ones on its own |
| `dinners.days` | Days in the window |
| `dinners.planned` | Days with a `meals` row that has a dish, or "anyone", or "no cooking" |

The seed's week reads "24 events · 6 of 7 dinners planned · 1 pick-up without a person". The last part is counted on the device only (`openHandoffs` in `status.ts`): the instances with `open` and a `handoff`, "1 drop-off and 2 pick-ups without a person"; a press opens the first of them. It is left out when every one has a person.

### Care in the calendar

The care week is drawn in the calendar, from `GET /api/care/week` ([care.md](care.md#reading-the-week)), not from the Care collection, which the web calendar never shows as events (there is no Care toggle):

- **The Care row.** Each child's care is context, never timed: in Week and Day a row labelled "Care", pinned under the all-day row, has one line per visible child and day; in Lanes the child's lane has the same line. The line names the place per half day ("De Berkhof"; "De Rozenhoek · After-school" for two halves; "At Oma’s" for a helper's day) between a dot for who drops off at its start (the day's first drop-off with the child) and a dot for who picks up at its end (the last pick-up): the person's initial in their colour, "?" for nobody, dashed while a helper is asked (`state: "asked"`). The line is one button named in full words. Helpers who are away are a line of their own ("Oma and Opa away"), in the all-day row and the Everyone lane. Month has no care row. Lines follow the child's People toggle (`lib/careRow.ts`, `ui/CareRow.tsx`).
- **The care day.** A press on an item opens the care day in the side panel: the day panel of the block with Swap this day and Call in sick for adults, links to the child's drop-off and pick-up events of that day, and "Change the usual week", which opens the plan.
- **Drop-offs and pick-ups** are ordinary events on the Family calendar that the plan writes ([care.md](care.md#the-plans-handoff-events)), in the lane of the person who does them, or open ("Who?") in the Everyone lane. When the window changes, the care week is asked again, since an occurrence's person and time are that day's handoff.

The People toggles in the pane filter instances by `lanes` and collection on the device. The status line is then counted on the device with the same definitions (`frontend/src/features/calendar/status.ts`). `GET /api/calendar/status?from&to&people=<id>,<id>&family=1` gives the server's count for Today and the Sunday review. Both are tested against the seed week.

## Creating an event


**The default reminder.** An event made here, from either body, gets the calendar's `alarmTimed` (a start with a time) or `alarmDay` (a date) as one `VALARM` (`ACTION:DISPLAY`, `TRIGGER` that duration from the start), unless `event.reminders` is present: an empty list is a choice of none. An event stored from an invitation (iMIP) keeps the organizer's alarms. Changing the default later never touches events that exist.
`POST /api/calendar/events` takes one of two bodies.

**From the full panel or the drag popover**:

```json
{"collection": "c0l1f4m1ly00001", "event": {"summary": "Football", "start": {"dateTime": "2026-11-11T16:45:00", "tzid": "Europe/Amsterdam"}, "...": "..."}}
```

**From a typed line**. The server parses the line again with the same grammar (`shared/when-vectors.json`), so a client with stale code cannot write a wrong event:

```json
{"entry": {"text": "Football Tim every wed 16:45 to 18:15 at VV Parkland", "now": "2026-11-09T08:00:12+01:00",
           "view": "2026-11-09", "edits": {}}}
```

- **`view`:** optional, the first day (`YYYY-MM-DD`) of the week the person is looking at. When that week does not hold today, a weekday without "next" is read inside it ("wed 14:00" is that week's Wednesday); in the current week it is the next occurrence, as without `view`.
- **`now`:** the moment the client parsed. The server uses it when it is within 5 minutes of its own clock, and its own clock otherwise.
- **Guests:** an e-mail address in the line, or "with <name>" for a contact of the books the caller reads who has an address, becomes an attendee (`needs-action`), never the place; the title loses those words. A day and month without a year that passed in the last 45 days stays in the current year.
- **`edits`:** event fields the person changed by clicking a chip. They replace what the parse gave.
- **`collection`:** may be given. Otherwise the parse's `calendar` decides: `family`, or the caller's `personal`.

**Defaults** for both bodies:
- `end`, when missing, is `start` plus one hour (an all-day event: one day);
- `tzid` is the household's zone, or the zone the line names ("9am ET", "New York time"; the clock typed is that zone's own, so the stored `DTSTART` is `TZID=America/New_York:...T090000`);
- the UID is a new UUID, and the href is `<uid>.ics`.

The answer is `201` with `{"object": {...}, "instances": [...]}`, where the instances are those in the next 62 days. `400` comes with `data.fields` naming what is wrong (an end before the start, an unknown person, an invalid rule). `403` comes when the caller may not write the collection: kids write only their own calendars.

## Changing an event

`PATCH /api/calendar/events/{id}`

```json
{"scope": "occurrence", "recurrenceId": "2026-11-18T16:45:00+01:00",
 "changes": {"summary": {"from": "Football", "to": "Football training"},
             "end": {"from": {"dateTime": "2026-11-18T18:15:00", "tzid": "Europe/Amsterdam"}, "to": {"dateTime": "2026-11-18T18:30:00", "tzid": "Europe/Amsterdam"}}}}
```

**Per-property merge.** `changes` names only the modelled fields the person changed, each with the value they started from (`from`) and the new one (`to`). A list field (`for`, `exdates`, `rdates`, `reminders`, `attendees`) changes as a whole. The server parses the stored text and, for each field:

- the stored value equals `from`: `to` is written;
- the stored value differs (someone else changed it since): `to` is written anyway, because the last writer wins, and the field is listed in `conflicts`.

Fields the request does not name keep the stored values. Properties Harbour does not model are never touched. The text is written back with only the changed lines replaced. No `If-Match` is needed. The answer is `200` with `{"object": {...}, "conflicts": ["summary"]}`; the client shows a quiet note for conflicts. A `following` change adds `"previous"`: the series before `recurrenceId`, as the caller may see it, and `object` is the new series (when `recurrenceId` is the first instance there is no split, and `object` is the changed series without `previous`).

**Scopes** for a recurring object:

| `scope` | What happens |
| --- | --- |
| `series` (the default) | The master changes. When `start` or `end` moves, every override and EXDATE keeps its date and takes the new time of day. Overrides that were not moved get the new times too; moved ones keep theirs. When the start turns from a date-time into a date (all-day) or back, every RECURRENCE-ID, EXDATE and RDATE keeps its day and takes the new kind (a DATE, or the new time of day in the new start's zone) and an unmoved override follows, so they still match the series' days. When `rrule` or `start` changes (weekdays, interval, frequency, COUNT, UNTIL, or a start on another day), the overrides and the person's EXDATEs whose RECURRENCE-ID or date is no longer an occurrence of the new rule are removed in the same write, as Google and Apple do; RDATEs count as occurrences, and an override or EXDATE still on the rule stays untouched. A time-of-day shift alone keeps the re-keying above. Provider pulls (Google, Microsoft) and DAV writes are not filtered: they bring their own overrides |
| `occurrence` | The override for `recurrenceId` changes; it is made from the master when there is none. Changing only the `for` or the place of one week is an occurrence change |
| `following` | A whole-object change; it needs `If-Match` (below). The master ends before `recurrenceId` (UNTIL, or a COUNT cut to the instances before). A new object (new UID, same collection, the same unmodelled properties) starts at `recurrenceId` with the changes applied and the rest of the rule. Overrides and EXDATEs from `recurrenceId` on move with it. A `rrule` in the changes is the new series' whole rule, written as sent (the COUNT is not cut to the instances left), and its `from` is compared with the old rule as stored. `recurrenceId` at the first instance is the same as `series` |

**A drop-off or pick-up of the care plan** (an object with `X-HARBOUR-CARE-PLAN`) has rules of its own (`calendar/planguard.go`), on `PATCH` and `DELETE`:

- only adults change it: anyone else gets `403` "Only adults change drop-offs and pick-ups.";
- a repeating one changes one occurrence at a time: `scope` other than `occurrence` is `400` (`fields.scope`);
- `start` and `end` stay on the occurrence's own day: another day is `400` (`fields.start` or `fields.end`);
- `for` is one adult or nobody: a contact is `400` (ask them through `POST /api/care/asks`; their Yes gives them the event); `rrule`, `rdates` and `exdates` are care's (`400`), and so is the calendar (`collection`: `400`).

A change to a shared event ("Pick up Nina and Tim") is a change for all its children; care splits a day only when one child's handoff changes alone ([care.md](care.md#the-plans-handoff-events)).

**Moving to another calendar.** `"collection": "<id>"` in the body is a whole-object change too: it needs `If-Match` and the right to write both collections.

**Whole-object changes** (`following`, a collection move, deleting a series) need `If-Match` with the object's ETag:
- missing: `428`;
- stale: `412` with the current object in `data.object` (as the caller may see it), so the client can show what changed and ask again.

A `following` change is not one transaction: the new object is written first and the old series is cut second, and when the cut fails the new object is removed again (a tombstone), so a failed change leaves the series as it was.

### Duplicating an event

`POST /api/calendar/objects/{id}/duplicate` `{"collection"?}` copies an event the caller may change as a whole and answers `201` with `{object, instances}` as a create does; the instances include those before today (a copy of an event that is over is placed from them).

- **The copy** is the stored text with a new UID and href, new `DTSTAMP`, `CREATED` and `LAST-MODIFIED` and a new ETag; the collection's `modseq` goes up as for any write. Title, time (same day, same time, same zone), repeat rule and exceptions to it, place, notes, alarms, `X-HARBOUR-FOR`, the car and every property Harbour does not know are kept. `ATTENDEE`, `ORGANIZER`, `SEQUENCE`, the per-occurrence overrides and `X-HARBOUR-SOURCE` are not: a copy has no guests, so nothing is sent by mail, and it is not the mail the original was made from.
- **Where it goes:** `collection` when given and writable; else the original's calendar when the caller may write it; else the caller's own calendar.
- **Refusals:** `403` when the caller does not see the event in full; `404`; `409` for an event in a feed or a computed calendar, for a drop-off or pick-up, and for any event the care plan wrote.

### Importing a calendar file

A person adds the events of an `.ics` file (a calendar downloaded from Google, a club's season) once, outside mail. It is the mail's calendar-file finding ([mail.md](mail.md)) without the mail: the same reader (`extract.ReadCalendarFile`) and the same store (`calendar.IcsObjectText` and `StoreFileEvent`, `internal/calendar/icsfile.go`). The file is sent each time as multipart `file`, at most 10 MiB (`413` beyond); nothing of it is kept between the calls.

| Request | Answer |
| --- | --- |
| `POST /api/calendar/import/preview` (multipart `file`) | `{"name", "events": [...], "past": [...], "leftOut", "pastLeftOut"}`. `name` is the file's `X-WR-CALNAME` (or `""`). `events` are the events not yet over in the household's zone, by start, at most 300 (`leftOut` counts the later ones not listed); `past` are the ones over, the 300 most recent, by start (`pastLeftOut` counts the older ones). Each is `{"uid", "summary", "start", "end", "allDay", "location", "rrule", "known"}` with `start` and `end` as `{"date"}` or `{"dateTime", "tzid"}` (the file's wall-clock time, a UTC time in the household's zone), as the mail's `ics` finding has them; `known` is true when an event with that UID is already in a calendar the caller sees in full and may change, which adding updates. Overrides (`RECURRENCE-ID`), cancelled events and a second event with the same UID are not listed; a repeating event is never past |
| `POST /api/calendar/import` (multipart `file`, `calendar`, `picks`: a JSON list of UIDs) | `{"objects": [{"collection", "id", "etag", "created"}], "added", "updated"}`. Each pick is stored as the file wrote it: a `VCALENDAR` with the file's header lines without `METHOD`, the `VTIMEZONE`s its lines name, and every `VEVENT` with that UID (the series and its overrides) byte for byte, without any `X-HARBOUR-*` line of the file. A UID already stored in a calendar the caller sees in full and may change is updated there (`ReplaceText`, so Harbour's own properties stay; `created: false`), else the event is created in `calendar` under the href of its UID. When one fails, the events this import created are deleted again and the error is answered |
| `POST /api/calendar/import/undo` `{"objects": [{"id", "etag"}]}` | `204`: the events an import created (the web app sends those with `created`) are deleted. When any of them was changed or removed since (its ETag differs), `409` and nothing is deleted. Events the import updated stay as the file has them |

- **Where to:** `calendar` must be one the caller may write and one of their own local calendars, or for an adult a local calendar of the family space (the Family calendar); a kid imports into their own only. Feeds, connected and computed calendars are refused (`403`).
- **Refusals:** `400` for a request without a file (`data.fields.file`), a pick that is not an event of the file, and no picks or more than 300 (`data.fields.picks`); `422` with words for the person for a file that is not a `VCALENDAR` ("This is not a calendar file. Choose an .ics file.") and for a file whose `METHOD` answers an invitation (`REPLY`, `CANCEL`, `COUNTER`, `DECLINECOUNTER`, `REFRESH`: "This file answers an invitation; it has no events to add."); `409` when a UID's href in that calendar holds an event the caller cannot update.
- Recurring events keep their rule, exceptions and overrides, and times their `TZID` and the file's `VTIMEZONE`; floating and all-day values stay so.

## Deleting

`DELETE /api/calendar/events/{id}?scope=series|occurrence|following&recurrenceId=…&notify=0&keep=0`

| `scope` | What happens | `If-Match` |
| --- | --- | --- |
| `series` (the default; also a single event) | The object becomes a tombstone | Required |
| `occurrence` | The instance gets an EXDATE, and its override, if any, goes; an RDATE instance loses its RDATE | Not needed |
| `following` | The rule ends before `recurrenceId`; later overrides and EXDATEs go | Required |

The answer is `204`. A whole event deleted this way, or by a phone's `DELETE` over CalDAV, goes to Recently deleted (below), except with `keep=0` (the web app's Undo of Duplicate takes the copy back this way, so it keeps nothing); `occurrence` and a `following` that cuts the rule are changes of the series and keep nothing.

### Recently deleted

When a person deletes a whole event (this API's `DELETE` with `series`, or `following` from the first occurrence, and a phone's `DELETE`), Harbour keeps its last stored text, calendar, href, UID, who deleted it and through what for 30 days. Deletes the care plan makes, a connector's pull, a move between calendars, and the care plan's own drop-offs and pick-ups are not kept, nor anything in a live-only connector calendar, which keeps no rows. The daily `dav-purge` job removes kept events older than 30 days and those whose calendar is gone; deleting a calendar removes its kept events at once.

A kept event is someone's to see only if they could change it now: they may write its calendar and see the event at `everything`. Nobody else gets it, nor learns that it exists (the list leaves it out, the other routes answer `404`).

`GET /api/calendar/deleted` lists the caller's restorable events of the last 30 days, newest first (at most 200):

```json
{"events": [{"id": "k1", "object": "o1", "collection": "c1", "summary": "Football", "start": {"dateTime": "2026-11-11T16:45:00", "tzid": "Europe/Amsterdam"},
  "end": {"dateTime": "2026-11-11T18:15:00", "tzid": "Europe/Amsterdam"}, "allDay": false, "repeats": true, "guests": 0,
  "deletedBy": "u1", "via": "app", "deletedAt": "2026-11-13T09:12:00Z"}]}
```

`object` is the id the event had; `deletedBy` is empty when the person is not known (removed since); `via` is `app` or `phone`.

`POST /api/calendar/deleted/{id}/restore` puts the event back into its calendar: the same UID and text, its `DTSTAMP` and `LAST-MODIFIED` set to now and its `SEQUENCE` raised as on any edit, at its old href when that is free (then with its old id) and at a new href otherwise. It is a new write: the ETag and the calendar's `modseq` move, phones get it on their next sync, and a connected calendar's connector pushes it again. Guests are not mailed: a cancellation sent with the delete stays sent. The answer is `200 {"object": …}` as `GET /api/calendar/objects/{id}`; `409` when an event with the UID is in the calendar again; `404` when the kept event is gone, older than 30 days, or not the caller's to restore.

`POST /api/calendar/events/{id}/restore` is Undo of a delete: it restores the newest kept copy of the event with that id, with the same answers.

`DELETE /api/calendar/deleted/{id}` is Delete for good: the kept event goes and can no longer be restored. `204`, or `404` as above.

## Invitations

`POST /api/calendar/events/{id}/invitations` `{"account"?, "attendees"?, "message"?, "method"?: "REQUEST" | "CANCEL"}` sends the event as an iMIP invitation (or cancellation) from the caller's mail account and answers `202` with the outbox row. It writes ORGANIZER and each attendee's `PARTSTAT` into the event first. The route belongs to the calendar, the work to mail (`calendar.Inviter`); the whole contract, with replies and received invitations, is [compose.md](compose.md#invitations). A stored invitation keeps the UID it came with.

**Guests are told when the event is saved.** `POST`, `PATCH` (series scope) and `DELETE` on `/api/calendar/events` hand the write to mail (`calendar.Inviter.EventChanged`) after it succeeded; a failure there is logged and never fails the write. From the organizer's own mail account (the caller's first account, the Home mailbox only when they have none; nothing is sent for an event another person organizes, or when there is no account): a guest just added gets a `REQUEST`; a `PATCH` never mails an update by itself, so that several edits do not send several mails: the client asks once, after the person said "Send", with `POST /api/calendar/events/{id}/invitations` and `{"attendees":[...], "update":true}`, which sends an updated `REQUEST` to those guests (subject "Updated invitation", `SEQUENCE` raised only then and written to the stored event's text, so the next update sends a higher one; answers reset to needs-action). Saving without sending leaves `SEQUENCE` as the guests know it; a guest removed gets a `CANCEL`; deleting the event cancels it for all guests, unless the request has `?notify=0`. A `REPLY` that arrives by mail sets that guest's `partstat` on the event (matched on UID and ORGANIZER, believed only from the guest's own address).

## Dinners

One dinner a day, stored as native rows in `meals` and shown on the week's dinner row and as the computed `meals` calendar on phones. A dish puts nothing on any list.

The app reads and writes them through PocketBase's record API (`/api/collections/meals/records`):

| Field | Type | Meaning |
| --- | --- | --- |
| `date` | text `YYYY-MM-DD`, unique | The day |
| `dish` | text, up to 200 | "Pasta pesto" |
| `cook` | relation `users`, optional | Who cooks |
| `verb` | select `cooks`, `picks` | "J cooks", "N picks" |
| `anyone` | bool | No one in particular ("Leftovers · Anyone") |
| `noCooking` | bool | "At Oma's · No cooking" |
| `reason` | text, up to 100 | Shown with `noCooking`, as the dinner's title |
| `createdBy`, `updatedBy` | relation `users` | Set by a hook |

**Record rules:**
- list and view: any household member (`@request.auth.role ?= "adult" || @request.auth.role ?= "kid"`), and `range` answers an empty `meals` for anyone who does not see the meals calendar at Titles;
- create, update and delete: adults (`@request.auth.role = "adult"`).

**Validation** (a create and update hook):
- a row has a dish, `anyone` or `noCooking`;
- `reason` only with `noCooking`;
- `cook` is a household person.

Realtime is PocketBase's `meals/*` topic.

On phones each row is an event of the `meals` calendar at the household's `dinnerTime` (default 18:00), one hour, `TRANSP:TRANSPARENT`, with `UID:meal-<date>@harbour` and `SUMMARY` such as "Dinner: Pasta pesto (Jelle cooks)" or "Dinner: At Oma's, no cooking".

## Birthdays

`GET /api/calendar/birthdays?from=…&to=…` (default: today to 6 weeks ahead) lists the birthdays in the window:

```json
[{"card": "urn:uuid:…", "book": "c0l1b00k0000001", "name": "Linde de Vries", "shortName": "Linde", "date": "2026-12-02", "turns": 9, "user": ""}]
```

- **Which cards:** every card with a `BDAY` in the Family book and in the caller's Only mine.
- **`shortName`:** `NICKNAME`, else the first given name, else `FN`.
- **`turns`:** the age reached, or `null` when the year is unknown.
- **29 February:** a birthday on 29 February falls on 28 February in other years.
- **`user`:** set when the card is a household person's (`X-HARBOUR-USER`).

The calendar's all-day row and the range answer use the same list. Contacts' Coming up is the same list too ([contacts.md](contacts.md#coming-up)).

On phones each card is an event of the `birthdays` calendar:
- `UID:bday-<card uid>`, all-day, `TRANSP:TRANSPARENT`, with `SUMMARY` "Linde's birthday";
- `RRULE:FREQ=YEARLY`, or `FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=-1` for 29 February;
- `DTSTART` is the birth date, or the day in the year 2000 when the year is unknown.

## Public holidays

The household's country's public holidays, computed by rule in `internal/holidays` with no network: Easter by the Gregorian algorithm and one rule file per country.

- **The country:** `household.settings.country` (Settings › Week and holidays, [family.md](family.md#family-space-settings)), else the country of the household's zone; `"none"` for none.
- **The Netherlands:** Nieuwjaarsdag, Goede Vrijdag (note: "Not a day off for everyone."), Eerste and Tweede Paasdag, Koningsdag (27 April, the 26th when the 27th is a Sunday; Koninginnedag on 30 April before 2014), Bevrijdingsdag (every year; its note says it is a day off for most only in a lustrum year, 2025, 2030), Hemelvaartsdag, Eerste and Tweede Pinksterdag, Eerste and Tweede Kerstdag.
- **Belgium:** the ten legal holidays, with their Dutch names. **Germany:** the nine nationwide days (no state holidays).
- **In the range answer:** `{"date", "name", "note", "country"}` per day; the web app shows them as quiet chips like birthdays, behind the pane's Public holidays toggle.
- **On phones:** the computed `holidays` calendar (slug `public-holidays`, "Public holidays"), read-only, with one event per day from last year to two years ahead: `UID:holiday-nl-2026-koningsdag@harbour` (href the same with `.ics`), all-day, `TRANSP:TRANSPARENT`, `SUMMARY` the name and `DESCRIPTION` the note when there is one. Its sync token is a hash of the country, the years held and the rules. Helpers do not see it, as with Dinners and Birthdays.

## Term time

"Term time only" (`termOnly`) skips the days the household's **term calendar** marks as closed. A closed day is a day covered by an all-day event in that calendar, or a whole day (in the household's zone) that one of its timed events covers: a holiday a feed publishes as midnight to midnight with a `TZID` closes its days, a parents' evening closes none.

- **Where the term calendar comes from:** `household.settings.termCalendar` holds its id. Any adult sets it with `PATCH /api/family/settings` ([family.md](family.md#family-space-settings)). It is a local calendar the adults fill (School holidays), an ICS feed, or one of the built-in Dutch school holidays lists; each place's closed days count through `X-PLACE`.
- **Built-in school holidays:** `builtin:school-nl-noord`, `builtin:school-nl-midden` and `builtin:school-nl-zuid` are the government's published school holidays of each region, shipped in `backend/internal/holidays/school-nl.json` and never fetched at runtime (`scripts/gen-school-holidays.mjs` regenerates the file). Each holiday closes its days from the first to the last day off (Saturday to Sunday), as an all-day event of a term feed would, and care reads them as closed days with their published names ("Herfstvakantie"). They cover the school years in the file (to the summer of 2030 now); after that they close nothing. The autumn and spring holidays and the extra May week are advised dates that a school may change.
- **Expansion:** Harbour's own expansion applies term time directly (recur-vectors).
- **Phones:** phones do not know term time, so a term-only event also carries its closed days as `EXDATE;X-HARBOUR-AUTO=TERM` lines from today to 400 days ahead. Harbour rewrites those lines on every write of the event, and through the `term-exdates` job whenever the term calendar changes (and nightly); an event the job cannot write is logged and skipped, the others are still rewritten, and the job's error says how many failed. Earlier auto lines stay, so the past keeps its shape. Other EXDATE lines are never touched; `X-HARBOUR-AUTO=CARE` lines belong to the care plan's drop-offs and pick-ups, which care rewrites ([care.md](care.md#the-plans-handoff-events)).
- **Without a term calendar:** `PATCH` or `POST` with `termOnly: true` answers `409` with "Choose the school holidays calendar first", linking to Settings › Week and holidays.

## Visibility

Every calendar has a level for each viewer. The levels are, in order: `hidden`, `busy`, `busy-place`, `titles`, `everything`.

**Viewers** are users, by id or by role: `user:<id>`, `role:adult`, `role:kid`, and the built-in viewer of the family page. The rules page names that viewer "The web".

**A viewer's level for an object:**

1. The owner sees `everything`.
2. Otherwise the first that applies:
   - the collection's rule for the user;
   - the collection's rule for the user's role;
   - the owner's default rule for the user, then for the role;
   - the built-in default below.
3. Per object:
   - with `leaveOut` on, an event that is `TRANSP:TRANSPARENT`, `STATUS:TENTATIVE` or `CLASS:PRIVATE`/`CONFIDENTIAL` is `hidden`;
   - without it, `CLASS:PRIVATE` and `CLASS:CONFIDENTIAL` cap the event at `busy`.
4. Role cap: a kid sees an adult's personal or work calendar at `busy` at most ("Kids always see busy for adults").

**Built-in defaults:**

| Collection | Other adults | Kids |
| --- | --- | --- |
| An adult's personal calendar | `titles` | `busy` |
| An adult's work calendar (`work`) | `busy` | `busy` |
| A kid's personal calendar | `everything` | `titles` |
| Family, meals, birthdays, public holidays | `everything` | `everything` |

A new work calendar starts with `leaveOut` on.

**What each level keeps** (the same for the API and DAV):
- **`busy`:** start, end and recurrence (DTSTART, DTEND or DURATION, RRULE, RDATE, EXDATE, RECURRENCE-ID), status and transparency, with the summary "Busy".
- **`busy-place`:** `busy`, plus the location reduced to `online` (a meeting link in the location, description or URL, or a conference property), `office` (any other location on a work calendar) or `out` (any other location elsewhere).
- **`titles`:** `busy-place` with the real summary, plus `for` and `car` (neither is private detail: they say who and whether the car is taken, not what or where). The place stays the category `online`, `office` or `out`, never the stored location; the family page reads it for "where".
- **`everything`:** the whole object.

**Endpoints:**

| Request | Who | Answer |
| --- | --- | --- |
| `GET /api/visibility/collections/{id}` | The owner; any adult for the family space | `{"collection", "leaveOut", "viewers": [{"viewer": "user:m4r4…", "label": "Mila", "members": ["m4r4…"], "level": "busy-place", "from": "rule" \| "owner-default" \| "default", "cap": "everything", "available": true}]}`, one row per viewer group: each other adult, Kids (`role:kid`), and the later rows with `available: false` |
| `PUT /api/visibility/collections/{id}` `{"leaveOut"?, "rules": [{"viewer": "role:kid", "level": "hidden"}, {"viewer": "user:m4r4…", "level": null}]}` | As above | `200` with the same shape. `null` removes a rule, so the default applies again. A level above a viewer's cap is stored and applied capped. Raises `ruleEpoch` |
| `GET /api/visibility/defaults`, `PUT` the same | The caller | The caller's own default rules, for all their collections (step 2): `{"rules": [{"viewer": "role:kid", "label": "Kids", "level": "busy"}]}`; `PUT` takes the same shape, with `null` removing a rule. Raises `ruleEpoch` on every collection of the caller's |
| `GET /api/visibility/preview?collection={id}&date=2026-11-10&viewers=user:m4r4…,role:kid` | The owner | `{"date", "columns": [{"viewer", "label", "instances": [...]}]}`. Each instance is `{objectId, start, end, allDay, summary, location, for, level}`, plus `notes` and `reminders` at Everything: the day's instances of that collection as each viewer sees them ("Tuesday 10 November, as each sees it"). A role viewer is previewed as its least-privileged member |

The visibility matrix test checks each level over this API, the range, preview and search answers, the realtime topics, and CalDAV.

## Search

`GET /api/calendar/search?q=…` searches summaries (at Titles and above) and descriptions and locations (at Everything) of the collections the caller can see, through FTS5, and answers `{"hits": [{object, next, last}], "next": "<cursor>"}`. Parameters:

| Parameter | Meaning |
| --- | --- |
| `when` | `upcoming` (events with an instance still to come, soonest first, each with `next`), `past` (events with an instance that has ended, latest first, each with its `last` instance and no `next`) or `all` (the default: best match first, with `next` and `last` where they exist) |
| `from`, `to` | Days (`YYYY-MM-DD`, the household's zone); only events with an instance in [`from`, `to`) are found, `to` being the day after the last. Either may be left out; `to` must be after `from` (`400`) |
| `limit` | Hits to a page, up to 100 (default 20) |
| `cursor` | The `next` of the previous page; it is empty on the last page. A cursor the search did not give is a `400` |

The search looks at the 500 best matches before it orders them by time, so a very broad word ends there. Past hits carry their last instance, found from the object's first start (or 20 years back). The query uses the full-text index with the span index range (`rangeStart`, `rangeEnd`) narrowing it, and a query-plan test asserts it. The calendar's search field uses it; a hit's event opens through `/calendar?date=…&event=…`.

## Realtime

| Topic | Payload | Delivered to |
| --- | --- | --- |
| `calendar/<collectionId>` | `{"collection", "modseq", "ruleEpoch", "changed": ["<objectId>"], "removed": ["<objectId>"]}`, or `{"collection", "ruleEpoch", "rules": true}` after a rule change | Clients whose user sees the collection at `busy` or above |
| `meals/*` | PocketBase's record events | By the record rules |

- **Throttling:** at most one message every 250 ms per collection; bursts are folded into one.
- **No data:** a message never carries event data. Clients fetch what changed through the API, so visibility applies once, in one place.
- **Birthdays** change with their cards: clients refresh them on `contacts/<bookId>` messages ([contacts.md](contacts.md#realtime)).
- **Public holidays** change with the country: a change sends `family/settings` to adults, and the next window the app asks for has the new days (its `version` moved).
- **Reconnects:** after a dropped connection (`PB_CONNECT` with a new client id), the client refetches its open windows, as Drift does.

## Errors

| Status | When |
| --- | --- |
| `400` | Invalid fields (`data.fields` maps each field to a message), a window over 62 days, a recurrence the server cannot expand, a collection name that does not match on delete |
| `403` | The caller may not write the collection |
| `404` | Not there, or not visible to the caller |
| `409` | Term time without a term calendar; deleting a collection that cannot be deleted (built-in `personal`, the family space, computed) |
| `412` | A stale `If-Match` on a whole-object change; `data.object` holds the current object |
| `503` | A write to a live-only connector calendar that its provider did not take; nothing was changed |
| `428` | A whole-object change without `If-Match` |
