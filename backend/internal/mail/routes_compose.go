// @file routes_compose.go
// @description The HTTP handlers of docs/api/compose.md: drafts (create, list, read, save, discard, attachments), the From addresses, recipients by home, Send and Send later, the outbox (list, Undo, retry, move) and free times. Each starts with household.Require(RoleAdult); kids, helpers and guests get 403, and a draft or outbox row that is not the caller's is a 404.
// Used by: routes_accounts.go (RegisterRoutes calls registerComposeRoutes).
//
// Free times read the calendar at the caller's own level through `calendar.Range`, which applies visibility; the other
// routes carry no calendar, contact or care data, so they declare no visibility exit (mail_matrix_test.go holds their rows).
package mail

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"harbour/internal/extract"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

func registerComposeRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	r.POST("/api/mail/drafts", s.createDraftHandler)
	r.GET("/api/mail/drafts", s.listDraftsHandler)
	r.GET("/api/mail/drafts/{id}", s.getDraftHandler)
	r.PUT("/api/mail/drafts/{id}", s.putDraftHandler)
	r.DELETE("/api/mail/drafts/{id}", s.deleteDraftHandler)
	r.PUT("/api/mail/drafts/{id}/remind", s.putDraftRemindHandler)
	r.POST("/api/mail/drafts/{id}/attachments", s.addAttachmentHandler)
	r.GET("/api/mail/drafts/{id}/attachments/{attachment}", s.getAttachmentHandler)
	r.DELETE("/api/mail/drafts/{id}/attachments/{attachment}", s.removeAttachmentHandler)
	r.POST("/api/mail/drafts/{id}/send", s.sendHandler)
	r.GET("/api/mail/from", s.fromHandler)
	r.GET("/api/mail/recipients", s.recipientsHandler)
	r.GET("/api/mail/free", s.freeHandler)
	r.GET("/api/mail/outbox", s.listOutboxHandler)
	r.DELETE("/api/mail/outbox/{id}", s.undoHandler)
	r.POST("/api/mail/outbox/{id}/retry", s.retryHandler)
	r.PATCH("/api/mail/outbox/{id}", s.rescheduleHandler)
}

// composeReply maps the compose errors: a stale draft is 409 with the current draft, the rest as `reply` does.
func composeReply(e *core.RequestEvent, err error) error {
	var stale *StaleError
	if errors.As(err, &stale) {
		return e.JSON(http.StatusConflict, map[string]any{"status": http.StatusConflict, "message": "This draft changed since you opened it.", "data": map[string]any{"draft": stale.Draft}})
	}
	return reply(e, err)
}

func (s *Service) createDraftHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	var in NewDraftInput
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	d, err := s.CreateDraft(e.Request.Context(), p, in)
	if err != nil {
		return composeReply(e, err)
	}
	return e.JSON(http.StatusCreated, d)
}

func (s *Service) listDraftsHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	list, err := s.ListDrafts(p)
	if err != nil {
		return composeReply(e, err)
	}
	return e.JSON(http.StatusOK, list)
}

func (s *Service) getDraftHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	d, err := s.GetDraft(p, e.Request.PathValue("id"))
	if err != nil {
		return composeReply(e, err)
	}
	return e.JSON(http.StatusOK, d)
}

func (s *Service) putDraftHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	var in DraftInput
	e.Request.Body = http.MaxBytesReader(e.Response, e.Request.Body, 12<<20)
	if err := e.BindBody(&in); err != nil {
		return fail(e, &FieldError{"body", "The request body is not readable."})
	}
	d, err := s.SaveDraft(p, e.Request.PathValue("id"), in)
	if err != nil {
		return composeReply(e, err)
	}
	return e.JSON(http.StatusOK, d)
}

// putDraftRemindHandler keeps the Send menu's "Remind me if no reply" with the draft ({"remind": {...}} or {"remind": null}).
func (s *Service) putDraftRemindHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	var in struct {
		Remind *DraftRemind `json:"remind"`
	}
	e.Request.Body = http.MaxBytesReader(e.Response, e.Request.Body, 1<<14)
	if err := e.BindBody(&in); err != nil {
		return fail(e, &FieldError{"body", "The request body is not readable."})
	}
	if err := s.SetDraftRemind(p, e.Request.PathValue("id"), in.Remind); err != nil {
		return composeReply(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) deleteDraftHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	if err := s.DeleteDraft(p, e.Request.PathValue("id")); err != nil {
		return composeReply(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) addAttachmentHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	e.Request.Body = http.MaxBytesReader(e.Response, e.Request.Body, maxAttachBytes+(1<<20))
	if err := e.Request.ParseMultipartForm(8 << 20); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return composeReply(e, tooBig())
		}
		return fail(e, &FieldError{"file", "Send one file as multipart form data."})
	}
	file, head, err := e.Request.FormFile("file")
	if err != nil {
		return fail(e, &FieldError{"file", "Send one file as multipart form data."})
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxAttachBytes+1))
	if err != nil {
		return fail(e, &FieldError{"file", "The file could not be read."})
	}
	ref, version, err := s.addAttachment(p, e.Request.PathValue("id"), head.Filename, head.Header.Get("Content-Type"), data, e.Request.FormValue("inline") == "1")
	if err != nil {
		return composeReply(e, err)
	}
	return e.JSON(http.StatusCreated, struct {
		AttachmentRef
		DraftVersion int `json:"draftVersion"`
	}{ref, version})
}

