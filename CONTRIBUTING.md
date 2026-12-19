# Contributing

Thank you for helping with Harbour. The binding rules are in [AGENTS.md](AGENTS.md); they apply to people and coding agents alike. How the system fits together is in [docs/architecture.md](docs/architecture.md). Security problems go through [SECURITY.md](SECURITY.md), not a public issue. Everyone taking part follows the [Code of Conduct](CODE_OF_CONDUCT.md).

## What to work on

Pick an entry from [docs/known-issues.md](docs/known-issues.md) or [docs/roadmap.md](docs/roadmap.md), or open an issue to discuss a change first. If a change needs a new dependency or a schema change, say so before building it.

## Setup

You need Go (the version in `backend/go.mod`; the toolchain downloads itself), Node 22 (`.nvmrc`) and Git. Docker is needed for the image, the screenshot tests and `make restore-drill`; Python 3 with `vdirsyncer` for the second half of `make dav-test`.

```sh
git clone --recurse-submodules https://github.com/jessevl/harbour.git   # or: git submodule update --init
cd harbour
make dev
```

Open <http://localhost:3070>. `make dev` runs with a demo household and fake IMAP, JMAP, Microsoft, Google, iCloud and ICS sources, so every screen can be built without a real account. The PocketBase dashboard is at <http://localhost:8070/_/> in dev mode. On Windows use Git Bash.

`HARBOUR_NOW` (RFC 3339, only together with `HARBOUR_FAKE=1`) fixes the clock of the calendar and family code, so the demo week stays the current week.

Run the narrow command while you iterate (`npx vitest run src/features/calendar`, `go test ./internal/dav/...`) and `make check` before you commit. `VITEST_MAX_WORKERS` limits Vitest on a small machine.

## End-to-end tests

`make e2e` builds the frontend and runs Playwright with one fresh backend per worker, each with its own demo household. The backends take the ports from `E2E_BACKEND_PORT` (default 8070) upwards, so stop `make dev` or choose other ports. `E2E_WORKERS` sets the number of workers and `E2E_SKIP_BUILD=1` reuses the last build. Specs on one worker share a backend, so a spec sets up the state it needs and cleans up after itself.

### Screenshots

Screenshots are rendered and compared only in the Playwright container that `scripts/e2e-visual.sh` pins, because text looks slightly different on every system.

- Tag a screenshot test `{ tag: '@visual' }`; `make e2e` skips it.
- `make e2e-visual` compares and `make e2e-visual-update` writes new baselines to `frontend/e2e/__screenshots__`. Look at every changed image before you commit it.
- Hide what varies between runs (dates, the status line, avatars) instead of allowing more different pixels.

## Branches, commits and pull requests

- Branch from `main` and use Conventional Commits scoped by area.
- A pull request says what changed and why, names the issue or known-issues entry it closes, and lists the checks you ran: the e2e specs you touched for UI changes, `make dav-test` for changes to DAV or stored objects, `make bench` for hot paths.
- Pull requests run `ci.yml`, where each job runs only when its part changed. A push to `main` runs only the quick `check.yml`.
- A release bumps `VERSION`, publishes the image and creates a GitHub release. It starts from a commit subject with `[release]`, `[minor]` or `[major]`, by hand, or at night when `main` has changed.

## Common tasks

### Adding a custom property

Custom properties are the `X-HARBOUR-` names Harbour writes into iCalendar and vCard objects.

1. Add an entry to `shared/harbour-properties.json` (see [shared/README.md](shared/README.md)) and run `make gen`.
2. Read and write it only through the generated constants.
3. Add golden files that prove the round trip, also when another client edits the object without knowing the property.
4. Document it in `docs/api/`.

### Adding a connector

1. Implement the provider interface in its own package under `backend/internal/connectors`. Outbound calls go through `netguard`, tokens through `secrets`.
2. Add a fake and make it part of the demo household.
3. Write the sync modes down in `docs/api/connectors.md`.
4. Test against the fake: sign-in, first and incremental sync, a change on each side, an expired token, and errors.
5. Add a test against a real account behind the `provider` build tag, skipped without its secrets (`.github/workflows/nightly.yml`, started by hand).
6. Add the setup steps to `docs/guides/CONNECT.md`.

### Adding an extraction or typed-entry rule

1. Add vectors to `shared/` first: the input, the reference time, the expected result, and near misses that must not match.
2. Write the rule until every vector passes. Typed entry exists in Go (`backend/internal/extract/when`) and TypeScript (`frontend/src/lib/when`); mail findings only in Go (`backend/internal/extract`).
3. Keep rules cheap, because they run on every message.

### Adding a migration

1. Take the next free three-digit number in `backend/migrations/`. A letter suffix keeps parallel branches apart.
2. Register it with `m.Register(RunXxx, nil)` and export `RunXxx(app core.App) error`, so tests can call it. It must be safe to run twice.
3. Backfill existing rows in the migration and test it against a database made before it.
4. Give an index the exact `WHERE` clause its query uses, and add a query-plan test for hot paths (`testutil.ExplainPlan`).

## Tests

Unit tests sit next to the code. Vitest runs `*.test.ts` in Node and `*.test.tsx` in jsdom; a `.ts` test that needs a DOM adds `@vitest-environment jsdom` to its header. Logic that exists in both Go and TypeScript is pinned by the vectors in `shared/`. Never skip, delete or weaken a test to get green.

## Documentation

Docs describe the current state in the present tense. An endpoint change updates `docs/api/`, a structural change `docs/architecture.md`, a UI rule `docs/design/README.md` and a visible change `docs/product.md`.

## Definition of done

- [ ] `make check` passes, and the extra checks that fit the change.
- [ ] New behaviour has tests.
- [ ] Docs are updated and generated files regenerated.
- [ ] A fixed known issue is deleted from the list.
