// @file envelope.go
// @description The Email properties Harbour asks for and their conversion to mailsrc.Envelope: addresses, ids with angle brackets, keywords to flags, list headers, attachments and the iMIP method found in the body structure.
// Used by: sync.go, ops.go (Search).
package jmap

import (
	"context"
	"mime"
	"strings"
	"time"

	"harbour/internal/mailsrc"
)

// listHeaders are the headers of Envelope.Headers, asked for by name.
var listHeaders = []string{"List-Id", "List-Unsubscribe", "Precedence", "Auto-Submitted"}

// emailProps is the property list of every Email/get that feeds the index.
var emailProps = func() []string {
	p := []string{"id", "threadId", "mailboxIds", "keywords", "size", "receivedAt", "sentAt", "messageId", "inReplyTo",
		"references", "from", "to", "cc", "replyTo", "subject", "hasAttachment", "preview", "bodyStructure"}
	for _, h := range listHeaders {
		p = append(p, "header:"+h+":asText")
	}
	return p
}()

// bodyProps keeps the body structure small: the type, the disposition and the Content-Type header (for the iMIP method).
var bodyProps = []string{"type", "name", "disposition", "header:Content-Type:asText"}

type address struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type bodyPart struct {
	Type        string     `json:"type"`
	Name        string     `json:"name"`
	Disposition string     `json:"disposition"`
	ContentType string     `json:"header:Content-Type:asText"`
	SubParts    []bodyPart `json:"subParts"`
}

type email struct {
	ID            string          `json:"id"`
	ThreadID      string          `json:"threadId"`
	BlobID        string          `json:"blobId"`
	MailboxIDs    map[string]bool `json:"mailboxIds"`
	Keywords      map[string]bool `json:"keywords"`
	Size          int64           `json:"size"`
	ReceivedAt    time.Time       `json:"receivedAt"`
	SentAt        *time.Time      `json:"sentAt"`
	MessageID     []string        `json:"messageId"`
	InReplyTo     []string        `json:"inReplyTo"`
	References    []string        `json:"references"`
	From          []address       `json:"from"`
	To            []address       `json:"to"`
	Cc            []address       `json:"cc"`
	ReplyTo       []address       `json:"replyTo"`
	Subject       string          `json:"subject"`
	HasAttachment bool            `json:"hasAttachment"`
	Preview       string          `json:"preview"`
	BodyStructure *bodyPart       `json:"bodyStructure"`
	ListID        *string         `json:"header:List-Id:asText"`
	ListUnsub     *string         `json:"header:List-Unsubscribe:asText"`
	Precedence    *string         `json:"header:Precedence:asText"`
	AutoSubmitted *string         `json:"header:Auto-Submitted:asText"`
}

func bracket(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id = strings.Trim(strings.TrimSpace(id), "<>"); id != "" {
			out = append(out, "<"+id+">")
		}
	}
	return out
}

func addresses(l []address) []mailsrc.Address {
	var out []mailsrc.Address
	for _, a := range l {
		out = append(out, mailsrc.Address{Name: a.Name, Email: strings.ToLower(a.Email)})
	}
	return out
}

func flagsOf(k map[string]bool) mailsrc.Flags {
	return mailsrc.Flags{Seen: k["$seen"], Flagged: k["$flagged"], Answered: k["$answered"], Draft: k["$draft"]}
}

// keywordPatch turns flags into the "keywords/<name>" entries of an Email/set patch: true to set, nil to clear.
func keywordPatch(patch map[string]any, set, clear mailsrc.Flags) {
	for _, k := range []struct {
		name     string
		set, clr bool
	}{
		{"$seen", set.Seen, clear.Seen}, {"$flagged", set.Flagged, clear.Flagged},
		{"$answered", set.Answered, clear.Answered}, {"$draft", set.Draft, clear.Draft},
	} {
		switch {
		case k.clr:
			patch["keywords/"+k.name] = nil
		case k.set:
			patch["keywords/"+k.name] = true
		}
	}
}

func (e email) envelope() mailsrc.Envelope {
	env := mailsrc.Envelope{
		ID: e.ID, ThreadID: e.ThreadID, Flags: flagsOf(e.Keywords), Size: e.Size, Subject: e.Subject, Date: e.ReceivedAt,
		HasAttachments: e.HasAttachment, Preview: e.Preview, Headers: map[string]string{},
		References: bracket(e.References), To: addresses(e.To), Cc: addresses(e.Cc), ReplyTo: addresses(e.ReplyTo),
	}
	if e.SentAt != nil && !e.SentAt.IsZero() {
		env.Date = *e.SentAt
	}
	if ids := bracket(e.MessageID); len(ids) > 0 {
		env.MessageID = ids[0]
	}
	if ids := bracket(e.InReplyTo); len(ids) > 0 {
		env.InReplyTo = ids[0]
	}
	if f := addresses(e.From); len(f) > 0 {
		env.From = f[0]
	}
	for name, v := range map[string]*string{"List-Id": e.ListID, "List-Unsubscribe": e.ListUnsub, "Precedence": e.Precedence, "Auto-Submitted": e.AutoSubmitted} {
		if v != nil && strings.TrimSpace(*v) != "" {
			env.Headers[name] = strings.TrimSpace(*v)
		}
	}
	if e.BodyStructure != nil {
		env.Calendar = calendarMethod(*e.BodyStructure)
	}
	return env
}

// calendarMethod finds a text/calendar part and returns its iMIP method (PUBLISH when it names none).
func calendarMethod(p bodyPart) string {
	if mailsrc.IsCalendarFile(p.Type, p.Name) {
		if _, params, err := mime.ParseMediaType(strings.TrimSpace(p.ContentType)); err == nil && params["method"] != "" {
			return strings.ToUpper(params["method"])
		}
		return "PUBLISH"
	}
	for _, sp := range p.SubParts {
		if m := calendarMethod(sp); m != "" {
			return m
		}
	}
	return ""
}

// getEmails fetches emails by id in chunks the server accepts.
func (s *Source) getEmails(ctx context.Context, ids []string) (found []email, missing []string, err error) {
	for len(ids) > 0 {
		n := min(len(ids), s.sess.maxGet)
		b := newBatch(capMail)
		id := b.add("Email/get", s.args("ids", ids[:n], "properties", emailProps, "bodyProperties", bodyProps))
		ans, err := s.do(ctx, b)
		if err != nil {
			return nil, nil, err
		}
		var out struct {
			List     []email  `json:"list"`
			NotFound []string `json:"notFound"`
		}
		if err := ans.decode(id, &out); err != nil {
			return nil, nil, err
		}
		found, missing, ids = append(found, out.List...), append(missing, out.NotFound...), ids[n:]
	}
	return found, missing, nil
}
