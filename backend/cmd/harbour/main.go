// @file main.go
// @description Harbour entry point: loads config and wires PocketBase, migrations, and the server package.
//
// Only wiring lives here; feature code goes under backend/internal/<area>/.
package main

import (
	"log"
	"os"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/plugins/migratecmd"

	"harbour/internal/config"
	"harbour/internal/server"

	// Migrations register themselves in init().
	_ "harbour/migrations"
)

// Version is set at build time with -ldflags "-X main.Version=...".
var Version = "dev"

func main() {
	cfg := config.Load(os.Getenv)
	if err := cfg.Validate(); err != nil {
		log.Fatalf("harbour: %v", err)
	}

	// `go run` builds into the temp dir; treat it as development so automigrate and the admin UI work out of the box.
	cfg.Dev = cfg.Dev || strings.HasPrefix(os.Args[0], os.TempDir())

	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDev: cfg.Dev})

	migratecmd.MustRegister(app, app.RootCmd, migratecmd.Config{
		Dir:         "migrations",
		Automigrate: cfg.Dev,
	})

	server.Setup(app, cfg, Version)

	if err := app.Start(); err != nil {
		log.Fatal(err)
	}
}
