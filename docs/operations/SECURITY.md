# Security checks

What to run and look at before a release. How Harbour protects data is in [SECURITY.md](../../SECURITY.md).

## Dependencies

- Go: `cd backend && go run golang.org/x/vuln/cmd/govulncheck@latest ./...`. It reports whether Harbour's code reaches a vulnerable function.
- Frontend: `cd frontend && npm audit --omit=dev`. Pinned replacements are under `overrides` in `frontend/package.json`.

`github.com/disintegration/imaging`, which comes with PocketBase, has an advisory without a fixed release about crafted TIFF files. Harbour does not reach it: PocketBase makes thumbnails only of PNG, JPEG, GIF and WebP files.

## What the tests cover

| Area | Where |
| --- | --- |
| Who may call what, who sees what | `backend/internal/server/*_matrix_test.go` |
| Hostile mail | `backend/internal/sanitize/hostile_test.go` and its corpus |
| No message text outside the sealed cache; everything works with the cache emptied | `backend/internal/mail/cachetest_test.go` |
| Outbound calls to private addresses, redirects | `backend/internal/netguard` |
| Ending sessions, the owner and the superuser | `backend/internal/household/owner_test.go`, `backend/internal/server/superuser_home_test.go` |
| Cross-origin requests | `backend/internal/server/cors_test.go` |
| Secrets and device passwords at rest | `backend/internal/secrets`, `backend/internal/devices` |
