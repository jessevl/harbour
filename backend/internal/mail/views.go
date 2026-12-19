// @file views.go
// @description The JSON shapes of docs/api/mail.md for threads and messages: the thread row (who line, participants with cards and hues, its chip and whether it is in the Inbox, findings counts and line, flags) and the messages of a thread, oldest first. No body, no attachments list (reading is read.go), no subject in realtime.
// Used by: boxes.go, trays.go, actions.go, search.go.
//
// A viewer-specific part is small: "you" in the who line and `me` on participants are the caller's own addresses.
package mail

import (
	"context"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/household"
	"harbour/internal/logos"
)

// PersonRef is a participant of a thread in the API.
type PersonRef struct {
	Name    string  `json:"name"`
	Address string  `json:"address"`
	Me      bool    `json:"me"`
	Card    string  `json:"card"`
	Hue     *string `json:"hue"`
	// Org is the registrable domain of an organisation sender, whose logo GET /api/mail/logo/{domain} answers; "" for
	// a person (senderlook.go).
	Org string `json:"org"`
	// Photo is the picture of the sender's card in the Family book, "" when it has none.
	Photo string `json:"photo"`
}

// FindingsView is the findings summary of a thread row.
type FindingsView struct {
	Offered  int      `json:"offered"`
	Accepted int      `json:"accepted"`
	Kinds    []string `json:"kinds"`
	Line     string   `json:"line"`
}

// ThreadView is a thread row.
type ThreadView struct {
	ID             string       `json:"id"`
	Account        string       `json:"account"`
	Subject        string       `json:"subject"`
	Who            string       `json:"who"`
	Participants   []PersonRef  `json:"participants"`
	Count          int          `json:"count"`
	Unread         bool         `json:"unread"`
	LastDate       string       `json:"lastDate"`
	Snippet        string       `json:"snippet"`
	Chip           string       `json:"chip"`
	ChipManual     bool         `json:"chipManual"`
	Inbox          bool         `json:"inbox"`
	Folders        []string     `json:"folders"`
	HasAttachments bool         `json:"hasAttachments"`
	Findings       FindingsView `json:"findings"`
	Muted          bool         `json:"muted"`
	Draft          bool         `json:"draft"`
	Flagged        bool         `json:"flagged"`
	Home           bool         `json:"home"`
	SnoozedUntil   string       `json:"snoozedUntil"`     // ISO time the thread wakes; "" when it is not waiting
	Woke           bool         `json:"woke"`             // woke in the last 24 hours ("Back from snooze")
	NoReply        bool         `json:"noReply"`          // a reminder found no reply in the last 7 days ("No reply yet")
	AILine         *AIText      `json:"aiLine,omitempty"` // an Updates mail's "what's in it", by Compass
}

// MessageView is one message of a thread in the API.
type MessageView struct {
	ID          string           `json:"id"`
	MessageID   string           `json:"messageId"`
	From        PersonRef        `json:"from"`
	To          []PersonRef      `json:"to"`
	Cc          []PersonRef      `json:"cc"`
	Date        string           `json:"date"`
	Snippet     string           `json:"snippet"`
	Seen        bool             `json:"seen"`
	Flagged     bool             `json:"flagged"`
	Answered    bool             `json:"answered"`
	Folder      string           `json:"folder"`
	Attachments []AttachmentView `json:"attachments"`
	Findings    []string         `json:"findings"`
}

// viewer carries what depends on who asks.
type viewer struct {
	p      *household.Person
	loc    *time.Location
	mine   map[string]bool   // the caller's addresses
	hues   map[string]string // household members' addresses (sign-in and mail accounts) -> their hue
	home   map[string]bool   // registrable domains of those addresses
	cards  Cards
	accsOf map[string]*core.Record
}

