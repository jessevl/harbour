// @file routes_index.go
// @description The HTTP handlers of docs/api/mail.md for the index: a thread, thread and message actions, search, the mail cache and senders not in Contacts, Block sender, and the registration of the folder, rule and saved search and reply routes (routes_folders.go, routes_rules.go, routes_saved.go). Each starts with household.Require (adults only; kids, helpers and guests have no mail) and a provider refusal answers 502 with the provider's words.
// Used by: routes_accounts.go (RegisterRoutes calls registerIndexRoutes).
//
// Mail is not per-viewer, so these routes declare no visibility exit; mail_matrix_test.go holds their rows for every viewer.
package mail

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
	"harbour/internal/jobs"
	"harbour/internal/mailsrc"
)

const cacheEmptyJob = "mail-cache-empty"

func registerIndexRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	registerFolderRoutes(r, s)
	r.GET("/api/mail/threads/{id}", s.threadHandler)
	for _, a := range []string{"archive", "unarchive", "move", "chip", "flags", "mute"} {
		r.POST("/api/mail/threads/{id}/"+a, s.threadAction(a))
	}
	r.POST("/api/mail/threads/{id}/snooze", s.snoozeHandler)
	r.GET("/api/mail/reminders", s.remindersHandler)
	r.POST("/api/mail/reminders", s.setReminderHandler)
	r.DELETE("/api/mail/reminders/{id}", s.cancelReminderHandler)
	r.POST("/api/mail/threads/{id}/home", s.homeHandler)
	r.POST("/api/mail/threads/{id}/home/undo", s.homeUndoHandler)
	r.POST("/api/mail/threads/{id}/block", s.blockHandler)
	r.POST("/api/mail/threads/bulk", s.bulkHandler)
	r.POST("/api/mail/messages/flags", s.flagsHandler)
	r.POST("/api/mail/messages/move", s.moveHandler)
	r.POST("/api/mail/messages/trash", s.trashHandler)
	r.GET("/api/mail/search", s.searchHandler)
	registerRuleRoutes(r, s)
	registerSavedRoutes(r, s)
	r.GET("/api/mail/cache", s.cacheStatsHandler)
	r.DELETE("/api/mail/cache", s.cacheEmptyHandler)
	r.GET("/api/mail/senders/unknown", s.unknownSendersHandler)
}

// reply maps an error to the API's answer: a provider failure is 502 with its words, the rest as `fail` does.
func reply(e *core.RequestEvent, err error) error {
	var pe *ProviderError
	if errors.As(err, &pe) {
		return e.JSON(http.StatusBadGateway, map[string]any{"status": http.StatusBadGateway, "message": "The mail provider did not do that.", "data": map[string]any{"detail": pe.Detail}})
	}
	return fail(e, err)
}

func adultOnly(e *core.RequestEvent) (*household.Person, error) {
	return household.Require(e, household.RoleAdult)
}

// --- a thread ---

func (s *Service) threadHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	d, err := s.GetThread(p, e.Request.PathValue("id"))
	if err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, d)
}

// --- thread and message actions ---

func (s *Service) threadAction(action string) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		p, err := adultOnly(e)
		if err != nil {
			return err
		}
		var in struct {
			Muted   *bool  `json:"muted"`
			Chip    string `json:"chip"`
			Always  bool   `json:"always"`
			Folder  string `json:"folder"`
			To      string `json:"to"`
			Seen    *bool  `json:"seen"`
			Flagged *bool  `json:"flagged"`
		}
		if action != "archive" && action != "unarchive" {
			if err := body(e, &in); err != nil {
				return fail(e, err)
			}
		}
		id, ctx := e.Request.PathValue("id"), e.Request.Context()
		var v ThreadView
		switch action {
		case "archive":
			v, err = s.SetArchived(ctx, p, id, true)
		case "unarchive":
			v, err = s.SetArchived(ctx, p, id, false)
		case "move":
			v, err = s.MoveThread(ctx, p, id, in.Folder, in.To)
		case "chip":
			v, err = s.MoveChip(ctx, p, id, in.Chip, in.Always)
		case "flags":
			v, err = s.SetThreadFlags(ctx, p, id, in.Seen, in.Flagged)
		case "mute":
			if in.Muted == nil {
				return fail(e, &FieldError{"muted", "Say true or false."})
			}
			v, err = s.Mute(ctx, p, id, *in.Muted)
		}
		if err != nil {
			return reply(e, err)
		}
		return e.JSON(http.StatusOK, v)
	}
}

func (s *Service) blockHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	var in struct {
		Address string `json:"address"`
	}
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	res, err := s.BlockSender(e.Request.Context(), p, e.Request.PathValue("id"), in.Address)
	if err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, res)
}

func (s *Service) flagsHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	var in struct {
		IDs     []string `json:"ids"`
		Seen    *bool    `json:"seen"`
		Flagged *bool    `json:"flagged"`
	}
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	if err := s.SetFlags(e.Request.Context(), p, in.IDs, in.Seen, in.Flagged); err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"ids": in.IDs})
}

