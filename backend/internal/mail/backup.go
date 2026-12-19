// @file backup.go
// @description Keeps the sealed mail cache out of PocketBase's own backups (POST /api/backups, scheduled backups, the restore drill): the cache refills from the provider, so it would only make every backup as large as the cap. So is the sender logo cache (logos/). Draft attachments live outside the cache, in drafts/ (draft_files.go), so backups carry them.
// Used by: New (mail.go).
package mail

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/logos"
)

// cacheDirName is the cache's directory under the data directory (Cache.dir).
const cacheDirName = "mailcache"

// excludeCacheFromBackups adds the mail cache and the sender logos to the backup's exclude list.
func excludeCacheFromBackups(app core.App) {
	app.OnBackupCreate().BindFunc(func(e *core.BackupEvent) error {
		e.Exclude = append(e.Exclude, cacheDirName, logos.DirName) // the sender logos refetch as well
		return e.Next()
	})
}
