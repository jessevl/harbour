// @file stamp.go
// @description Cheap versions of what an answer is computed from: a fingerprint of a few tables (row count, newest `updated`, highest rowid) and of the calendar collections (modseq and rule epoch). They let a handler answer 304, and a computed collection report its sync token, without loading the inputs.
// Used by: internal/care (Care week, the Care calendar's version), internal/family (home), internal/mail (the findings the home page offers).
//
// A stamp may change without the answer changing (an unrelated calendar was written); it must never stay the same when
// the answer would change. That is why it reads whole tables, not the window: a write outside the window costs one
// extra 200, never a stale 304. The same shape as calendar's mealsVersion.
package stamp

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

var ident = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// Tables fingerprints the named tables, which must carry an `updated` column. The names are program constants; one that
// is not a plain identifier is a bug and is refused rather than put in SQL.
func Tables(app core.App, tables ...string) (string, error) {
	if len(tables) == 0 {
		return "", nil
	}
	parts := make([]string, len(tables))
	for i, t := range tables {
		if !ident.MatchString(t) {
			return "", fmt.Errorf("stamp: %q is not a table name", t)
		}
		parts[i] = "SELECT '" + t + "' AS t, COUNT(*) AS n, COALESCE(MAX(updated), '') AS u, COALESCE(MAX(rowid), 0) AS r, COALESCE(SUM(rowid), 0) AS s FROM " + t
	}
	var rows []struct {
		T string `db:"t"`
		N int    `db:"n"`
		U string `db:"u"`
		R int64  `db:"r"`
		S int64  `db:"s"`
	}
	if err := app.DB().NewQuery(strings.Join(parts, " UNION ALL ")).All(&rows); err != nil {
		return "", fmt.Errorf("stamp tables: %w", err)
	}
	h := sha256.New()
	for _, r := range rows {
		fmt.Fprintf(h, "%s:%d:%s:%d:%d;", r.T, r.N, r.U, r.R, r.S)
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

// Collections fingerprints the calendar and address book collections: every write to an object raises its collection's
// modseq, and a rule change raises its epoch.
func Collections(app core.App) (string, error) {
	var rows []struct {
		ID      string `db:"id"`
		Modseq  int64  `db:"modseq"`
		Epoch   int64  `db:"ruleEpoch"`
		Updated string `db:"updated"`
	}
	if err := app.DB().NewQuery("SELECT id, modseq, ruleEpoch, updated FROM dav_collections ORDER BY id").All(&rows); err != nil {
		return "", fmt.Errorf("stamp collections: %w", err)
	}
	h := sha256.New()
	for _, r := range rows {
		fmt.Fprintf(h, "%s:%d:%d:%s;", r.ID, r.Modseq, r.Epoch, r.Updated)
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}
