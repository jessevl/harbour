# Harbour Makefile
#
# `make check` is what must pass before any commit (see AGENTS.md).

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
DOCKER_IMAGE = harbour

.PHONY: dev frontend-dev backend-dev check check-frontend check-frontend-test check-backend check-scripts e2e e2e-visual e2e-visual-update bench gen clean \
        docker-build docker-run docker-stop restore-drill backend-build frontend-install icons dav-test

dev:
	./scripts/dev.sh

frontend-dev: frontend-install
	cd frontend && npm run dev

backend-dev:
	cd backend && HARBOUR_DEV=true HARBOUR_FAKE=1 HARBOUR_PUBLIC_URL=http://localhost:3070 go run ./cmd/harbour serve --http=127.0.0.1:8070

# Reinstall only when the lockfile changed.
frontend-install: frontend/node_modules/.package-lock.json

frontend/node_modules/.package-lock.json: frontend/package-lock.json
	cd frontend && npm ci

backend-build:
	cd backend && CGO_ENABLED=0 go build -ldflags "-s -w -X main.Version=$(VERSION)" -o harbour ./cmd/harbour

# `make check` runs the four parts in turn; CI runs them as parallel jobs (.github/workflows/ci.yml), so both
# always check the same things.
check: check-frontend check-frontend-test check-backend check-scripts

check-frontend: frontend-install
	cd frontend && npm run typecheck
	cd frontend && npm run lint
	cd frontend && npm run knip
	@# `npm run build` would type-check a second time.
	cd frontend && npx vite build

# VITEST_ARGS lets CI split the suite (`--shard=1/2`).
check-frontend-test: frontend-install
	cd frontend && npx vitest run $(VITEST_ARGS)

check-backend:
	@out=$$(cd backend && gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi
	cd backend && go vet ./...
	cd backend && go run honnef.co/go/tools/cmd/staticcheck@2026.2.2 -checks U1000 ./...
	cd backend && go test ./...

check-scripts:
	node --test "scripts/*.test.mjs"
	./scripts/check-generated.sh

e2e: frontend-install backend-build
	cd frontend && npx playwright install chromium
	./scripts/e2e.sh

# Screenshot tests (@visual) run only in the pinned Playwright container (scripts/e2e-visual.sh), so there is one set of baselines.
# `-update` regenerates it; review the changes in the Playwright report (frontend/playwright-report) before committing.
e2e-visual: frontend-install backend-build
	./scripts/e2e-visual.sh compare

e2e-visual-update: frontend-install backend-build
	./scripts/e2e-visual.sh update

# Go benchmarks (internal/bench holds the DAV, Care week and home ones; the others sit beside the code they measure) and the
# query-plan and cost tests, on the seeded data.
bench:
	cd backend && go test -run 'Plan|Index|Uses|Linear|Cheap' -bench . -benchtime 5x -timeout 60m ./internal/...

gen:
	node scripts/gen-types.mjs

# Renders the app icons from the mark.
icons:
	cd frontend && npm run icons

# CalDAV and CardDAV conformance and a two-way vdirsyncer run (needs Python; see the script).
dav-test:
	./scripts/dav-test.sh

docker-build:
	docker build --build-arg VERSION=$(VERSION) -t $(DOCKER_IMAGE):$(VERSION) -t $(DOCKER_IMAGE):latest .

docker-run:
	docker run -d --name harbour -p 8070:8070 -v harbour-data:/app/pb_data $(DOCKER_IMAGE):latest

docker-stop:
	docker stop harbour || true
	docker rm harbour || true

# Fills a container, backs it up, restores into a fresh one and compares counts and checksums (needs Docker; see the script).
restore-drill:
	./scripts/restore-drill.sh

clean:
	cd backend && go clean && rm -f harbour
	rm -rf frontend/dist frontend/coverage frontend/test-results frontend/playwright-report frontend/.e2e-data