// getAttachmentHandler serves a picture of a draft to the editor that holds it; any other file is a download.
func (s *Service) getAttachmentHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	ref, data, err := s.ReadDraftAttachment(p, e.Request.PathValue("id"), e.Request.PathValue("attachment"))
	if err != nil {
		return composeReply(e, err)
	}
	h := e.Response.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "private, max-age=3600")
	if ref.Inline && pictureTypes[ref.Type] {
		h.Set("Content-Type", ref.Type)
	} else {
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": ref.Name}))
	}
	_, err = e.Response.Write(data)
	return err
}

func (s *Service) removeAttachmentHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	version, err := s.removeAttachment(p, e.Request.PathValue("id"), e.Request.PathValue("attachment"))
	if err != nil {
		return composeReply(e, err)
	}
	return e.JSON(http.StatusOK, map[string]int{"draftVersion": version})
}

func (s *Service) sendHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	var in struct {
		Version int     `json:"version"`
		SendAt  *string `json:"sendAt"`
	}
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	var at *time.Time
	if in.SendAt != nil && *in.SendAt != "" {
		t, perr := time.Parse(time.RFC3339, *in.SendAt)
		if perr != nil {
			return fail(e, &FieldError{"sendAt", "Give the time as 2026-11-16T07:30:00+01:00."})
		}
		at = &t
	}
	res, err := s.SendDraft(e.Request.Context(), p, e.Request.PathValue("id"), in.Version, at)
	if err != nil {
		return composeReply(e, err)
	}
	return e.JSON(http.StatusAccepted, res)
}

func (s *Service) fromHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	list, err := s.From(e.Request.Context(), p)
	if err != nil {
		return composeReply(e, err)
	}
	return e.JSON(http.StatusOK, list)
}

func (s *Service) recipientsHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	limit, _ := strconv.Atoi(e.Request.URL.Query().Get("limit"))
	hits, err := s.Recipients(e.Request.Context(), p, e.Request.URL.Query().Get("q"), limit)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, hits)
}

func (s *Service) freeHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	q := e.Request.URL.Query()
	days, _ := strconv.Atoi(q.Get("days"))
	minutes, _ := strconv.Atoi(q.Get("minutes"))
	from := q.Get("from")
	if from == "" {
		from = s.userNow().In(s.householdZone()).Format("2006-01-02")
	}
	var people []string
	for _, id := range strings.Split(q.Get("people"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			people = append(people, id)
		}
	}
	lang := q.Get("lang")
	if lang == "" && q.Get("draft") != "" {
		// The draft's own words (its subject and text, the quoted mail of a reply included) say which language the sentence is in.
		if d, err := s.GetDraft(p, q.Get("draft")); err == nil {
			lang = extract.Language(extract.Message{Text: d.Body.Text, Subject: d.Subject})
		}
	}
	res, err := s.FreeTimes(e.Request.Context(), p, from, days, minutes, people, lang)
	if err != nil {
		return composeReply(e, err)
	}
	return e.JSON(http.StatusOK, res)
}

func (s *Service) listOutboxHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	list, err := s.ListOutbox(p)
	if err != nil {
		return composeReply(e, err)
	}
	return e.JSON(http.StatusOK, list)
}

func (s *Service) undoHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	draft, err := s.Undo(e.Request.Context(), p, e.Request.PathValue("id"))
	if err != nil {
		return composeReply(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"draft": draft})
}

func (s *Service) retryHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	v, err := s.RetryOutbox(e.Request.Context(), p, e.Request.PathValue("id"))
	if err != nil {
		return composeReply(e, err)
	}
	return e.JSON(http.StatusAccepted, v)
}

func (s *Service) rescheduleHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	var in struct {
		SendAt string `json:"sendAt"`
	}
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	t, perr := time.Parse(time.RFC3339, in.SendAt)
	if perr != nil {
		return fail(e, &FieldError{"sendAt", "Give the time as 2026-11-16T07:30:00+01:00."})
	}
	v, err := s.RescheduleOutbox(p, e.Request.PathValue("id"), t)
	if err != nil {
		return composeReply(e, err)
	}
	return e.JSON(http.StatusOK, v)
}
