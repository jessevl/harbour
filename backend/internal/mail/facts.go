// @file facts.go
// @description What mail tells family (family.MailFacts): the oldest finding offered on a day in a thread the viewer reads, as Today's question ("De Rozenhoek school: 3 found in Sports day on Friday 13 November", action open-mail).
// Used by: internal/server (family.SetMail).
package mail

import (
	"context"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/family"
	"harbour/internal/household"
	"harbour/internal/stamp"
)

// Facts is the Service as family.MailFacts.
func (s *Service) Facts() family.MailFacts { return mailFacts{s} }

type mailFacts struct{ s *Service }

// OfferedToday is the oldest finding offered on day in a thread the viewer reads, or nil.
func (f mailFacts) OfferedToday(_ context.Context, viewer *core.Record, day time.Time) (*family.Question, error) {
	if viewer.GetString("role") != string(household.RoleAdult) {
		return nil, nil
	}
	p := &household.Person{ID: viewer.Id, Role: household.RoleAdult}
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, f.s.householdZone())
	var rows []struct {
		Thread string `db:"thread"`
	}
	err := f.s.app.DB().NewQuery(`SELECT thread FROM mail_findings WHERE kind IN ('event', 'invite') AND state = 'offered' AND created >= {:from} AND created < {:to} ORDER BY created ASC, id ASC LIMIT 50`).
		Bind(dbx.Params{"from": ledgerTime(start), "to": ledgerTime(start.AddDate(0, 0, 1))}).All(&rows)
	if err != nil {
		return nil, fmt.Errorf("list findings offered on %s: %w", start.Format("2006-01-02"), err)
	}
	for _, r := range rows {
		t, err := f.s.app.FindRecordById("mail_threads", r.Thread)
		if err != nil || !f.s.canReadThread(p, t) || t.GetBool("muted") {
			continue
		}
		n := t.GetInt("findingsOffered")
		if n == 0 {
			continue
		}
		return &family.Question{Kind: "finding", Text: fmt.Sprintf("%s: %d found in %s", f.s.firstSender(t.Id), n, t.GetString("subject")), Thread: t.Id, Action: "open-mail"}, nil
	}
	return nil, nil
}

// firstSender is the name of whoever wrote the first message of a thread.
func (s *Service) firstSender(threadID string) string {
	var row struct {
		Name string `db:"fromName"`
		Addr string `db:"fromAddr"`
	}
	if err := s.app.DB().NewQuery("SELECT fromName, fromAddr FROM mail_messages WHERE thread = {:t} ORDER BY date ASC LIMIT 1").Bind(dbx.Params{"t": threadID}).One(&row); err != nil {
		return "Mail"
	}
	if strings.TrimSpace(row.Name) != "" {
		return row.Name
	}
	return row.Addr
}

// Stamp is a cheap version of what OfferedToday reads: the findings, the threads they sit in and the accounts that say
// who may read them (stamp.Tables). It moves on every new message; it never stays still when an offer changes.
func (f mailFacts) Stamp(context.Context) (string, error) {
	return stamp.Tables(f.s.app, "mail_findings", "mail_threads", "mail_accounts")
}
