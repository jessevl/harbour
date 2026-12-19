// @file errors.go
// @description Small helpers for the handlers: the API errors of docs/api/care.md (400 with data.fields, 409 with data.clashes), the role checks, ETag answers and the date and time checks every endpoint shares.
// Used by: every handler in this package.
package care

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/care/model"
	"harbour/internal/household"
)

// apiError builds the error by hand: NewApiError turns every value of its data into a validation error, which would
// lose the text of data.fields and the lists of data.clashes.
func apiError(status int, msg string, data map[string]any) *router.ApiError {
	return &router.ApiError{Status: status, Message: msg, Data: data}
}

func badFields(msg string, fields map[string]string) *router.ApiError {
	return apiError(http.StatusBadRequest, msg, map[string]any{"fields": fields})
}

func badField(field, msg string) *router.ApiError {
	return badFields(msg, map[string]string{field: msg})
}

func conflict(msg string, data map[string]any) *router.ApiError {
	return apiError(http.StatusConflict, msg, data)
}

func notFound(what string) *router.ApiError {
	return router.NewNotFoundError(what+" not found.", nil)
}

// fail turns an error into the answer: API errors pass, the rest is a 500.
func fail(e *core.RequestEvent, err error) error {
	var api *router.ApiError
	if errors.As(err, &api) {
		return api
	}
	return e.InternalServerError("", err)
}

// adult requires a signed-in adult.
func adult(e *core.RequestEvent) (*household.Person, error) {
	return household.Require(e, household.RoleAdult)
}

var (
	dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	timeRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
)

func validDate(d model.Date) bool { return dateRe.MatchString(string(d)) && d.Valid() }
func validTime(t model.Time) bool { return timeRe.MatchString(string(t)) }

// queryDate reads a date parameter; an empty one is def.
func queryDate(e *core.RequestEvent, name string, def model.Date) (model.Date, error) {
	v := strings.TrimSpace(e.Request.URL.Query().Get(name))
	if v == "" {
		return def, nil
	}
	if !validDate(model.Date(v)) {
		return "", badField(name, "must be a date, YYYY-MM-DD")
	}
	return model.Date(v), nil
}

// etagged writes the answer with its version as the ETag, or 304 when the caller has it.
func etagged(e *core.RequestEvent, version string, body any) error {
	e.Response.Header().Set("ETag", `"`+version+`"`)
	e.Response.Header().Set("Cache-Control", "private, no-cache")
	if matchesETag(e, version) {
		return e.NoContent(http.StatusNotModified)
	}
	return e.JSON(http.StatusOK, body)
}

func sha(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func conflictStatus(status int, msg string) *router.ApiError {
	return router.NewApiError(status, msg, nil)
}

type routerErr = router.ApiError

// matchesETag says whether the caller's If-None-Match names this version.
func matchesETag(e *core.RequestEvent, version string) bool {
	for _, part := range strings.Split(e.Request.Header.Get("If-None-Match"), ",") {
		if strings.Trim(strings.TrimPrefix(strings.TrimSpace(part), "W/"), `"`) == version {
			return true
		}
	}
	return false
}

// notModified answers 304 with the validators of the 200 it stands for.
func notModified(e *core.RequestEvent, version string) error {
	e.Response.Header().Set("ETag", `"`+version+`"`)
	e.Response.Header().Set("Cache-Control", "private, no-cache")
	return e.NoContent(http.StatusNotModified)
}
