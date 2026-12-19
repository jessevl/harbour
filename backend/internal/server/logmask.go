// @file logmask.go
// @description Harbour's token routes for the kit's request-log mask (frameer/go/logmask). The log keeps each request's URL in `_logs` for days, and the invitation, care-answer, device-setup, image-proxy and backup download links are capabilities: their tokens are stored only as hashes (api/sharing.md), so the log must not hold them either. The API routes and the pages that carry the same token are listed.
// Used by: server.Setup.
package server

import "github.com/jessevl/frameer/go/logmask"

var logMask = logmask.New("api/invitations", "invite", "api/claim", "claim", "api/care/answers", "answer", "api/feed", "api/devices/setup", "api/mail/img", "api/server/backup-files")