func (s *Service) moveHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	var in struct {
		IDs    []string `json:"ids"`
		Folder string   `json:"folder"`
	}
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	if err := s.MoveMessages(e.Request.Context(), p, in.IDs, in.Folder); err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"ids": in.IDs, "folder": in.Folder})
}

func (s *Service) trashHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	var in struct {
		IDs []string `json:"ids"`
	}
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	if err := s.Trash(e.Request.Context(), p, in.IDs); err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"ids": in.IDs})
}

// --- search ---

func (s *Service) searchHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	q := e.Request.URL.Query()
	limit := 30
	if l := q.Get("limit"); l != "" {
		if limit, err = strconv.Atoi(l); err != nil || limit < 1 || limit > 100 {
			return fail(e, &FieldError{"limit", "A limit is a number from 1 to 100."})
		}
	}
	query := mailsrc.Query{Text: q.Get("q"), From: q.Get("from"), To: q.Get("to"), HasAttachment: q.Get("has") == "attachment"}
	if has := q.Get("has"); has != "" && has != "attachment" {
		return fail(e, &FieldError{"has", "Has can only be attachment."})
	}
	if err := s.readSearchDays(q, &query); err != nil {
		return fail(e, err)
	}
	for _, is := range q["is"] {
		for _, v := range strings.Split(is, ",") {
			switch strings.TrimSpace(v) {
			case "unread":
				query.Unread = true
			case "starred":
				query.Flagged = true
			default:
				return fail(e, &FieldError{"is", "Is can be unread or starred."})
			}
		}
	}
	in := q.Get("in")
	if len([]rune(in)) > 255 {
		return fail(e, &FieldError{"in", "A folder name has up to 255 letters."})
	}
	res, err := s.SearchIn(e.Request.Context(), p, query, in, q.Get("account"), limit, q.Get("provider") != "0")
	if err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, res)
}

// readSearchDays reads `after` and `before`, days (YYYY-MM-DD) in the household's zone: after a day is from its
// start, before a day is until its start (so after:1 Nov before:3 Nov is the 1st and the 2nd).
func (s *Service) readSearchDays(q url.Values, query *mailsrc.Query) error {
	loc := s.householdZone()
	for _, d := range []struct {
		key string
		to  *time.Time
	}{{"after", &query.After}, {"before", &query.Before}} {
		v := strings.TrimSpace(q.Get(d.key))
		if v == "" {
			continue
		}
		t, err := time.ParseInLocation("2006-01-02", v, loc)
		if err != nil {
			return &FieldError{d.key, "A day is written as 2026-11-13."}
		}
		*d.to = t
	}
	if !query.After.IsZero() && !query.Before.IsZero() && !query.Before.After(query.After) {
		return &FieldError{"before", "Before must be a later day than after."}
	}
	return nil
}

// --- the mail cache ---

func (s *Service) cacheStatsHandler(e *core.RequestEvent) error {
	if _, err := household.RequireAdmin(e); err != nil {
		return err
	}
	st, err := s.cache.Stats()
	if err != nil {
		return e.InternalServerError("", err)
	}
	return e.JSON(http.StatusOK, st)
}

func (s *Service) cacheEmptyHandler(e *core.RequestEvent) error {
	if _, err := household.RequireAdmin(e); err != nil {
		return err
	}
	if m := jobs.Get(s.app); m != nil {
		if _, err := m.Enqueue(e.Request.Context(), cacheEmptyJob, "mailcache", time.Time{}); err != nil {
			return e.InternalServerError("", err)
		}
	} else if err := s.emptyCache(); err != nil {
		return e.InternalServerError("", err)
	}
	return e.NoContent(http.StatusAccepted)
}

// --- senders not in Contacts ---

// UnknownSender is a person who wrote but is on no card.
type UnknownSender struct {
	Address  string `json:"address"`
	Name     string `json:"name"`
	Messages int    `json:"messages"`
	Last     string `json:"last"`
}

func (s *Service) unknownSendersHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	limit := 10
	if l := e.Request.URL.Query().Get("limit"); l != "" {
		if limit, err = strconv.Atoi(l); err != nil || limit < 1 || limit > 100 {
			return fail(e, &FieldError{"limit", "A limit is a number from 1 to 100."})
		}
	}
	out, err := s.UnknownSenders(p, limit)
	if err != nil {
		return e.InternalServerError("", err)
	}
	return e.JSON(http.StatusOK, out)
}

// homeHandler moves a thread to the Home mailbox (MoveToHome); the answer carries the Undo token.
func (s *Service) homeHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	mv, err := s.MoveToHome(e.Request.Context(), p, e.Request.PathValue("id"))
	if err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, mv)
}

// homeUndoHandler takes a move back (HomeUndo).
func (s *Service) homeUndoHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	var in struct {
		Undo string `json:"undo"`
	}
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	mv, err := s.HomeUndo(e.Request.Context(), p, e.Request.PathValue("id"), in.Undo)
	if err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, mv)
}
