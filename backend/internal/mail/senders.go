// @file senders.go
// @description The senders whose remote images a person allowed: imagesAllowed, read by the image proxy and the body endpoint, and PUT /api/mail/senders/{address} {"images": true|false}, which allows or blocks again. The allowance is per person and per address and applies to every message from it.
// Used by: imgproxy.go, routes_read.go.
package mail

import (
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// normAddress lower-cases an address and refuses what cannot be one.
func normAddress(a string) (string, bool) {
	a = strings.ToLower(strings.TrimSpace(a))
	if len(a) < 3 || len(a) > 320 || strings.Count(a, "@") != 1 || strings.ContainsAny(a, " \t\r\n<>,;\"") {
		return "", false
	}
	return a, true
}

// imagesAllowed reports whether the person allowed remote images from this sender.
func (s *Service) imagesAllowed(userID, address string) bool {
	a, ok := normAddress(address)
	if !ok {
		return false
	}
	var n int
	err := s.app.DB().NewQuery("SELECT COUNT(*) FROM mail_senders WHERE user = {:u} AND address = {:a} AND images = TRUE").
		Bind(dbx.Params{"u": userID, "a": a}).Row(&n)
	return err == nil && n > 0
}

// setImagesAllowed records the allowance.
func (s *Service) setImagesAllowed(userID, address string, allow bool) error {
	rec, err := s.app.FindFirstRecordByFilter("mail_senders", "user = {:u} && address = {:a}", dbx.Params{"u": userID, "a": address})
	if err != nil {
		col, cerr := s.app.FindCollectionByNameOrId("mail_senders")
		if cerr != nil {
			return cerr
		}
		rec = core.NewRecord(col)
		rec.Set("user", userID)
		rec.Set("address", address)
	}
	rec.Set("images", allow)
	return s.app.Save(rec)
}

func (s *Service) putSenderHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	addr, ok := normAddress(e.Request.PathValue("address"))
	if !ok {
		return fail(e, &FieldError{"address", "That is not an e-mail address."})
	}
	var in struct {
		Images *bool `json:"images"`
	}
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	if in.Images == nil {
		return fail(e, &FieldError{"images", "Say true or false."})
	}
	if err := s.setImagesAllowed(p.ID, addr, *in.Images); err != nil {
		return e.InternalServerError("", err)
	}
	return e.JSON(http.StatusOK, map[string]any{"address": addr, "images": *in.Images})
}
