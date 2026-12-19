// @file seam.go
// @description The two interfaces dav needs from visibility and devices, and the types they exchange (aliases of the real ones).
// Used by: every file in internal/dav.
//
// dav calls visibility and devices through these small interfaces so that the handlers read the same either way and
// tests can plug in a double where a test needs one. adapters.go makes *visibility.Service satisfy Visibility.
package dav

import (
	"context"

	"harbour/internal/calstore"
	"harbour/internal/contentline"
	"harbour/internal/devices"
	"harbour/internal/visibility"
)

// Level is what a viewer sees of a collection or an object.
type Level = visibility.Level

// The levels, in order.
const (
	Hidden     = visibility.Hidden
	Busy       = visibility.Busy
	BusyPlace  = visibility.BusyPlace
	Titles     = visibility.Titles
	Everything = visibility.Everything
)

// Viewer is the signed-in person behind a device password.
type Viewer = visibility.Viewer

// View is a collection as a viewer may see it.
type View = visibility.View

// ViewerOf builds the viewer of a user record.
var ViewerOf = visibility.ViewerOf

// Credential is a verified device password.
type Credential = devices.Credential

// Visibility is the part of visibility.Service that dav calls.
type Visibility interface {
	// Collections lists the collections of a kind the viewer may see, in pane order.
	Collections(ctx context.Context, v Viewer, kind string) ([]View, error)
	ObjectLevel(v Viewer, c *calstore.Collection, collLevel Level, idx calstore.Index) Level
	CanWrite(ctx context.Context, v Viewer, c *calstore.Collection) bool
	// Redact returns the object as the level allows: a new tree, or nil when hidden.
	Redact(root *contentline.Component, level Level, c *calstore.Collection, v Viewer) *contentline.Component
	// RedactedETag is the ETag of the redacted copy of an object.
	RedactedETag(stored string, level Level) string
}

// Devices is the part of devices.Service that dav calls.
type Devices interface {
	// Verify checks a user name (e-mail address or user id) and a device password. devices.IsBadCredentials(err) says the pair is wrong.
	Verify(username, password string) (*Credential, error)
	// Touch records that the device was used (at most once a minute) and which client family called.
	Touch(c *Credential, userAgent string)
}
