// @file notify.go
// @description Announcements and deliveries: realtime topics `care` and `care/asks` (dates and ids only, never care data), and sending an ask to its helpers with one-time answer links.
// Used by: every handler that writes; asklinks.go for the public answer endpoints.
//
// `care` goes to adults; kids get it when the change names them, then refetch what they may see. Asks go to
// helpers through the Notifier (push) with two links each; the stub notifier records and delivers none, which the
// ask's `sent` says ("none").
package care

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/care/model"
	"harbour/internal/realtime"
)

// Realtime topics.
const (
	TopicCare = "care"
	TopicAsks = "care/asks"
)

// publish announces that the care of the dates changed. Empty dates mean "everything". affected are the people the
// change names: kids and helpers receive the message only when they are among them.
// It first writes the plan's handoff events again (plansync.go), so the calendar follows every care write.
func (s *Service) publish(from, to model.Date, affected ...string) {
	s.syncPlanQuietly()
	msg := map[string]any{"version": fmt.Sprint(s.deps.Now().UnixNano()), "from": from, "to": to}
	realtime.Publish(s.app, TopicCare, func(viewer *core.Record) (any, bool) {
		switch viewer.GetString("role") {
		case model.RoleAdult:
			return msg, true
		case model.RoleKid:
			return msg, containsStr(affected, viewer.Id)
		}
		return nil, false
	})
}

// publishAsk announces that an ask was made or changed.
func (s *Service) publishAsk(id string) {
	rec, err := s.app.FindRecordById(tAsks, id)
	if err != nil {
		return
	}
	msg := map[string]any{"id": id, "state": rec.GetString("state")}
	realtime.Publish(s.app, TopicAsks, func(viewer *core.Record) (any, bool) {
		switch viewer.GetString("role") {
		case model.RoleAdult:
			return msg, true
		}
		return nil, false
	})
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("make answer token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// dispatchAsk sends an ask to each helper it names and records how each was reached. It runs after the ask is saved;
// a failure to send is recorded as "none" and never fails the request.
func (s *Service) dispatchAsk(ctx context.Context, askID string) {
	rec, err := s.app.FindRecordById(tAsks, askID)
	if err != nil {
		return
	}
	a, _ := askOf(rec)
	w, err := s.load(ctx, nil, s.dateOr(a.Date), s.dateOr(a.Date))
	if err != nil {
		return
	}
	expires := a.Date
	if expires == "" {
		expires = w.Today.AddDays(30)
	}
	base := s.deps.PublicURL()
	sent := []askSent{}
	for _, helper := range a.To {
		n := Notification{Kind: NoticeAsk, Title: w.name(a.From) + " asks", Body: a.Text, URL: "/calendar", Tag: "ask-" + a.ID, Ask: a.ID, From: a.From}
		if token, err := newToken(); err == nil {
			if err := s.saveLink(rec.Id, helper, token, expires); err == nil {
				n.Links = &AnswerLinks{Yes: base + "/answer/" + token + "?a=yes", No: base + "/answer/" + token + "?a=no"}
			}
		}
		via, err := s.deps.Notifier.Notify(ctx, helper, n)
		if err != nil || via == "" {
			via = "none"
		}
		sent = append(sent, askSent{To: helper, Via: via, At: s.deps.Now().UTC().Format(time.RFC3339)})
	}
	rec.Set("sent", sent)
	_ = s.app.Save(rec) // the ask stands whether or not the record of its delivery is saved
}

func (s *Service) saveLink(ask, helper, token string, expires model.Date) error {
	link, err := newRecord(s.app, tLinks)
	if err != nil {
		return err
	}
	link.Set("ask", ask)
	link.Set("helper", helper)
	link.Set("tokenHash", sha(token))
	link.Set("expiresAt", string(expires))
	return s.app.Save(link)
}

// linkByToken finds an unused, unexpired link by the token in the URL.
func (s *Service) linkByToken(token string) (*core.Record, error) {
	var recs []*core.Record
	err := s.app.RecordQuery(tLinks).AndWhere(dbx.NewExp("`tokenHash` = {:h}", dbx.Params{"h": sha(token)})).Limit(1).All(&recs)
	if err != nil || len(recs) == 0 {
		return nil, notFound("Answer link")
	}
	link := recs[0]
	today, err := s.today()
	if err != nil {
		return nil, err
	}
	if link.GetString("usedAt") != "" || (link.GetString("expiresAt") != "" && string(today) > link.GetString("expiresAt")) {
		return nil, notFound("Answer link")
	}
	return link, nil
}
