# Family

Implemented in `backend/internal/family` (the Today engine behind the family home page, Plan dinner's dish suggestions, the family settings), over `calendar` and `visibility`. Dinners as rows are in [calendars.md](calendars.md#dinners).

Harbour has no lists, tasks or chores: groceries are planned elsewhere, and tasks and chores live in Drift. A task found in mail goes to Drift with Add to Drift ([mail.md](mail.md#add-to-drift)).

Every endpoint needs a signed-in household member and starts with `household.Require`. Every answer that carries calendar data passes through `visibility` for the caller. Times and errors follow [calendars.md](calendars.md).

## Plan dinner

Dinners are the `meals` rows ([calendars.md](calendars.md#dinners)): one dinner a day with a dish, who cooks or picks, "anyone" for leftovers, or no cooking with a reason ("At Oma's"). "Plan dinner" fills an open day: the dinner row's dashed cell, Meals (its rows and its pane's Without a dinner) and the family home page's question open the meal editor on that day, and the editor suggests dishes the household made before.

`GET /api/family/dishes?q=pum&limit=8` (adults and kids):

```json
[{"dish": "Pumpkin soup", "last": "2026-10-20", "times": 3}]
```

Dishes are read from the `meals` rows (planned dinners count, so a dish planned for next week is offered), matched case-insensitively from the start of any word, most often made first, then most recently. `limit` is 1 to 20 (default 8); an empty `q` lists the most frequent.

## Today

Where everyone is, the day's timeline, dinner and the open question. It has no endpoint of its own: the family home page (`GET /api/home`, [sharing.md](sharing.md)) is built from it. Its answer for a day (a date in the household's zone, today by default), before the family page shapes it:

```json
{"date": "2026-11-09", "tz": "Europe/Amsterdam", "version": "t9e2…",
 "headline": "All four out by 08:30",
 "people": [
   {"user": "j3ll30000000000", "where": {"kind": "home", "label": "Home", "until": null}},
   {"user": "m4r40000000000a", "where": {"kind": "office", "label": "Office", "until": "17:30"}},
   {"user": "n00r0000000000a", "where": {"kind": "place", "label": "School", "until": "15:00"}}],
 "timeline": [{"key": "…", "object": "…", "start": "2026-11-09T09:00:00+01:00", "end": "2026-11-09T12:00:00+01:00", "allDay": false,
               "summary": "Deep work", "for": ["j3ll30000000000"], "lanes": ["j3ll30000000000"], "location": "", "car": false,
               "level": "everything", "hue": "blue"}],
 "dinner": {"id": "m3al000000000a1", "dish": "Pasta pesto", "cook": "j3ll30000000000", "verb": "cooks", "anyone": false, "noCooking": false, "reason": ""},
 "dinnerTime": "18:00",
 "question": {"kind": "dinner", "text": "Nobody cooks on Saturday yet", "date": "2026-11-14", "action": "plan-dinner"}}
```

**People** are the household's adults and kids (helpers come with care), each with where they are at the moment of the request (for today) or at 09:00 (another date). `where` is derived from what the caller may see:

1. A timed event in progress (or, before 09:00, the first timed event of the day before 12:00) for that person, by `lanes`:
   - at `everything`: `kind` `place` with the event's place card name (when the caller may read the card), or the first part of its `LOCATION` before a comma, else the event's title, as `label`;
   - at `titles` or `busy-place`: `kind` `online`, `office` or `out`, the coarse place of [calendars.md](calendars.md#visibility), labelled "Online", "Office", "Out"; an instance at `titles` whose event has no location carries no coarse place and reads as `busy`;
   - at `busy`: `kind` `busy`, "Busy".
   `until` is the event's end time.
2. Otherwise an all-day event with a place (an office day), the same way, with `until` null.
3. Otherwise `kind` `home`, "Home".

A kid's "School" comes from a School event in the Family calendar; a care block in progress comes first (`kind` `place`, the block's label, `until` its end): the same rule, and the viewer's own care redaction.

**`dinnerTime`** is the household's dinner time, `HH:MM` ("18:00" when none is set), so the dinner row can show when it is on, planned or not. **`headline`** is "All N out by HH:MM" when every person listed is somewhere other than home before 12:00, with the latest of their first starts; else `""`. **`timeline`** holds the day's instances as `GET /api/calendar/range` does, for the caller. **`dinner`** is the day's meal or null. **`question`** is the first of:

1. a handoff nobody has, today or tomorrow;
2. a finding offered today in the caller's mail, oldest first (`kind` `finding`, `action` `open-mail`);
3. the next day in the coming 7 without a dinner (`kind` `dinner`, `action` `plan-dinner`), adults only;

or null. Cancelled instances are left out of the timeline. `version` is a hash of the answer (so a place that changes with the clock changes it); a `date` that is not a date is a field error, which `GET /api/home` answers with `400`.

### Kids' Today

Kids see their own day and dinner, never the adults' mail or work calendars. For a kid:

- `people` lists everyone, with adults' `where` at the kid's level (busy for adults' personal and work calendars, so at most "Busy");
- `timeline` holds only instances whose `lanes` include the kid (their own events, events for them, Family items for everyone);
- `question` is always null.

The visibility matrix covers the engine for every viewer through `GET /api/home`.

## Family space settings

Settings › Week and holidays: the term calendar, the dinner time, the first day of the week and the country of the public holidays.

| Request | Who | Answer |
| --- | --- | --- |
| `GET /api/family/settings` | Adults | `{"termCalendar": "<collection id, built-in id or ''>", "dinnerTime": "18:00", "weekStart": "monday", "calendars": [{"id", "name", "builtin", "until"?}], "country": "NL", "countries": [{"code": "BE", "name": "Belgium"}, …], "version": "…"}`. `calendars` are what may be the term calendar: Family-space and the caller's own local calendars, then the built-in school holidays (`builtin: true`, `until` the last day the shipped data covers): `{"id": "builtin:school-nl-midden", "name": "School holidays · Netherlands, region midden", "builtin": true, "until": "2030-08-25"}` and the same for `noord` and `zuid`. `country` is the country of the public holidays, `""` for none; `countries` are those Harbour has rules for (Belgium, Germany, Netherlands) |
| `PATCH /api/family/settings` `{"termCalendar"?, "dinnerTime"?, "weekStart"?, "country"?}` | Adults | `200` with the settings. A new `termCalendar` enqueues the `term-exdates` job ([calendars.md](calendars.md#term-time)); a new `dinnerTime` changes the Dinners calendar's version; a new `weekStart` (`monday` or `sunday`) is also announced on the `household` topic with the household, which every member receives; a new `country` changes the Public holidays calendar ([calendars.md](calendars.md#public-holidays)). `400` with the field for a calendar the caller may not use, a built-in id that is not one of the three, a time that is not `HH:MM`, another first day, or a country not in `countries`; `""` as the country means none |

These are the household's `settings.termCalendar`, `settings.weekStart` (absent is Monday) and `settings.country` (other keys of `settings` are kept) and its `dinnerTime`; `PATCH /api/household` stays admin-only for the name and zone. A household that never chose a country has no `country` key and gets the country of its zone (Europe/Amsterdam is NL, Europe/Brussels BE, Europe/Berlin DE, any other zone none); choosing one stores its code, and none stores `"none"`, so a later zone change no longer moves it.

## Realtime

| Topic | Payload | Delivered to |
| --- | --- | --- |
| `family/settings` | `{"version": "…"}` | Adults |
| `meals/*` | PocketBase's record events | As the record rules |

Today has no topic of its own: its inputs already have one (`calendar/<id>`, `meals/*`, `family/settings`, and `mail/<account>`). The app refetches them conditionally when one of those arrives.

## Errors

| Status | When |
| --- | --- |
| `400` | Invalid fields (`data.fields`): a dinner time that is not `HH:MM`, a `weekStart` other than `monday` or `sunday`, a term calendar the caller cannot use, a `limit` out of range |
| `403` | The caller's role may not do this |
| `404` | Not there |
