# The family home page

Implemented in `backend/internal/family` (the family home page, built on Today; [family.md](family.md)). The family home page is a route of the app at `/home`. It shows household data to someone other than the person signed in, so it reads it as a **viewer of its own** in `visibility`: `family-page`. (The calendar links of [calendars.md](calendars.md) live in `backend/internal/share`.)

## The family home page

The family's day on any laptop at home: where everyone is, the day's timeline, dinner and the next open question. It is for signed-in adults (the page shows a kid's day too). It lives at `/home`, outside the app's shell.

`GET /api/home?date=2026-11-09` → the shape of Today ([family.md](family.md#today)), read for the family page:

```json
{
  "date": "2026-11-09", "tz": "Europe/Amsterdam", "version": "h0m3…",
  "people": [
    {"user": "j3ll30000000000", "where": {"kind": "home", "label": "Home", "until": null},
     "next": {"start": "2026-11-09T09:00:00+01:00", "summary": "Deep work", "allDay": false, "with": null}},
    {"user": "m4r40000000000a", "where": {"kind": "office", "label": "Office", "until": null},
     "next": {"start": null, "summary": "Office", "allDay": true, "with": null}},
    {"user": "n00r0000000000a", "where": {"kind": "place", "label": "School", "until": "15:00"},
     "next": {"start": "2026-11-09T16:30:00+01:00", "summary": "Swimming", "allDay": false, "with": "m4r40000000000a"}},
    {"user": "s3m00000000000a", "where": {"kind": "place", "label": "School", "until": "15:00"},
     "next": {"start": null, "summary": "School", "allDay": false, "until": "15:00", "with": null}}
  ],
  "timeline": ["…Today's timeline items…"],
  "dinner": {"dish": "Pasta pesto", "cook": "j3ll30000000000", "verb": "cooks", "anyone": false, "noCooking": false, "reason": ""},
  "question": {"kind": "dinner", "text": "Nobody cooks on Saturday yet", "date": "2026-11-14", "action": "plan-dinner"}
}
```

- **What it is built from.** `family`'s Today ([family.md](family.md#today)), computed for the `family-page` viewer instead of the caller. The viewer sits under the signed-in person (`visibility.FamilyPage`): every level, and every leave-out and private-event rule, is the lower of the family page's and the person's own, so a kid at the family laptop never sees more than in their own app. Today's `headline` and `dinnerTime` are left out. Mila's Deep work, say, reads "Busy" on Nina's screen and "Deep work" on Mila's.
- **`people`** are Today's: adults and kids in household order with `where`. **`next`** is added here: the person's next timed item from now, else their care block until it ends ("School till 15:00"), else their all-day place; `with` is the person who takes them when a care handoff does ("Swimming 16:30 · M"). A summary the family page may not see reads "Busy". The care block carries `until` (HH:MM) and a null `start`; both it and `with` come from care's day answer for the family-page viewer (`care.Service.Days`, redacted under the person at the screen: a kid's screen shows only their own blocks and legs). `with` is the person doing the child's pick-up or drop-off within 90 minutes before the item (or at the block's end), `null` when nobody does yet. A timed item beats the block; "home with a parent" is not a block to show. Today's `where` puts the care block first: "School" until 15:00 (the same rule as events: in progress, or before 09:00 the first block before noon).
- **`question`** is Today's, by the adults' rules ([family.md](family.md#today)): an unanswered handoff today or tomorrow first, then a mail finding offered today, then the next day of the coming 7 without a dinner. It is null for kids. Answering it opens the app.
- **`version`** is the answer's `ETag`; `If-None-Match` answers `304`. The page refreshes on the `care`, `calendar/<id>` and `meals/*` realtime messages it may receive, and every 5 minutes.


## Visibility

| Viewer | Built-in level | Set in |
| --- | --- | --- |
| `family-page` | Family space `everything`; an adult's personal calendar `titles`; work calendars `busy`; a kid's `titles`; care as in [care.md](care.md#visibility) | Who sees your events, "The web" row |

The row is shown in Who sees your events; its rules use the viewer `family-page` ([calendars.md](calendars.md#visibility)). Someone without an account is a contact of the Family book, who is mailed the asks and sees nothing of Harbour.

## Errors

| Status | When |
| --- | --- |
| `403` | Anyone but adults and kids on `/api/home` |
| `429` | Rate limited |
