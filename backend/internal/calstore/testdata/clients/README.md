# Client golden files

Objects as DAV clients send them, used by the round-trip, index, edit, carry-over and conversion tests of `calstore` (`golden_test.go`).

Every file is hand-written from what the client is known to send. To record what a real client sends, run with `HARBOUR_DEV=true HARBOUR_DAV_CAPTURE=<dir>`: it saves every `PUT` body as `<client>-<collection>-<href>`.

Files are byte-exact (`.gitattributes` turns line-ending conversion off). Everything uses CRLF except `other/lf-only.ics`, which has bare LFs on purpose.

## Layout

| File | Holds |
| --- | --- |
| `<client>/<name>.ics`, `.vcf` | The object as stored (what a client sent, or what Harbour stored after its own edit) |
| `<name>.index.golden.json` | The index columns read from it: times in UTC, summary, `for`, keys. Display zone Europe/Amsterdam, phone region NL |
| `<name>.edit.json` | A JSON change (`scope`, `recurrenceId`, `changes` with `from` and `to`) applied by `ical.Apply` or `vcard.Apply` |
| `<name>.after.ics`, `.vcf` | The expected bytes after that change. The test also checks that only the lines of the changed fields differ (plus `DTSTAMP`, `LAST-MODIFIED`, `SEQUENCE`, `REV`) |
| `<name>.dav-strip.ics`, `.vcf` | What a client sends back after editing, without Harbour's `X-HARBOUR-*` lines |
| `<name>.carried.ics`, `.vcf` | The expected bytes after the carry-over: the stripped text with the stored `X-HARBOUR-*` lines put back |
| `<name>.v3.vcf`, `<name>.v4.vcf` | The expected conversion of a card to the other vCard version (`v4` for a 3.0 source, `v3` for a 4.0 source) |

Update the derived files with `go test ./internal/calstore/ -update`, read the diff, and give the reason in the commit message.

## What each file stands for

| File | Client and quirks |
| --- | --- |
| `ios/weekly-with-moved.ics` | iOS 18.1. A weekly event with one moved occurrence, written as iOS does: `RECURRENCE-ID;TZID=` and the override in the same object, a `VTIMEZONE` with `X-LIC-LOCATION`, near-alphabetical property order, a `VALARM` with `X-WR-ALARMUID`. Stored form, with Harbour's lines and an `EXDATE;X-HARBOUR-AUTO=TERM` list. The `dav-strip` file is the iPhone sending it back after a rename. The edit makes a new override for 25 November (copied from the master) with another location |
| `ios/travel-alarm.ics` | iOS 18.1. `X-APPLE-TRAVEL-ADVISORY-BEHAVIOR`; a folded `X-APPLE-STRUCTURED-LOCATION` whose quoted `X-TITLE` and `X-ADDRESS` hold `:`, `;` and `,`; a `VALARM` with `ACKNOWLEDGED`, `X-APPLE-DEFAULT-ALARM` and `X-WR-ALARMUID`; escaped `\n`, `\,` and `\;` in text. The edit changes the location and the reminders and leaves the Apple alarm alone |
| `ios/allday-birthday.ics` | iOS all-day yearly event (`VALUE=DATE`, transparent) |
| `ios/person.vcf` | iOS vCard 3.0: `item1.EMAIL` with `item1.X-ABLabel`, `type=pref`, a folded `PHOTO;ENCODING=b;TYPE=JPEG`, `X-ABUID` with an escaped colon, `BDAY;X-APPLE-OMIT-YEAR=1604:1604-12-02` |
| `ios/group.vcf` | iOS group (a home): `X-ADDRESSBOOKSERVER-KIND:group`, three `X-ADDRESSBOOKSERVER-MEMBER:urn:uuid:`, plus Harbour's `X-HARBOUR-ROLE` lines. The edit swaps a member |
| `macos/meeting.ics` | macOS 15.1 meeting: `X-APPLE-CREATOR-IDENTITY`, `X-APPLE-CREATOR-TEAM-IDENTITY`, `ATTENDEE` and `ORGANIZER` with `EMAIL=` parameters, `SCHEDULE-STATUS`. The edit changes the attendee list and the description |
| `macos/group.vcf` | A group made on macOS (`N` and `FN`, members, no address) |
| `davx5/event.ics` | DAVx5 4.4 with ical4j: no `VTIMEZONE`, `COUNT`, an `EXDATE` list in one line (`...T164500,...T164500`), unknown `X-ANDROID-*` properties, a `VALARM` without `UID`. Stored form has an `X-HARBOUR-FOR`; the `dav-strip` file lacks it and the client changed `LOCATION`. The `X-ANDROID-*` names are a guess at what ical4android keeps |
| `davx5/person.vcf` | vCard 4.0 from vCard4Android: `TEL;TYPE=cell;PREF=1`, `X-PHONETIC-FIRST-NAME`, `REV` in basic form, `BDAY:19521004`, an upper-case email |
| `davx5/group.vcf` | vCard 4.0 group: `KIND:group`, `MEMBER`, no `N` (the 3.0 conversion adds one) |
| `thunderbird/event.ics` | Thunderbird: `X-MOZ-GENERATION`, `X-MOZ-LASTACK`, `X-MOZ-SNOOZE-TIME-...`, `X-MOZ-SEND-INVITATIONS`, `X-ALT-DESC;FMTTYPE=text/html`, a long Dutch `DESCRIPTION` folded by byte count through the two bytes of an "é", a full `VTIMEZONE` |
| `thunderbird/person.vcf` | vCard 4.0 with `ADR;TYPE=home`. The `PRODID` is a guess |
| `other/outlook.ics` | Exchange: `TZID="W. Europe Standard Time"` (quoted), a `VTIMEZONE` with that name, a weekly rule with `UNTIL` in UTC, an override whose `RECURRENCE-ID` is UTC, `X-MICROSOFT-CDO-BUSYSTATUS`, `X-MICROSOFT-SKYPETEAMSMEETINGURL`. The edit moves the series by half an hour: the override that was not moved follows, the moved one stays |
| `other/outlook-custom-zone.ics` | `TZID=Customized Time Zone` with its own `VTIMEZONE` |
| `other/google.ics` | Google Calendar: UTC times, an empty `LOCATION:`, `X-GOOGLE-CONFERENCE`, `X-WR-*` on the calendar |
| `other/no-dtstamp.ics` | Legal for a stored object, illegal for go-ical: no `DTSTAMP`. The edit adds one |
| `other/lf-only.ics` | Bare LF line endings; the store turns them into CRLF |
| `other/harbour.ics` | Every `X-HARBOUR-*` property of a `VEVENT` and every parameter of the registry (`X-PLACE`, `X-HARBOUR-AUTO`), plus the Graph, Google, care-kind and handoff lines of the connectors and care, plus four `X-HARBOUR-` lines the registry does not know (`X-HARBOUR-NEEDS-DRIVER`, `-DRIVER`, `-DRIVER-BACK`, `-TURNS-WITH`): the edit (location and people) and the carry-over must leave them byte for byte as they are. Has the carry-over pair and an edit |
| `other/harbour-card.vcf` | A card with `X-HARBOUR-USER`, `X-HARBOUR-KNOWS-VIA` (two lines, told apart by `X-PERSON`) and `X-HARBOUR-SITTER` |

`TestHarbourFixturesCarryEveryPropertyAndParameter` fails when a property or parameter is added to `shared/harbour-properties.json` and no fixture here carries it.
