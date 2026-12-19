// @file setupsecret.go
// @description Closes the first-run race of a standalone server: while no household exists and nothing else makes the first admin (HARBOUR_SETUP_TOKEN for Yard's claim, HARBOUR_ADMIN_* for the environment), the server makes a one-time secret at start, valid 24 hours, and prints a ready setup link with it to stdout. POST /api/setup then needs it in X-Setup-Token.
// Used by: server.Setup.
//
// The secret goes to stdout only, never to the logger (which keeps `_logs`), and rides in the link's fragment so no
// access log or referrer ever sees it. A restart makes a fresh one while still unclaimed.
package server

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/config"
	"harbour/internal/household"
)

// SetupSecretLifetime is how long the generated setup secret works.
const SetupSecretLifetime = 24 * time.Hour

// needsSetupSecret says whether the ordinary setup must be guarded by a generated secret.
func needsSetupSecret(app core.App, cfg config.Config) (bool, error) {
	if cfg.SetupSecret != "" || cfg.SetupToken != "" || (cfg.AdminEmail != "" && cfg.AdminPassword != "") {
		return false, nil
	}
	return household.NeedsSetup(app)
}

// applySetupSecret fills cfg.SetupSecret (and prints the link) when the first run needs one.
func applySetupSecret(app core.App, cfg *config.Config, listen string) error {
	need, err := needsSetupSecret(app, *cfg)
	if err != nil || !need {
		return err
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return fmt.Errorf("setup secret: %w", err)
	}
	cfg.SetupSecret = hex.EncodeToString(b)
	cfg.SetupSecretExpires = time.Now().Add(SetupSecretLifetime)
	fmt.Printf("Open %s/#setup=%s to set up Harbour (the link works for 24 hours; restart Harbour for a new one).\n", setupBase(*cfg, listen), cfg.SetupSecret)
	return nil
}

// setupBase is the address the link starts with: HARBOUR_PUBLIC_URL, else this machine on the listen port.
func setupBase(cfg config.Config, listen string) string {
	if cfg.PublicURL != "" {
		return strings.TrimRight(cfg.PublicURL, "/")
	}
	_, port, err := net.SplitHostPort(listen)
	if err != nil || port == "" {
		port = "8090"
	}
	return "http://localhost:" + port
}