// newViewer prepares the lookups of one request.
func (s *Service) newViewer(p *household.Person) (*viewer, error) {
	v := &viewer{p: p, loc: s.householdZone(), mine: map[string]bool{}, hues: map[string]string{}, home: map[string]bool{}, cards: s.cards, accsOf: map[string]*core.Record{}}
	if p.Email != "" {
		v.mine[strings.ToLower(p.Email)] = true
	}
	accs, err := s.accountsOf(p)
	if err != nil {
		return nil, err
	}
	for _, a := range accs {
		v.mine[strings.ToLower(a.GetString("address"))] = true
		for _, al := range aliasesOf(a) {
			v.mine[al.Address] = true
		}
		v.accsOf[a.Id] = a
	}
	users, err := s.app.FindRecordsByFilter("users", "1=1", "", 0, 0)
	if err == nil {
		hueOfUser := map[string]string{}
		for _, u := range users {
			hueOfUser[u.Id] = u.GetString("hue")
			v.member(u.GetString("email"), u.GetString("hue"))
		}
		// Every member's mail accounts are theirs too; the Home mailbox (no owner) belongs to no one in particular.
		all, err := s.app.FindRecordsByFilter("mail_accounts", "owner != ''", "", 0, 0)
		if err == nil {
			for _, a := range all {
				h := hueOfUser[a.GetString("owner")]
				v.member(a.GetString("address"), h)
				for _, al := range aliasesOf(a) {
					v.member(al.Address, h)
				}
			}
		}
	}
	return v, nil
}

// member records a household member's address and its hue.
func (v *viewer) member(addr, hue string) {
	a := strings.ToLower(strings.TrimSpace(addr))
	if a == "" {
		return
	}
	if hue != "" {
		v.hues[a] = hue
	}
	if d := logos.OrgDomain(a); d != "" {
		v.home[d] = true
	}
}

// householdZone is the household's time zone, UTC without one.
func (s *Service) householdZone() *time.Location {
	recs, err := s.app.FindRecordsByFilter("household", "1=1", "", 1, 0)
	if err == nil && len(recs) > 0 {
		if loc, err := time.LoadLocation(recs[0].GetString("timeZone")); err == nil {
			return loc
		}
	}
	return time.UTC
}

func (v *viewer) ref(name, addr string) PersonRef {
	a := strings.ToLower(addr)
	ref := PersonRef{Name: name, Address: addr, Me: v.mine[a]}
	card := v.cards.Sender(context.Background(), a)
	if card != nil {
		ref.Card = card.UID
		if card.Photo != "" {
			ref.Photo = "/api/contacts/cards/" + card.Photo + "/photo"
		}
	}
	hue, org := "", ""
	switch h, ok := v.hues[a]; {
	case ok:
		hue = h
	case ref.Me && v.p.Hue != "":
		hue = v.p.Hue
	case strings.TrimSpace(a) != "" && !ref.Me:
		hue, org = senderLook(a, card, v.home)
	}
	if hue != "" {
		ref.Hue = &hue
	}
	ref.Org = org
	return ref
}

func (v *viewer) time(t string) string {
	parsed, err := time.Parse("2006-01-02 15:04:05.000Z", t)
	if err != nil {
		return t
	}
	return parsed.In(v.loc).Format(time.RFC3339)
}

func firstName(name, addr string) string {
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	local, _, _ := strings.Cut(addr, "@")
	return local
}

