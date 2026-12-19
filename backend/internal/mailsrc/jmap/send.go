// @file send.go
// @description Send: submits a message with EmailSubmission/set. The message is imported into Drafts, submitted, and on success moved to Sent and taken off $draft in the same request (onSuccessUpdateEmail), so the provider files the sent copy itself.
// Used by: jmap.go (Source as mailsrc.Sender).
package jmap

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"harbour/internal/mailsrc"
)

type identity struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

// Identities lists the addresses the provider lets the account send from (wildcards like "*@domain" included, as the
// provider names them).
func (s *Source) Identities(ctx context.Context) ([]mailsrc.Identity, error) {
	if !s.sess.hasSubmit {
		return nil, nil
	}
	b := newBatch(capMail, capSubmission)
	iid := b.add("Identity/get", s.args("ids", nil, "properties", []string{"email", "name"}))
	ans, err := s.do(ctx, b)
	if err != nil {
		return nil, err
	}
	var ids struct {
		List []identity `json:"list"`
	}
	if err := ans.decode(iid, &ids); err != nil {
		return nil, fmt.Errorf("identities: %w", err)
	}
	out := make([]mailsrc.Identity, 0, len(ids.List))
	for _, i := range ids.List {
		out = append(out, mailsrc.Identity{Email: i.Email, Name: i.Name})
	}
	return out, nil
}

// pickIdentity chooses the identity that may send as `from`: the same address, else a "*@domain" wildcard.
func pickIdentity(ids []identity, from string) (identity, bool) {
	from = strings.ToLower(strings.TrimSpace(from))
	for _, i := range ids {
		if strings.EqualFold(i.Email, from) {
			return i, true
		}
	}
	if at := strings.LastIndex(from, "@"); at >= 0 {
		for _, i := range ids {
			if strings.EqualFold(i.Email, "*"+from[at:]) {
				return i, true
			}
		}
	}
	return identity{}, false
}

// Send submits raw for delivery from `from` to rcpt.
func (s *Source) Send(ctx context.Context, from string, rcpt []string, raw []byte) error {
	if !s.sess.hasSubmit {
		return fmt.Errorf("%w: the server does not offer sending", mailsrc.ErrProtocol)
	}
	if len(rcpt) == 0 {
		return fmt.Errorf("%w: no recipients", mailsrc.ErrRejected)
	}
	blob, err := s.upload(ctx, raw)
	if err != nil {
		return err
	}
	b := newBatch(capMail, capSubmission)
	mid := b.add("Mailbox/get", s.args("ids", nil, "properties", []string{"name", "parentId", "role"}))
	iid := b.add("Identity/get", s.args("ids", nil, "properties", []string{"email"}))
	ans, err := s.do(ctx, b)
	if err != nil {
		return err
	}
	var boxes struct {
		List []mailbox `json:"list"`
	}
	var ids struct {
		List []identity `json:"list"`
	}
	if err := ans.decode(mid, &boxes); err != nil {
		return fmt.Errorf("send: %w", err)
	}
	if err := ans.decode(iid, &ids); err != nil {
		return fmt.Errorf("send: %w", err)
	}
	var drafts, sent string
	for _, m := range boxes.List {
		switch m.Role {
		case "drafts":
			drafts = m.ID
		case "sent":
			sent = m.ID
		}
	}
	if drafts == "" {
		return fmt.Errorf("%w: the account has no Drafts folder", mailsrc.ErrProtocol)
	}
	who, ok := pickIdentity(ids.List, from)
	if !ok {
		return &mailsrc.RejectedError{Address: from, Detail: "this account may not send as that address"}
	}

	to := make([]map[string]string, len(rcpt))
	for i, r := range rcpt {
		to[i] = map[string]string{"email": r}
	}
	b = newBatch(capMail, capSubmission)
	imp := b.add("Email/import", s.args("emails", map[string]any{"m1": map[string]any{
		"blobId": blob, "mailboxIds": map[string]bool{drafts: true}, "keywords": map[string]bool{"$draft": true},
	}}))
	subArgs := s.args("create", map[string]any{"s1": map[string]any{
		"identityId": who.ID, "emailId": "#m1",
		"envelope": map[string]any{"mailFrom": map[string]string{"email": from}, "rcptTo": to},
	}})
	if sent != "" {
		subArgs["onSuccessUpdateEmail"] = map[string]any{"#s1": map[string]any{
			"keywords/$draft": nil, "mailboxIds/" + drafts: nil, "mailboxIds/" + sent: true,
		}}
	} else {
		subArgs["onSuccessDestroyEmail"] = []string{"#s1"}
	}
	sub := b.add("EmailSubmission/set", subArgs)
	ans, err = s.do(ctx, b)
	if err != nil {
		return err
	}
	var imported setResult
	if err := ans.decode(imp, &imported); err != nil {
		return fmt.Errorf("send: %w", err)
	}
	if e, bad := imported.NotCreated["m1"]; bad {
		return fmt.Errorf("send: %w", e.err())
	}
	var made setResult
	if err := ans.decode(sub, &made); err != nil {
		s.dropDraft(ctx, imported.Created["m1"].ID)
		return fmt.Errorf("send: %w", err)
	}
	if e, bad := made.NotCreated["s1"]; bad {
		s.dropDraft(ctx, imported.Created["m1"].ID)
		return rejection(e, rcpt)
	}
	return nil
}

// dropDraft removes the imported copy of a message that was not sent, so a refused send leaves no draft behind.
func (s *Source) dropDraft(ctx context.Context, id string) {
	if id != "" {
		_ = s.emailSet(ctx, nil, []string{id})
	}
}

// rejection turns a notCreated EmailSubmission into a RejectedError naming the recipient when the server did.
func rejection(e setError, rcpt []string) error {
	detail := e.Type
	if e.Description != "" {
		detail += ": " + e.Description
	}
	addr := ""
	if len(e.InvalidRecipients) > 0 {
		addr = e.InvalidRecipients[0]
		if i := slices.IndexFunc(rcpt, func(r string) bool { return strings.EqualFold(r, addr) }); i >= 0 {
			addr = rcpt[i]
		}
	}
	return &mailsrc.RejectedError{Address: addr, Detail: detail}
}
