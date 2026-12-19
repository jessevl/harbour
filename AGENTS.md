# Rules for contributors and coding agents

These rules apply to everyone who changes this repository, people and coding agents alike. [CONTRIBUTING.md](CONTRIBUTING.md) has the longer how-to.

## Project

Harbour is a self-hosted app for one household: mail, calendar, contacts and care planning. It is the CalDAV and CardDAV server for the family, and it reads and sends mail through each person's existing provider. The backend is Go with PocketBase, the frontend React 19 with TypeScript on [Frameer](https://github.com/jessevl/frameer), a UI kit that is included as a git submodule. Everything ships as one container. License: AGPL-3.0. Harbour is part of a suite with Yard, Drift, Lighthouse, Reel and Compass, and works without them.

## Layout

| Path | Holds |
| --- | --- |
| `backend/` | `cmd/harbour`, `internal/<area>`, `migrations/` |
| `frontend/src/` | `routes`, `shell`, `features/<section>`, `ui`, `stores`, `api`, `sync`, `lib`, `generated` |
| `frontend/e2e/` | Playwright specs |
| `frontend/frameer/` | The Frameer submodule; change it in its own repository |
| `shared/` | Custom properties, care kinds and the test vectors both languages run |
| `scripts/`, `deploy/` | Development scripts; compose files and the deployment guide |
| `docs/` | [architecture](docs/architecture.md), [product](docs/product.md), [API contracts](docs/api/README.md), [UI rules](docs/design/README.md), [known issues](docs/known-issues.md), [limitations](docs/limitations.md), [roadmap](docs/roadmap.md) |

Read the parts of the architecture and API docs that concern your change first. When a document and the code disagree, the code says what exists; fix the document or ask.

## Commands

| Command | What it runs |
| --- | --- |
| `make dev` | Backend on :8070 with the demo household and fake providers, frontend on :3070 |
| `make check` | All that must pass before a commit: typecheck, ESLint, `knip`, Vitest, `gofmt`, `go vet`, `staticcheck` U1000, Go tests, script tests, generated-file check, frontend build |
| `make check-frontend`, `check-frontend-test`, `check-backend`, `check-scripts` | The four parts of `make check` |
| `make gen` | Regenerates code from `shared/` |
| `make e2e` | Playwright against fresh backends with the demo household |
| `make e2e-visual` | Screenshot tests in the pinned Playwright container |
| `make dav-test` | CalDAV and CardDAV conformance and a two-way vdirsyncer sync |
| `make bench` | Go benchmarks and query-plan tests |

Run one spec with `E2E_SKIP_BUILD=1 ./scripts/e2e.sh e2e/<spec>.spec.ts`. The full e2e suite takes minutes; for most changes the specs you touched are enough.

## Data rules (never break these)

- **iCalendar and vCard text is the stored truth.** Index columns are rebuilt from it; never write one without writing the text.
- **Unknown properties and parameters survive every write.**
- **A UID never changes, an href is stable, the ETag changes on every write and only then, and every write bumps the collection's `modseq`.**
- **Times keep their TZID.** Floating and all-day values stay so. Conversion happens only for display.
- **The provider is the truth for mail.** Every feature must keep working after the mail cache is deleted.
- **Findings are suggestions.** Nothing is created from mail without a person's action.
- **Secrets** go through `secrets` and are never logged. **Outbound calls** go through `netguard`.
- **Care** is changed through `care`, never by writing to its computed collections.
- **Migrations** are append-only and idempotent. Never edit one that has been merged.

## Go

- Handlers and hooks take `core.App`. `cmd/harbour/main.go` only wires packages together.
- Every handler starts with `household.Require` and returns its error as is. Every response with calendar, contact, care or search data passes through `visibility`.
- Hot paths use `app.DB()` with bound parameters. Never build SQL from user input.
- Wrap errors with context. Never call `log.Fatal` outside `main`.
- `CGO_ENABLED=0` must keep working.
- Every endpoint and hook has a test against a temporary app (`internal/testutil`). Queries on hot paths have a query-plan test.
- What the suite's apps share comes from `github.com/jessevl/frameer/go`, which `backend/go.mod` replaces with the submodule. Do not copy it into Harbour.

## TypeScript and React

- Strict TypeScript: no `any`, `@ts-ignore` or `@ts-expect-error`, and no `!` on data from the network or IndexedDB. The one exception is Slate interop, with a comment that says why.
- Named exports only, except route files and lazy chunks.
- A feature never imports another feature. Shared parts go to `src/ui`, `src/stores` or `src/lib`.
- Components never call PocketBase; they go through `src/api` or the sync engine.
- `X-HARBOUR-` names and care kinds come from `src/generated`.
- Never copy a Frameer module into the app. Import it from `@frameer/...`.
- Use Frameer tokens only: no new hex colours, shadows or radii. Follow [docs/design/README.md](docs/design/README.md).
- Real buttons, links and labelled inputs; an `aria-label` on icon-only buttons; text contrast of at least 4.5:1; everything reachable by keyboard.
- Views that own a scroll container use `stageScroll` and `STAGE_SCROLL`.
- Heavy views, settings pages and pictures are lazy chunks.
- Aim for files under 400 lines; split at 600.

## Generated files

Never edit `frontend/src/generated/` or `generated*.go` by hand. Edit the source in `shared/` and run `make gen`.

## Comments and docs

- Every file starts with a header: `@file`, `@description`, and `Used by` for shared modules.
- Comments say why, in the present tense. Leave out what the code already says.
- No decision numbers, dates or history in code or docs. Git holds the history.
- Examples and fixtures use neutral names and domains such as `example.com`, never a real person's data.
- Docs change in the same commit as the behaviour they describe.

## Dependencies

Ask before adding one, with the reason, its size and its license. Licenses must be compatible with the AGPL. Pin exact versions and commit lockfiles.

## Git

- Branch from `main`: `feat/...`, `fix/...`, `docs/...`, `test/...`.
- Conventional Commits, scoped by area: `feat(dav): sync-collection`. Each commit passes `make check`.
- Never commit secrets, `pb_data/`, binaries or `node_modules`.
- `[release]`, `[minor]` and `[major]` in a commit subject start a release. Use them only for that.

## When to stop and ask

Ask in the issue or pull request when the task is ambiguous, when documents contradict each other, when you need a new dependency or a schema change nobody asked for, or when the change needs work in another repository. Never invent product behaviour, weaken a test, or call something done while a check fails.
