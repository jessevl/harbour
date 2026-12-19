# Shared definitions

Data that both the Go backend and the TypeScript frontend must agree on. Edit the source files here and run `make gen`; `make check` fails when the generated files are stale (`scripts/check-generated.sh`). Each JSON file names its schema in `$schema`, and the generator and the tests validate against it first.

| File | What it defines | Used by |
| --- | --- | --- |
| `harbour-properties.json` (schema: `harbour-properties.schema.json`) | Every `X-HARBOUR-*` property and parameter: the components that carry it, its value type, whether it is a list or repeats, what it refers to, its parameters and their values, the lowest visibility level it survives, and what it means | Generated into `backend/internal/props/generated.go` and `frontend/src/generated/props.ts` |
| `when-vectors.json` (schema: `when-vectors.schema.json`) | The typed-entry grammar in English and Dutch: an input line, the household context and the reference time, and the parse expected (title, for, start, end, all-day, repeat, place, calendar, and the chip spans in UTF-16 offsets) | Tests only: `frontend/src/lib/when` (Vitest) and `backend/internal/extract/when` (`go test`) |
| `recur-vectors.json` (schema: `recur-vectors.schema.json`) | Recurrence expansion: an iCalendar object, a window and closed days, and the instances expected, across DST in Europe/Amsterdam, America/New_York and Australia/Sydney (RRULE, RDATE, EXDATE, overrides, term time, Windows and custom zones) | Tests only: `backend/internal/recur` (`go test`) |
| `care-kinds.json` (schema: `care-kinds.schema.json`) | The care kinds: id, the `X-HARBOUR-CARE-KIND` value, hue, line icon, whether a place or people give the care, and their words | Generated into `backend/internal/care/kinds/generated.go` and `frontend/src/generated/careKinds.ts` |
| `care-vectors.json` (schema: `care-vectors.schema.json`) | The care engine's cases, with the demo household and its plan: the week, the plan, a sick day, care today, the preview, term time, A and B weeks and a swap ([docs/api/care.md](../docs/api/care.md)) | Tests only: `backend/internal/care/engine` (`go test`) and the seed test |
| `extract-vectors.json` (schema: `extract-vectors.schema.json`) | Mail findings from real-shaped letters, English and Dutch: one message or a thread with its rollup after each step, with the household's people, places, cards and existing events, and the findings, tray and children expected | Tests only: `backend/internal/extract` (`vectors_test.go`: every case, every thread step, and whether a thread asks the reader something through `AsksReader`) and `backend/internal/mail` (tray, children). Change a case only with a `note` that says why |
| `video-vectors.json` (schema: `video-vectors.schema.json`) | The join address of an event's video call: the provider's conference link, the URL, the place and the notes in, the address and the service (Teams, Meet, Zoom, Whereby, Jitsi) out, or none | Tests only: `backend/internal/videolink` (`go test`) and `frontend/src/lib/videoLink.test.ts` (Vitest) |
| `compose-vectors.json` (schema: `compose-vectors.schema.json`) | The compose set of a written mail: HTML or plain text in, the canonical HTML (p, br, strong, em, a href, ul, ol, li, blockquote) and the plain text of the sent mail out | Tests only: `backend/internal/sanitize` (`compose_test.go`) and `frontend/src/lib/richText.test.ts` (Vitest, through the editor's nodes) |

## What `make gen` writes from `harbour-properties.json`

`scripts/gen-types.mjs` writes both files from the whole registry below, after checking the source against its schema; `--check` compares instead of writing, and fails with the JSON pointer of the first schema error.

**Go, `backend/internal/props/generated.go`** (package `props`, never edited by hand):

- one constant per property: `PropFor = "X-HARBOUR-FOR"`, `PropTermOnly = "X-HARBOUR-TERM-ONLY"`. The name is `Prop` followed by the property's `key` in PascalCase;
- one constant per parameter: `ParamMember = "X-MEMBER"`, `ParamPerson = "X-PERSON"`, `ParamAuto = "X-HARBOUR-AUTO"`;
- one constant per enum value: `RoleParent = "PARENT"`, `AutoTerm = "TERM"`;
- `var All = []Property{...}`, where `Property` holds the name, key, components, value type, list, repeats, ref, enum, params, level and meaning;
- `func Lookup(name string) (Property, bool)`, case-insensitive;
- `func IsHarbour(name string) bool`, true for any name starting `X-HARBOUR-`, so a property this version does not know is still treated as Harbour's own when carrying properties over (docs/api/dav.md, Writes).

**TypeScript, `frontend/src/generated/props.ts`**:

- `export const PROPS = { For: 'X-HARBOUR-FOR', TermOnly: 'X-HARBOUR-TERM-ONLY', ... } as const`;
- `export const PROP_BY_KEY = { for: 'X-HARBOUR-FOR', termOnly: 'X-HARBOUR-TERM-ONLY', ... } as const`;
- one union type per enum: `export type AutoKind = 'TERM'`, `export type HomeRole = 'PARENT' | 'CHILD' | 'SITTER' | 'TEACHER' | 'OTHER'`;
- `export const PROPERTIES`, the same registry as Go's `All`.

The JSON API uses each property's `key` as its field name, so `X-HARBOUR-TERM-ONLY` is `termOnly` in `docs/api/calendars.md`. Never write an `X-HARBOUR-` name by hand outside these generated files (AGENTS.md).

## Adding a custom property

1. Add the entry to `harbour-properties.json`, with the visibility level it survives.
2. Run `make gen`.
3. Map it in the component's model (`calendar` or `contacts`, and the matching type in `frontend/src/api`), with a round-trip golden file that carries it.
4. Document it in the API file that exposes it.

Changing the `name` of a property that has shipped is a data migration, not an edit: clients and stored objects carry the old name.

## What `make gen` writes from `care-kinds.json`

`scripts/gen-types.mjs` checks the file against `care-kinds.schema.json` (and that ids and `ical` values are unique, and that a place kind happens at a place), then writes two files.

**Go, `backend/internal/care/kinds/generated.go`** (package `kinds`): one constant per kind (`KindSchool`, `KindHelperOurs`, …), the `Kind` struct, `All` in the order of the source, `Lookup(id)`, `FromIcal(value)`, `IsPlaceKind(id)` and `CountsAsCareDay(id)`.

**TypeScript, `frontend/src/generated/careKinds.ts`**: `CARE_KINDS` (the kinds, readonly), the types `CareKindId`, `CareHue`, `CareAt` and `CareKindDef`, `CARE_KIND_BY_ID` and `PLACE_KINDS`. The words may hold `{helpers}`, `{helper}` and `{person}`.
