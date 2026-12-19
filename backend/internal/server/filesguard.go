// @file filesguard.go
// @description Wires the files marker (Frameer's Go kit, filesguard) for the mail cache folder, <data dir>/mailcache, which Yard may mount from a separate Files disk. The state lists files when the cache ledger has rows.
// Used by: Setup (an OnServe hook that runs before the mail supervisor's sweep, which would otherwise drop the ledger rows of a missing disk).
package server

import (
	"fmt"
	"path/filepath"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	kitfilesguard "github.com/jessevl/frameer/go/filesguard"
)

// filesMarker is the file Harbour writes into its mail cache folder.
const filesMarker = ".harbour-files"

// checkFilesMarker stops the start (the error reaches app.Start and the process exits non-zero) when the cache folder
// names another instance. A missing cache is only logged: the mail cache is rebuildable (backups exclude it), so the
// supervisor's sweep clears the ledger and mail syncs again.
func checkFilesMarker(app core.App) error {
	g := kitfilesguard.Guard{Marker: filesMarker, Lost: func(dir string) error {
		app.Logger().Warn(fmt.Sprintf("files folder %s is empty and has no %s but the database lists cached mail; the cache will be cleared and refilled from the provider", dir, filesMarker))
		return nil
	}}
	return g.Check(app.DataDir(), filepath.Join(app.DataDir(), "mailcache"), func() (bool, error) {
		var n int
		err := app.DB().NewQuery("SELECT COUNT(*) FROM mail_cache").Row(&n)
		return n > 0, err
	})
}