// whoLine writes the participants: first names in order of first message, "you" for the caller, at
// most three and then "+N". A sender on their own keeps the whole name (the seed's "De Rozenhoek school"); in a conversation
// the others are first names (the seed's "Koos, you").
func whoLine(parts []PersonRef) string {
	alone := len(parts) == 1 && !parts[0].Me
	var names []string
	for _, p := range parts {
		switch {
		case p.Me:
			names = append(names, "you")
		case alone && strings.TrimSpace(p.Name) != "":
			names = append(names, strings.TrimSpace(p.Name))
		default:
			names = append(names, firstName(p.Name, p.Address))
		}
	}
	if len(names) <= 3 {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s +%d", strings.Join(names[:3], ", "), len(names)-3)
}

var kindWords = map[string]string{"event": "an event", "invite": "an invitation"}

func findingsLine(offered, accepted int, kinds []string) string {
	switch {
	case offered > 0 && accepted > 0:
		return fmt.Sprintf("Added to the calendar · %d left to decide", offered)
	case offered > 0:
		var words []string
		for _, k := range kinds {
			if w := kindWords[k]; w != "" {
				words = append(words, w)
			}
		}
		return fmt.Sprintf("%d found: %s", offered, strings.Join(words, ", "))
	case accepted > 0:
		return "Added to the calendar"
	}
	return ""
}

func jsonList[T any](rec *core.Record, field string) []T {
	var out []T
	_ = rec.UnmarshalJSONField(field, &out)
	if out == nil {
		out = []T{}
	}
	return out
}

// threadView builds the row of a thread for a viewer.
func (s *Service) threadView(v *viewer, t *core.Record) (ThreadView, error) {
	parts := []PersonRef{}
	for _, p := range jsonList[participant](t, "participants") {
		parts = append(parts, v.ref(p.Name, p.Address))
	}
	acc := v.accsOf[t.GetString("account")]
	if acc == nil {
		acc, _ = s.app.FindRecordById("mail_accounts", t.GetString("account"))
	}
	kinds := jsonList[string](t, "findingKinds")
	offered, accepted := t.GetInt("findingsOffered"), t.GetInt("findingsAccepted")
	view := ThreadView{
		ID: t.Id, Account: t.GetString("account"), Subject: t.GetString("subject"), Who: whoLine(parts), Participants: parts,
		Count: t.GetInt("count"), Unread: t.GetInt("unread") > 0, LastDate: v.time(t.GetDateTime("lastDate").String()), Snippet: t.GetString("snippet"),
		Chip: stored(t.GetString("chip")), ChipManual: t.GetBool("manualChip"), Inbox: t.GetBool("inbox"), HasAttachments: t.GetBool("hasAttachments"),
		Findings: FindingsView{Offered: offered, Accepted: accepted, Kinds: kinds, Line: findingsLine(offered, accepted, kinds)},
		Muted:    t.GetBool("muted"), Home: acc != nil && isHome(acc),
	}
	if until := t.GetDateTime("snoozedUntil"); !until.IsZero() && until.Time().After(s.now()) {
		view.SnoozedUntil = until.Time().In(v.loc).Format(time.RFC3339)
	}
	if woke := t.GetDateTime("wokeAt"); !woke.IsZero() && s.now().Sub(woke.Time()) < wokeWindow {
		view.Woke = true
	}
	if at := t.GetDateTime("remindedAt"); !at.IsZero() && s.now().Sub(at.Time()) < noReplyAfter {
		view.NoReply = true
	}
	var rows []struct {
		Role    string `db:"role"`
		Draft   bool   `db:"draft"`
		Flagged bool   `db:"flagged"`
	}
	err := s.app.DB().NewQuery(`SELECT DISTINCT COALESCE(f.role, '') AS role, m.draft, m.flagged FROM mail_messages m JOIN mail_folders f ON f.id = m.folder WHERE m.thread = {:t}`).
		Bind(dbx.Params{"t": t.Id}).All(&rows)
	if err != nil {
		return view, fmt.Errorf("read folders of thread %s: %w", t.Id, err)
	}
	seen := map[string]bool{}
	view.Folders = []string{}
	for _, r := range rows {
		if r.Role != "" && !seen[r.Role] {
			seen[r.Role] = true
			view.Folders = append(view.Folders, r.Role)
		}
		view.Draft = view.Draft || r.Draft
		view.Flagged = view.Flagged || r.Flagged
	}
	return view, nil
}

// messageViews lists a thread's messages, oldest first.
func (s *Service) messageViews(v *viewer, threadID string) ([]MessageView, error) {
	recs, err := s.app.FindRecordsByFilter("mail_messages", "thread = {:t}", "date,created", 0, 0, dbx.Params{"t": threadID})
	if err != nil {
		return nil, fmt.Errorf("list messages of thread %s: %w", threadID, err)
	}
	roles := map[string]string{}
	out := make([]MessageView, 0, len(recs))
	for _, m := range recs {
		fid := m.GetString("folder")
		if _, ok := roles[fid]; !ok {
			if fr, err := s.app.FindRecordById("mail_folders", fid); err == nil {
				roles[fid] = fr.GetString("role")
				if roles[fid] == "" {
					roles[fid] = fr.GetString("path")
				}
			}
		}
		var to, cc []PersonRef
		for _, a := range jsonList[map[string]string](m, "to") {
			to = append(to, v.ref(a["name"], a["address"]))
		}
		for _, a := range jsonList[map[string]string](m, "cc") {
			cc = append(cc, v.ref(a["name"], a["address"]))
		}
		if to == nil {
			to = []PersonRef{}
		}
		if cc == nil {
			cc = []PersonRef{}
		}
		out = append(out, MessageView{
			ID: m.Id, MessageID: m.GetString("messageId"), From: v.ref(m.GetString("fromName"), m.GetString("fromAddr")), To: to, Cc: cc,
			Date: v.time(m.GetDateTime("date").String()), Snippet: m.GetString("snippet"), Seen: m.GetBool("seen"), Flagged: m.GetBool("flagged"),
			Answered: m.GetBool("answered"), Folder: roles[fid], Attachments: s.attachmentsOf(m), Findings: []string{},
		})
	}
	return out, nil
}
