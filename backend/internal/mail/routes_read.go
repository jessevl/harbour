// @file routes_read.go
// @description The HTTP handlers of docs/api/mail.md "Reading": GET /api/mail/messages/{id}/body (the sanitized document, text, images, trackers, attachments, height; \Seen at the provider unless peek), GET /api/mail/messages/{id}/attachments/{part} (downloads only), PUT /api/mail/senders/{address} and the public GET /api/mail/img/{token}. Each but the image proxy starts with household.Require (adults); a message in a conversation the caller cannot read does not exist for them (404).
// Used by: routes_accounts.go (RegisterRoutes calls registerReadRoutes).
//
// These are the only routes that carry a message body, so the reading rows of mail_matrix_test.go check that the body
// marker reaches exactly the people who may read the conversation. \Seen is set only for the people of the account:
// another adult reading a Home mailbox conversation reads their own mailbox.
package mail

import (
	"bytes"
	"context"
	"mime"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
)

func registerReadRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	r.GET("/api/mail/messages/{id}/body", s.bodyHandler)
	r.GET("/api/mail/messages/{id}/attachments/{part}", s.attachmentHandler)
	r.PUT("/api/mail/senders/{address}", s.putSenderHandler)
	r.GET("/api/mail/img/{token}", s.imgHandler)
	r.GET(measurePath, measureHandler)
	registerUnsubscribeRoutes(r, s)
}

// BodyView is the answer of the body endpoint.
type BodyView struct {
	ID     string `json:"id"`
	Format string `json:"format"`
	HTML   string `json:"html"`
	Text   string `json:"text"`
	Quoted struct {
		Folded bool `json:"folded"`
	} `json:"quoted"`
	Images struct {
		Remote  int    `json:"remote"`
		Blocked bool   `json:"blocked"`
		Sender  string `json:"sender"`
	} `json:"images"`
	Trackers struct {
		Pixels int `json:"pixels"`
		Links  int `json:"links"`
	} `json:"trackers"`
	Attachments []AttachmentView `json:"attachments"`
	Calendar    any              `json:"calendar"`
	Unsubscribe *Unsubscribe     `json:"unsubscribe"`
	Cached      bool             `json:"cached"`
	Height      int              `json:"height"`
	Truncated   bool             `json:"truncated"`
	// Designed: the HTML sets its own colours, so the dark theme inverts it (darkmail.go) and the reader offers "Show original colours".
	Designed bool `json:"designed"`
}

// loadMessage returns a message of a conversation p may read, else a 404.
func (s *Service) loadMessage(p *household.Person, id string) (*core.Record, error) {
	missing := router.NewNotFoundError("That message does not exist.", nil)
	msg, err := s.app.FindRecordById("mail_messages", id)
	if err != nil {
		return nil, missing
	}
	t, err := s.app.FindRecordById("mail_threads", msg.GetString("thread"))
	if err != nil || !s.canReadThread(p, t) {
		return nil, missing
	}
	return msg, nil
}

// requestOrigin is the address the browser reached Harbour at, for the document's policy.
func (s *Service) requestOrigin(e *core.RequestEvent) string {
	if u := s.baseURL(); u != "" {
		return u
	}
	scheme := "http"
	if e.Request.TLS != nil || e.Request.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + e.Request.Host
}

