// @file onboarding.go
// @description PUT /api/me/onboarding: the signed-in person's progress through the first-run flow, kept in users.preferences.onboarding so it follows them across devices; and offerOnboarding, which marks an adult who has just been given a sign-in as not having started it.
// Used by: routes.go; setup.go, bootstrap.go, claim.go and invitations.go (offerOnboarding).
//
// Onboarding is client-orchestrated: every step is an existing action (discover, connect, accounts, visibility
// defaults, devices), so the server only keeps where the person is, what they chose and whether they said "later" or
// finished. The body is checked for shape and size, never trusted for anything else.
package household

import (
	"encoding/json"
	"net/http"
	"regexp"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

var stepRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

// Onboarding is the stored and returned progress.
type Onboarding struct {
	// Step is the step the person is on or stopped at ("welcome", "email", "calendar", "contacts", "sign-in", "done", ...).
	Step string `json:"step"`
	// Status is "in-progress" (default), "later" (said "I'll do this later") or "done".
	Status string `json:"status"`
	// Choices are what the person picked so far, free-form but small.
	Choices map[string]any `json:"choices,omitempty"`
}

const maxChoicesBytes = 2048

// offerOnboarding sets {step: welcome, status: in-progress} in the preferences of an adult who has just been given a
// sign-in (first run, HARBOUR_ADMIN_*, Yard's claim, an invitation), unless they already have progress. The app opens
// onboarding after such a person signs in and offers "Finish setting up" in Settings until they say "later" or finish.
// Kids have no sign-in and nothing to bring in. The caller saves the record.
func offerOnboarding(person *core.Record) {
	if person.GetString("role") != string(RoleAdult) {
		return
	}
	prefs := map[string]any{}
	if err := person.UnmarshalJSONField("preferences", &prefs); err != nil || prefs == nil {
		prefs = map[string]any{}
	}
	if _, ok := prefs["onboarding"]; ok {
		return
	}
	prefs["onboarding"] = Onboarding{Step: "welcome", Status: "in-progress"}
	person.Set("preferences", prefs)
}

func putOnboarding(e *core.RequestEvent) error {
	if _, err := Require(e); err != nil {
		return err
	}
	var in Onboarding
	if err := e.BindBody(&in); err != nil {
		return router.NewBadRequestError("Send {step, status?, choices?}.", nil)
	}
	fields := map[string]string{}
	if !stepRe.MatchString(in.Step) {
		fields["step"] = "a step name like calendar"
	}
	switch in.Status {
	case "":
		in.Status = "in-progress"
	case "in-progress", "later", "done":
	default:
		fields["status"] = "in-progress, later or done"
	}
	if raw, err := json.Marshal(in.Choices); err != nil || len(raw) > maxChoicesBytes {
		fields["choices"] = "at most 2 KB"
	}
	if len(fields) > 0 {
		return router.NewBadRequestError("Some fields are wrong.", map[string]any{"fields": fields})
	}

	prefs := map[string]any{}
	if err := e.Auth.UnmarshalJSONField("preferences", &prefs); err != nil || prefs == nil {
		prefs = map[string]any{}
	}
	prefs["onboarding"] = in
	e.Auth.Set("preferences", prefs)
	if err := e.App.Save(e.Auth); err != nil {
		return e.InternalServerError("", err)
	}
	return e.JSON(http.StatusOK, in)
}
