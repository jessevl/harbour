# Care

Implemented in `backend/internal/care` (the store, the API and the Care calendar), `care/engine` (the pure computation of blocks, handoffs and the sick sheet, pinned by [`shared/care-vectors.json`](../../shared/care-vectors.json)), `care/model` (the types `visibility` redacts) and `push` (notifications). Care is native data, not iCalendar: places, plan rules, overrides, closures, handoffs, away days (helpers' and adults') and asks. Its blocks are **projected** into the read-only Care calendar for phones, and never written through it. Its drop-offs and pick-ups are the exception: the plan writes them as **ordinary events on the Family calendar**, which people then change like any event (The plan's handoff events, below).

**The rule.** Care is changed through `care` and nothing else. The Care collection is computed, like Dinners and Birthdays: a `PUT`, `DELETE` or `MOVE` into them over DAV is `403` (`DAV:need-privileges`), the API refuses writes to them like to any read-only collection, and the care tables have no record API rules, so PocketBase's record API cannot write them either. Every change below goes through an endpoint of this file, which recomputes and announces it.

Every endpoint needs a signed-in household member and starts with `household.Require`. Adults read and write everything. Kids read their own blocks and handoffs. A contact who holds care has no account and reads nothing (Contacts, below). Every answer that carries care data passes through `visibility` (Visibility, below). Errors use PocketBase's shape.

**Words used here.** Times are wall-clock `HH:MM` in the household's zone; dates are `YYYY-MM-DD`; `weekday` 1 is Monday. The **care day** runs from `day.start` to `day.end` with the two **halves** split at `day.midday` (08:00, 12:30 and 18:00 in the seed). A **block** is one child at one kind of care for a stretch of one day. A **leg** is one child's drop-off or pick-up; legs at the same time, of the same kind and by the same person are shown as one **handoff**. Care **kinds** come from [`shared/care-kinds.json`](../../shared/care-kinds.json): `school`, `pre`, `day`, `bso`, `helper-ours`, `helper-theirs` and `home`.

## Settings

`GET /api/care/settings` (adults) → `{"day": {"start": "08:00", "midday": "12:30", "end": "18:00", "weekdays": [1,2,3,4,5]}, "children": ["<kid id>", …], "termCalendar": "<collection id>" | ""}`. `PUT` the same (adults) replaces it. `children` are the kids who need care; a kid with any plan rule is added automatically. `termCalendar` is the household's term calendar ([calendars.md](calendars.md#term-time)); it is shown here because the plan's term time uses it.

## Places

```json
{
  "id": "pl4c3000000000a", "name": "De Rozenhoek", "kind": "school",
  "card": "urn:uuid:5f0b6c1e-0000-4000-8000-00000000d001",
  "children": ["n00r00000000000", "s3m00000000000a"],
  "hours": [{"weekdays": [1,2,4,5], "from": "08:30", "to": "15:00"}, {"weekdays": [3], "from": "08:30", "to": "12:30"},
            {"weekdays": [5], "group": "group 3", "from": "08:30", "to": "12:15"}],
  "closed": {"calendar": "<collection id>" | "", "termCalendar": true, "like": "", "days": [{"from": "2026-12-24", "to": "2027-01-01", "label": "Christmas"}] },
  "site": "", "collectsFrom": "", "group": "", "leader": "",
  "pickupNote": "the side gate", "mail": "administratie@rozenhoek.example", "invoicesTo": "",
  "extraDays": null, "nextClosed": {"from": "2026-11-20", "to": "2026-11-20", "label": "Study day"}
}
```

| Field | Meaning |
| --- | --- |
| `kind` | A care kind whose `placeKind` is true: `school`, `pre`, `day`, `bso` |
| `card` | The place's card in the Family book, when there is one (its phone and address come from there) |
| `hours` | Opening hours per weekday; a row with `group` applies to the children of that school group only. They fill Add care's times; blocks keep their own |
| `closed` | Where the closed days come from, all of them counting: `calendar` (a family-space calendar: an ICS feed connected with `for: "family"` ([connectors.md](connectors.md#connecting)), or a local calendar the adults fill), `termCalendar` (the household's term calendar), `like` (another place's closed days and its closures: "School holidays, as De Rozenhoek"), `days` (closed days entered by hand on the place, counted like its calendar's). Closures (below) add to them |
| `site` | Another place it sits in ("Pre-school group · at De Rozenhoek") |
| `collectsFrom` | After-school care that collects the children from that place: its blocks have no drop-off |
| `pickupNote` | Shown to whoever picks up ("De Rozenhoek, the side gate") |
| `mail` | Where "Tell … by mail" and "Ask …" mails go |
| `invoicesTo` | Where invoices are filed (free text) |
| `extraDays` | `null`, or `{"from", "to", "price"}`: the place offers extra days, with their hours and price in words. The plan and Add care show it |
| `nextClosed` | The next closed day or range from today, read-only |

| Request | Who | Answer |
| --- | --- | --- |
| `GET /api/care/places` | Adults, kids | The places; kids get `id`, `name`, `kind`, `card` and `pickupNote` |
| `POST /api/care/places` | Adults | `201` with the place |
| `PATCH /api/care/places/{id}` | Adults | `200` |
| `DELETE /api/care/places/{id}` | Adults | `204`; `409` while rules use it |
| `GET /api/care/places/{id}/closed?from&to` | Adults | `[{"from", "to", "label", "source": "calendar" \| "term" \| "like" \| "closure", "closure"?: "<id>"}]` |

## Closures

A **closure** is a closed day (or part of one) of a place that is not in its calendar: a study day, a strike, a day entered by hand.

```json
{"id": "cl0sur3000000aa", "place": "pl4c3000000000a", "from": "2026-11-20", "to": "2026-11-20", "times": null,
 "allGroups": true, "label": "Study day"}
```

`times` is `null` for whole days, or `{"from", "to"}` when only part closes (then only blocks overlapping it are removed). `POST /api/care/closures` (adults) → `201`; `DELETE /api/care/closures/{id}` → `204`.

## The plan

The plan is a set of **rules**, one per child, weekday and block:

```json
{
  "id": "ru1e000000000aa", "series": "s3r135000000001", "child": "p1m00000000000a", "weekday": 2,
  "kind": "pre", "place": "pl4c3000000000b", "people": [], "halves": ["am"], "from": "08:30", "to": "12:00", "follows": false,
  "weeks": "every", "start": "2027-01-04", "end": "2027-07-09", "termOnly": true,
  "drop": {"time": "08:25", "by": "m4r4000000000aa"}, "pick": {"time": "12:00", "by": "r1a0000000000aa", "state": "asked"},
  "draft": false
}
```

| Field | Meaning |
| --- | --- |
| `series` | Rules made together in Add care share it, so they are edited and shown as one ("Tue and Thu mornings") |
| `kind`, `place`, `people` | A place kind needs `place`; `helper-ours` and `helper-theirs` need `people`, all contacts of the Family book; `home` needs one adult in `people`. Care in our own home (`home`, `helper-ours`) has no `drop` or `pick`: a write that sends them has them left out (not refused), the plan writes no handoff events for those rules and a rule stored with them reads without them. `helper-theirs` keeps its handoffs |
| `halves` | The halves the person ticked: what the plan's grid shows and what the plan's grid counts. A full day is `["am", "pm"]` |
| `from`, `to` | The block's times. Add care fills them from the place's hours, or from the end of the block before and the end of the day |
| `follows` | The block starts when the child's previous block that day ends ("Wed at theirs, from 12:30"); without a previous block, at `from` |
| `weeks` | `every`, `A` or `B`. The week (Monday to Sunday, whatever the household's first day of the week) holding `start` is week A; weeks alternate from there |
| `start`, `end` | The dates it runs between, both included; `end` may be `null` |
| `termOnly` | Also skips the term calendar's closed days. A block at a place always skips that place's closed days |
| `drop`, `pick` | The usual handoffs: `null` (none: the child stays, or the place collects), or `{"time", "by", "minutes"?}` with `by` a person or `null` ("Who?") and `minutes` the length of its calendar event, an integer from 5 to 120 (left out, or 0: 15; anything else is `400` "lasts 5 to 120 minutes"). `state` is `asked` while a helper has not answered |
| `draft` | A saved draft (Save as a draft): shown in Plan, left out of everything else |

| Request | Who | Answer |
| --- | --- | --- |
| `GET /api/care/plan?date` | Adults | The usual week as of `date` (default today): `{"usual": {"<child>": [{"am": "school", "pm": "bso"} \| {"full": "day"}, …5]}, "weeks": "every" \| "ab", "careDaysPerWeek": 14, "helperDays": […], "nextAway": {…} \| null, "away": [{"id", "people", "from", "to"}], "places": [{"place", "children", "nextClosed"}], "rules": [rules], "drafts": [rules]}`. With A and B weeks, `usual` has `A` and `B`. A half with no care is left out (`{"am": "pre"}`; `{}` is a day with none), and a child whose rules start later has five `{}` |
| `POST /api/care/rules` `{"rules": [rule…], "draft"?: false}` | Adults | `201` with the rules and `{"asks": [ask…]}`. All rules get one new `series`. Refused with `409` and `data.clashes` when a rule's block would overlap another block of the same child on some date (unless `allowClash: true`) |
| `PATCH /api/care/rules/{id}` or `PATCH /api/care/series/{series}` | Adults | `200`. A change from a date on (`{"from": "2027-01-04", …}`) ends the old rules the day before and starts new ones, so the past keeps its shape. In a body `from` is that date when it looks like `YYYY-MM-DD` and the block's start time when it looks like `HH:MM` (`fromDate` always means the date); a series change keeps each rule's own weekday and child. `If-Match` with a rule's `updated` is checked on `PATCH /rules/{id}` (`412` when stale) |
| `PUT /api/care/series/{series}` `{"fromDate", "rules": [draft rule…], "allowClash"}` | Adults | `200 {"rules", "asks"}`. Replaces the series' rules from a date in one transaction: its rules end the day before `fromDate` (those that start on or after it go), the new rules start on `fromDate` in the same series (their `start` is set to it), the plan's events are written once, and a helper is asked for each new helper day as `POST /rules` does (not for a day the old series already gave her). One-day changes on later dates stay where the date still has a leg of the same child, weekday and kind (the calendar's changed occurrences follow the day; marks and swaps move to the new rule) and go otherwise. `409` with `clashes` as `POST /rules`, the series left out of the check; `404` for an unknown series. `?dryRun=1` writes nothing and answers `{"changed": n}`, the number of hand-changed drop-offs and pick-ups on later dates that would go |
| `DELETE /api/care/rules/{id}`, `DELETE /api/care/series/{series}?from` | Adults | `204`; with `from`, ends them the day before instead; hand-changed marks on later dates go with it. `?dryRun=1` writes nothing and answers `200 {"changed": n}`: the changed drop-offs and pick-ups (people or times changed by hand, in the calendar's changed or deleted occurrences too) on dates from `from` on that go |
| `POST /api/care/preview` `{"rules": [draft rule…], "series"?, "fromDate"?}` | Adults | With `series` (and `fromDate`) that series is left out of the plan from that date on, so the preview shows the result of a replacement, not old and new side by side. The child's first week on or after the earliest `start`, with the drafts in: `{"week", "blocks": [{"date", "kind", "from", "to", "new"}], "taken": [{"weekday", "am", "pm"}], "halvesPerWeek", "minutesPerWeek", "clashes": [{"date", "with": "<rule id>"}], "asks": [{"to", "kind": "rule", "weekdays", "handoff", "time", "from"}]}` (the live preview) |

**Next away.** `nextAway` is the next stretch of days helpers are away: `{helpers, from, to}` (the helpers among the stretch's people), or `null`; an adult's away days are not in it. **Away.** `away` lists every stretch of away days that ends on or after `date`, whoever is away (helpers and adults, in household order), by first day: the plan's Away card, with each row's `id` for `DELETE /api/care/away/{id}`.

**Asked on save.** When a rule's `drop` or `pick` names a contact who does not already hold that leg in the plan, saving it (not a draft) creates an ask to that contact (Asks, below) and the leg shows `state: "asked"` until they answer. A Yes clears `state`; an I can't sets `by` to `null` ("Who?") and tells whoever saved the rule.

## How the week is built

`care/engine` computes everything below from the stored rows; nothing it computes is stored. It is pure (no database, no clock: "today" is an input) and `shared/care-vectors.json` pins it case by case.

**Blocks**, for each child and date:

1. Take the rules that run on that date: the weekday matches, `start <= date <= end`, the A or B week matches, not a draft.
2. Remove a rule's block when its place is closed that date (the place's calendar, the term calendar when `closed.termCalendar`, the `like` place's closed days and closures, closures; a closure with `times` removes only overlapping blocks), when `termOnly` and the term calendar is closed, or when its people are all away (`helper_away`, which holds helpers' and adults' away days).
3. Apply overrides of that date and child, in creation order: each removes the rules in `replaces` and adds its `block` when it has one.
4. Resolve `follows`: in order of `from`, a following block starts at the end of the child's previous block that day, if it has one.
5. Order the child's blocks by start.

**Handoffs**, for each date:

1. **Legs** come from the day's blocks: a block's `drop` (when not `null`) is a drop-off at the block's place or kind at its time; its `pick` likewise. A block of a place with `collectsFrom` has no drop-off. Leg keys: `r:<rule>:<date>:drop|pick`, `o:<override>:<date>:drop|pick`.
2. **Stored handoffs** add legs of their own (`x:<handoff>:<date>`): a pick-up for an event ("Tim from Oma's to football"), made by hand or by the plan. They may repeat weekly. A stored pick-up of a child **removes that child's later pick-up legs** that day: the child has left care.
3. **Marks** change legs: a person (`by`), a time, and a state (`asked`, `yes`, `no`, `done` with `at` and `doneBy`).
4. A leg whose person is away that day (a contact or an adult) becomes `by: null`, unless it is done.
5. Legs with the same time, kind and `by` (`null` included) merge into one handoff. Its `children` are in household order, its `at` lists the places or kinds in the order of its children, without repeats.
6. Handoffs are ordered by time, then drop-offs first, then by their first child.

**The helpers row**: for each group of helpers that share rules ("Oma and Opa"), per date `free`, `away`, or `busy` with an entry per kind: its earliest start and its children, sorted by start then household order.

**The status line**: `children` (who needs care), `careDays` (child-days with a block whose kind has `careDay`), `openHandoffs` (handoffs with `by: null`, by date and time: "Every handoff has someone, except Wed 16:45").

## Reading the week

The week has no page of its own: the calendar draws it (bands in the children's lanes and the all-day row, the care day in the side panel; [calendars.md](calendars.md#care-in-the-calendar)) from these answers.

`GET /api/care/week?from=2026-11-09` (adults; kids get their own child only) →

```json
{
  "from": "2026-11-09", "to": "2026-11-15", "version": "c4r3…",
  "children": [{"id", "name", "group": "group 5"}],
  "days": [
    {"date": "2026-11-09",
     "blocks": [{"key": "2026-11-09/n00r…/0830", "child", "kind": "school", "place": "pl4c3…", "people": [], "from": "08:30", "to": "15:00",
                 "halves": ["am"], "label": "", "where": "", "event": null, "rule": "ru1e…", "override": null, "reason": null, "state": null}],
     "handoffs": [{"legs": ["r:ru1e…:2026-11-09:drop", "…"], "time": "08:25", "kind": "drop", "by": "j3ll3…", "children": ["n00r…", "s3m0…"],
                   "at": ["pl4c3…"], "where": "", "event": null, "state": "open" | "asked" | "set" | "done", "doneAt": null}],
     "helpers": [{"helpers": ["r1a0…", "h3nk…"], "state": "busy", "entries": [{"kind": "helper-ours", "from": "12:00", "children": […]}]}]}
  ],
  "away": [{"date": "2026-11-14", "people": ["j3ll3…"]}],
  "status": {"children": 3, "careDays": 14, "openHandoffs": [{"date": "2026-11-11", "time": "16:45"}]}
}
```

`from` is moved back to the household's first day of the week (its Monday, or its Sunday when `weekStart` is `sunday`, [household.md](household.md#the-household)); `days` holds the care weekdays (`day.weekdays`) of those seven days. `away` holds every day of the seven (care weekday or not) on which adults are away, with those adults in household order; helpers are in each care day's helpers row. A kid gets `away` too (the calendar says "Jelle away" to them), a helper an empty list. `version` is a stamp of every input of the week (the care tables, the household, the people, the calendars and the adults' events at the caller's level, the date and the caller); it is also the `ETag`, answered before the week is loaded, and `If-None-Match` answers `304` as the calendar range does. A block's `key` (`<date>/<child>/<HHMM>`) is stable while its start is. `GET /api/care/day?date` is the same for one day, with each block's panel:

```json
{"panel": {"<block key>": {"drop": {"time", "by"}, "pick": {"time", "by"}, "group": "Egeltjes", "leader": "Fenna"}}}
```

The panel has no bag list: Harbour keeps no lists, so there is no "In the bag" row.

## The plan's handoff events

The plan writes its drop-offs and pick-ups on the Family calendar (`care.Service.SyncPlanEvents`, `care/plansync.go`). It runs after every care write (before the realtime `care` message), and every night at 03:23. It is idempotent: with nothing changed it writes nothing.

- **Siblings share one series.** The legs of the same kind, person, place, time and length on a weekday are one item for all the children in them, and the weekdays with the same children make one weekly event: "Pick up Nina and Tim" on Thursdays at 17:30 for Jelle (`RRULE:FREQ=WEEKLY;BYDAY=TH;UNTIL=<the rule's end>`), `DTSTART` the first such day, as long as the rule's `minutes` (15 when left out). Where one child's rule starts or ends ("from a date on"), the series ends and the children who stay go on in a series of their own, so the past keeps its shape. A stored handoff is a series of its own (weekly, or one day); one-off changes that bring a handoff (a swap, an extra day, the sports day) are a single event on their day, shared by siblings the same way.
- **Text.** `SUMMARY` "Drop off Nina" / "Pick up Nina and Tim" (a stored handoff for two children), `LOCATION` the place's name (a one-off's `where`), `X-HARBOUR-FOR` the person (absent for "Who?": an open event), `X-HARBOUR-HANDOFF:DROP|PICK`, `X-HARBOUR-CHILDREN` the children, `X-HARBOUR-CARE-PLAN` the legs it does without their date (`r:<rule>:pick`, `x:<handoff>`, `o:<override>:drop`) with `X-WRITTEN`, a fingerprint of what the plan wrote. The UID is `care-plan-` and a hash of the legs and the first day; the href is the UID with `.ics`.
- **A day with fewer children.** On a day some of the series' children are not in it (ill, a closure for one group, a stored pick-up that ends one child's day), that day's occurrence is an override with `X-HARBOUR-CARE-PLAN;X-PART=TRUE` listing that day's legs, its own `X-HARBOUR-CHILDREN` and title ("Pick up Tim"), rewritten on every run; when all are back it goes (or keeps only what a person changed).
- **A split day.** A care write that gives one child's leg a person or time alone that day (the care day panel, a contact's Yes for one child) takes that leg off the day's occurrence into a single event of its own, `X-HARBOUR-CARE-PLAN;X-SPLIT=<date>` with the legs it holds ("Pick up Tim" for Mila). Runs keep it while its date and legs exist; its own later changes stay. A change to the whole occurrence (the calendar, or marks with the same person and time on all its legs) changes it for all the children.
- **Days the care does not happen** (closed days, term time, the other week of A and B weeks, a stored pick-up that ends the day early, a sick day) are `EXDATE;X-HARBOUR-AUTO=CARE` lines, rewritten on every run (to 400 days ahead).
- **People's changes stay.** Moving one occurrence, resizing it, changing its person or deleting it is an ordinary override or `EXDATE` through the calendar or a phone (the calendar takes such changes from adults only, one day at a time: [calendars.md](calendars.md#changing-an-event)). An occurrence keeps the length a person gave it; one that was not resized follows the rule's `minutes` when they change. A run keeps every override and deleted day whose date is still a day of the series; a plan change "from a date on" ends the old rule and starts a new one, so the old series gets an `UNTIL` and the new one starts, and a one-off change after the change date moves into each new series of the same kind that has that day and whose children it had (keeping its own time if it was moved, else taking the new time); one that covered only some of a new series' children that day becomes a split day (above). The master's fields are rewritten only when the plan's fingerprint changes, so a change to the whole series stays until the plan itself changes.
- **Away days.** From today on, an occurrence whose person is away that day is written without `X-HARBOUR-FOR` (open, "Who?", in the calendar as in care) and with `X-HARBOUR-AWAY:<that person>`; when their away days are removed the next run puts them back in `X-HARBOUR-FOR` and drops the line. Someone who takes the open day meanwhile keeps it (the line goes). Past days are left as they were written.
- **Read back.** Every read of care (the week, the day, Today, the sick sheet) reads the plan events of its window: each occurrence gives its legs that day's person and time, and a deleted day leaves its legs out. A care write that names a person or time for a day (I'll do it, a helper's Yes, the sick sheet's move) is written onto that day's occurrence by the next run, and the mark keeps only its state.

## Changing a day

| Request | Who | Answer |
| --- | --- | --- |
| `POST /api/care/overrides` `{"date", "child", "reason": "extra" \| "event", "replaces": [rule ids], "block": {…} \| null}` | Adults | `201`: a one-off change (an extra day, a sports day that ends early). `409` with `data.clashes` on overlap |
| `DELETE /api/care/overrides/{id}` | Adults | `204`; a swap's pair goes with it |
| `POST /api/care/swap` `{"child", "rule", "from": "2026-11-16", "to": "2026-11-17", "replaces"?: [rule ids]}` | Adults | `201`: Swap this day. Two overrides (`reason: "swap"`, paired): the block leaves `from` and lands on `to` with the same times and handoffs, replacing `replaces` there. Swaps are unlimited. The answer is `{"overrides": [two]}`. `409` with `data.clashes` when it would overlap a block it does not replace |
| `PATCH /api/care/handoffs` `{"legs": [keys], "by"?: id \| null, "time"?: "HH:MM"}` | Adults | `200` with the day: marks for each leg (I'll do it, change the time, set "Who?"); the person and time go onto the day's plan event (above) |
| `POST /api/care/handoffs` `{"date"? \| "weekday"+"start"+"end"?, "time", "kind", "children", "by", "event"?}` | Adults | `201`: a stored handoff (an event's pick-up). Weekly ones repeat on `weekday`. It becomes a Family calendar event (above) |
| `DELETE /api/care/handoffs/{id}` | Adults | `204` |
| `POST /api/care/handoffs/done` `{"legs": [keys], "at"?: RFC 3339}` | Adults | `200`: the check-in ("I have them"; no screen offers it, only a check-in kept in a phone's queue sends it). `doneAt` is `at` when the phone sent one (a check-in kept offline), else now; `at` must lie within the last 12 hours and not in the future (a minute of clock skew is allowed), else `400` on `at`. `doneBy` the caller. Tells the parents once: a repeat of a check-in the caller already holds does not tell again |
| `DELETE /api/care/handoffs/done` `{"legs"}` | Whoever checked in, adults | `204`: undoes it |

### Sick days

`GET /api/care/sick?child&date` (adults) → `{"blocks": [the child's blocks that day], "options": [{"kind": "helper", "helpers", "selected": true, "facts": [{"kind": "free-until", "time": "12:30"}]}, {"kind": "adult", "person", "facts": [{"kind": "meetings", "count", "starts"}] \| [{"kind": "office"}]}], "moves": [the child's handoffs that day], "mail": {"template": "sick", "to", "subject", "place"} \| null}`.

- **Options:** helper groups free at the first block's start come first (`free-until`: their first block or leg that day); then each adult: a plan `home` block that weekday first, then fewest busy hours, then household order. Facts read their events at the viewer's level: `meetings` (busy timed events), or `office` instead when every one of their busy events is placed at the office (the `busy-place` category). The first option is `selected`.
- `POST /api/care/sick` `{"child", "date", "stays": {"kind": "helper", "helpers"} \| {"kind": "adult", "person"}, "tellPlace": true, "move": true}` (adults) → `201` with `{"day": <the day>, "ask"?, "draft"?: "<id>" or "mailto"?: "mailto:…", "drafts": [one per place]}`:
  1. A sick override replaces the child's blocks at places that day with one block from the first block's start to the last one's end: `home` with the adult, or `helper-ours` with the helpers in `state: "asked"` and an ask to them.
  2. With `move`, the child's legs go with the replaced blocks. Without it, each leg held by someone other than the stayer is kept as a stored handoff.
  3. With `tellPlace`, a prepared mail to each place (template `sick`) for reading before it goes ("The mail is ready to read before it goes").
  4. A sick day is never a swap.
- Until the helpers answer, the block stays `asked`; an I can't leaves it so and tells the asker.

## Contacts

Someone who looks after the children and has no account is a **contact**: a person card of the Family book, named in the care by the card's UID (the bare lower-case UUID, without `urn:uuid:`). A rule's `people`, a handoff's `by`, a leg's mark, an override's block, an ask's `to` and away days may name one; the engine still calls them helpers (`helper-ours`, `helper-theirs`, the helpers row), and the screens call them **Family who help**. A contact never signs in and has no page: Harbour mails them the asks (below), each with links to answer without signing in (`/answer/<token>`).

`GET /api/care/contacts` (adults and kids) → `[{"id", "name", "email"}]`: the Family-book cards the care names anywhere (so a screen can write their names), with the address Harbour mails (`""` when the card has none). An id that is no person card of the Family book, or is the `urn:uuid:` form of one, is `400` wherever the care takes a person.

**Where a notice is mailed.** To the card's preferred address (else its first), read from the card when the notice goes, so a card edited or deleted since never leaves a stale address in use. A contact whose card has no address is simply not mailed: the ask stands, its `sent` says `none`, and the screens say so ("has no e-mail address in the Family book, so Harbour cannot mail them").

### Away days

Away days are for everyone who does drop-offs and pick-ups: contacts and adults. `POST /api/care/away` `{"people": [ids], "from", "to"}` (`helpers` is the older name of `people` and still read) → `201` `{"id", "people", "from", "to"}`: an adult for any adults and contacts (themself included; the plan's Away card). Kids have no away days (`400` "must be adults of the household or contacts in the Family book", as for a person named twice or nobody). `DELETE /api/care/away/{id}` → `204` (adults).

On an away day the person's legs are `by: null` ("Who?", rule 4 above), the plan's handoff events say so too (below), the sick sheet does not offer an adult who is away to stay home, and the calendar's dinner row counts them out ([calendars.md](calendars.md#dinners)).

### Asks

An **ask** is a question to one or more contacts, answered by the first of them:

```json
{"id": "q000000000000aa", "from": "j3ll3…", "to": ["r1a0…", "h3nk…"], "kind": "sick" | "rule" | "handoff",
 "date": "2026-11-20", "children": ["n00r…", "s3m0…"], "text": "Can you pick up Tim at 16:45 on Wednesday 11 November?",
 "proposal": {…}, "state": "asked" | "yes" | "no" | "withdrawn", "answeredBy": null, "answeredAt": null,
 "sent": [{"to": "r1a0…", "via": "push" | "mail" | "none", "at"}]}
```

| Request | Who | Answer |
| --- | --- | --- |
| `GET /api/care/asks?state=asked` | Adults | The asks |
| `POST /api/care/asks` `{"to", "kind": "handoff", "legs", "text"?}` | Adults | `201`: "Ask Opa" on a handoff. Sick and rule asks are made by their own endpoints |
| `DELETE /api/care/asks/{id}` | The asker, adults | `204`: withdrawn |

`text` is made by the server in the household's words ("Can you pick up Tim at 16:45 on Wednesday 11 November?", "Can you pick up Pip from the Pre-school group on Tuesdays and Thursdays at 12:00, from 4 January?").

**Answering from e-mail.** A contact gets the ask by mail (Notifications), with two links, `…/answer/<token>?a=yes` and `?a=no`. `GET /api/care/answers/{token}` (no sign-in) → `{"text", "from": {"name"}, "state", "answers": ["yes", "no"]}`, or `404` when the token is unknown, used or past the ask's date. `POST /api/care/answers/{token}` `{"answer"}` → `200`. The token is 32 random bytes, base64url, one per ask and contact; only its SHA-256 is kept. It works once, and is rate limited like invitations.

## Prepared mails

Telling a place someone is ill makes a **draft** in the caller's mail account through `mail` ([mail.md](mail.md)), so the person reads it before it goes. The answer is `{"draft": "<id>"}` and the app opens it in Compose. Without a mail account the answer is `{"mailto": "mailto:…?subject=…&body=…"}`. The words are templates in `care/mailtext.go`, in English, with the household's names:

| Template | Subject | Body |
| --- | --- | --- |
| `sick` | "Pip is ill today" (or "…on Thursday 12 November") | "Hello De Berkhof,\n\nPip is ill and will not come today, Wednesday 11 November.\n\nKind regards,\nJelle" |

## The Care calendar

The Care calendar is a computed collection of the family space (`slug: "care"`, `computed: "care"`, `source: "computed"`), made by the migration with the others. Phones find it at `/dav/calendars/<user>/care/` (read-only; [dav.md](dav.md)). The web calendar does not show it as events: it draws the same blocks as bands from the week answer, and has no Care toggle.

- **Window.** From 14 days back to 120 days ahead of today, so the token changes once a day as well as on every change.
- **Objects.** One VEVENT per block, each its own object. The drop-offs and pick-ups are events on the Family calendar (The plan's handoff events, above), not here.

| | Block |
| --- | --- |
| `UID` | `urn:harbour:care:block:<date>:<child>:<HHMM>` |
| href | `care-<date>-<child>-<HHMM>.ics` |
| `SUMMARY` | "Nina · School", "Pip · Oma at ours", "Pip · Home with Jelle"; a label wins ("Nina · Sports day") |
| `DTSTART`, `DTEND` | The block's times with `TZID` of the household's zone |
| `LOCATION` | The place's name (or `where`) |
| `TRANSP` | `TRANSPARENT` |
| `X-HARBOUR-FOR` | The child |
| `X-HARBOUR-CARE-KIND` | The kind's `ical` value |
| `CATEGORIES` | `Care` |

- **ETags** are hashes of each object's inputs; the collection's token is `c.<hash of the window's inputs>` like the other computed collections ([dav.md](dav.md#sync-tokens-and-etags)), so a phone refetches only what changed.
- **Per viewer.** The objects pass through `visibility` like any calendar data (Visibility, below): a kid gets their own blocks.
- **In the app.** `/api/calendar/range` lists its instances like those of any calendar collection when the caller asks for it (`collections` holds its id), with `readOnly: true`; the status line does not count them (computed).

## Notifications

`push` sends a notification to a person: by web push to each of their subscriptions, else by e-mail. What is sent:

| When | To | Words |
| --- | --- | --- |
| An ask is made | Each contact in `to` (mail only) | Its `text`, with Yes and I can't |
| An ask is answered | The asker | "Oma said yes: Nina and Tim on Friday 20 November" |
| A check-in | The adults, except the one who checked in | "Mila has Nina and Tim, 12:34" |

**Web push** (the key, the payload, the subscriptions and what each device chooses to be told) is described in [push.md](push.md). A subscription that did not choose care is not told these, and a person whose devices all left care out gets the e-mail below.

**E-mail** goes to a contact with an address (contacts have no push), and to a person with an address and no subscription, always from the Home mailbox and sent at once with no Undo ([mail.md](mail.md)); only when there is no Home mailbox does it go from the asker's account, and without either, nothing is sent and the ask's `sent` says `none` ("Not sent: no mail account to send from"). Asks to helpers carry the answer links.

Until mail's sender exists push hands the notice to a `push.Mailer`; none is wired outside fake mode, so the ask's `sent` says `none` there. The fake push service of fake mode is in [push.md](push.md#fake-mode).

## Visibility

Care has its own redaction in `visibility` (`RedactCare`), used by every exit below:

| Viewer | Sees |
| --- | --- |
| Adult | Everything |
| Kid | Their own blocks and the handoffs they are in, with people's names; places' names and pick-up notes. No asks, other children |
| Family page | Under the person at the screen: for an adult the day's blocks (child, kind, times, label) and handoffs with people's names; for a kid their own; never asks, the helpers row or why a block is there |

The exits: `GET /api/care/week`, `day`, `plan`, `sick`, `asks`, `contacts`, the `care` realtime topic, the Care calendar over DAV and in `/api/calendar/range`, push and e-mail. Each declares itself with `visibility.Exit`, and the matrix test runs them for Jelle, Mila, Nina, Tim, Rie, Hans, an anonymous caller and the family page and a sitter link. Ways read other people's events at the viewer's level (a parent's meetings are counted, never named, below `titles`).

## Realtime

| Topic | Payload | Delivered to |
| --- | --- | --- |
| `care` | `{"version", "from", "to"}`: the dates whose care changed | Adults; kids when the dates touch their blocks |
| `care/asks` | `{"id", "state"}` | Adults |

No message carries care data; clients refetch the week or the day.

## Errors

| Status | When |
| --- | --- |
| `400` | Invalid fields (`data.fields`): a kind without its place or people, `to` before `from`, halves that do not match the times, a weekday outside the care days |
| `403` | Kids writing; any write into the Care calendar |
| `404` | Not there, or not visible to the caller |
| `409` | A clash (`data.clashes`), an answered ask, a place still in use |
| `412` | A stale `If-Match` on a rule or override (both carry `updated`) |

### People who leave

When a person is deleted from the household, their drop-offs and pick-ups from today on become open ("Who?"): rules (a rule that began earlier ends yesterday and a copy without them starts today), one-off blocks, stored handoffs and day changes. Days before today stay as they were, and the plan's events are written once afterwards.