// Body reads a message for p: the sanitized document and its facts. It sets \Seen at the provider when peek is false
// and p uses the account, and extracts findings from a body that was not read for them yet.
func (s *Service) Body(ctx context.Context, p *household.Person, msg *core.Record, origin, theme string, peek bool) (BodyView, error) {
	var v BodyView
	cached := s.cache.Has(msg.Id)
	raw, err := s.MessageRaw(ctx, msg)
	if err != nil {
		return v, wrapProvider(err)
	}
	sender := strings.ToLower(msg.GetString("fromAddr"))
	var signErr error
	rd, err := ReadMessage(raw, ReadOptions{
		ImageURL: func(n int, _ string) string {
			return s.imgURL(&signErr, imgToken{U: p.ID, M: msg.Id, I: n})
		},
		PartURL: func(part string) string {
			return s.imgURL(&signErr, imgToken{U: p.ID, M: msg.Id, P: part})
		},
	})
	if err != nil {
		return v, err
	}
	if signErr != nil {
		return v, signErr
	}
	v.ID, v.Format, v.Text, v.Cached, v.Truncated = msg.Id, rd.Format, rd.Result.Text, cached, rd.Result.Truncated
	v.HTML = buildDocument(rd.Result.HTML, origin, theme)
	v.Designed = rd.Format == "html" && designedMail(rd.Result.HTML)
	v.Quoted.Folded = rd.Result.Quoted
	v.Images.Remote = len(rd.Result.Images)
	v.Images.Sender = sender
	v.Images.Blocked = v.Images.Remote > 0 && !s.imagesAllowed(p.ID, sender)
	v.Trackers.Pixels, v.Trackers.Links = rd.Result.Trackers.Pixels, rd.Result.Trackers.Links
	v.Attachments = rd.Attachments
	if v.Attachments == nil {
		v.Attachments = []AttachmentView{}
	}
	if cv := s.calendarView(raw); cv != nil {
		v.Calendar = cv
	}
	v.Height = estimateHeight(rd.Result.Text, rd.Result.Images)
	// Pictures that travel inside the mail are not remote images, but they take room in the frame too.
	for _, a := range rd.Attachments {
		if a.Inline && strings.HasPrefix(a.Type, "image/") {
			v.Height = min(v.Height+inlinePictureHeight, maxHeight)
		}
	}
	v.Unsubscribe = s.unsubscribeOf(raw)

	if msg.GetString("extractedAt") == "" {
		if err := s.ExtractMessage(ctx, msg.Id); err != nil {
			s.app.Logger().Warn("mail: findings of an opened message", "message", msg.Id, "error", err)
		}
	}
	if s.aiw != nil {
		// Its body is cached now: what Compass writes about the thread (an older thread's gist included) can be made.
		s.aiw.add(msg.GetString("thread"), true)
	}
	if !peek && !msg.GetBool("seen") {
		if acc, err := s.app.FindRecordById("mail_accounts", msg.GetString("account")); err == nil && canUse(p, acc) {
			seen := true
			// Reading must not fail because the provider refused a flag: the person has the message in front of them.
			if err := s.SetFlags(ctx, p, []string{msg.Id}, &seen, nil); err != nil {
				s.app.Logger().Warn("mail: could not set \\Seen", "message", msg.Id, "error", err)
			}
		}
	}
	return v, nil
}

// imgURL signs a token for the proxy; a failure is kept in *errp and answers "" (the image is dropped).
func (s *Service) imgURL(errp *error, t imgToken) string {
	t.E = time.Now().Unix() + int64(imgTokenTTL.Seconds())
	tok, err := s.signImg(t)
	if err != nil {
		*errp = err
		return ""
	}
	return "/api/mail/img/" + tok
}

func (s *Service) bodyHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	msg, err := s.loadMessage(p, e.Request.PathValue("id"))
	if err != nil {
		return err
	}
	q := e.Request.URL.Query()
	peek := q.Get("peek") == "1" || q.Get("peek") == "true"
	v, err := s.Body(e.Request.Context(), p, msg, s.requestOrigin(e), q.Get("theme"), peek)
	if err != nil {
		return reply(e, err)
	}
	e.Response.Header().Set("Cache-Control", "private, no-store")
	return e.JSON(http.StatusOK, v)
}

// downloadType is the Content-Type an attachment is served with: its own unless a browser could run it.
func downloadType(t string) string {
	l := strings.ToLower(t)
	if l == "" || strings.Contains(l, "html") || strings.Contains(l, "xml") || strings.Contains(l, "script") || strings.HasPrefix(l, "multipart/") {
		return "application/octet-stream"
	}
	return t
}

// inlineType is the type a part may be shown with in the browser, from its bytes: a raster image (never SVG) or a PDF.
func inlineType(b []byte) string {
	if t := sniffImage(b); t != "" {
		return t
	}
	if bytes.HasPrefix(b, []byte("%PDF-")) {
		return "application/pdf"
	}
	return ""
}

func (s *Service) attachmentHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	msg, err := s.loadMessage(p, e.Request.PathValue("id"))
	if err != nil {
		return err
	}
	raw, err := s.MessageRaw(e.Request.Context(), msg)
	if err != nil {
		return reply(e, wrapProvider(err))
	}
	part := PartOf(raw, e.Request.PathValue("part"))
	if part == nil {
		return router.NewNotFoundError("That attachment does not exist.", nil)
	}
	// ?inline=1 asks to show the part in the browser. Only a sniffed raster image or PDF is: the type written
	// in the mail is never trusted, and SVG, HTML and everything else stay downloads.
	kind, typ := "attachment", downloadType(part.Type)
	if e.Request.URL.Query().Get("inline") == "1" {
		if t := inlineType(part.Data); t != "" {
			kind, typ = "inline", t
		}
	}
	disp := mime.FormatMediaType(kind, map[string]string{"filename": part.Name})
	if disp == "" {
		disp = kind
	}
	h := e.Response.Header()
	h.Set("Content-Disposition", disp)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox")
	h.Set("Cache-Control", "private, no-store")
	return e.Blob(http.StatusOK, typ, part.Data)
}

// measureHandler serves the height reporter of the reader's page: public, the same text for everyone.
func measureHandler(e *core.RequestEvent) error {
	h := e.Response.Header()
	h.Set("Content-Type", "text/javascript; charset=utf-8")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "public, max-age=86400")
	return e.String(http.StatusOK, measureScript)
}
