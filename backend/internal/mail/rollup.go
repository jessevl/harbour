// @file rollup.go
// @description The rollup of a thread (docs/api/mail.md, "Found in this thread"): reconcileThread runs extract.Thread over the thread's cached messages and stores the result (a later finding with the same key supersedes the earlier, a release by someone else supersedes the reader's car finding, an accepted older finding stays accepted), addRollup puts the standing findings and each message's finding ids into the thread's answer.
// Used by: findings.go (the body hook, ExtractMessage), trays.go (through SetThreadDetail).
//
// A thread whose older messages are no longer cached is read from the ones that are: their stored findings stand in for
// the rest (rows of messages that were not read are left alone).
package mail

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	"harbour/internal/calendar"
	"harbour/internal/extract"
	"harbour/internal/household"
)

// reconcileThread brings the stored findings of a thread in line with what its cached messages say.
func (s *Service) reconcileThread(ctx context.Context, threadID string) error {
	mu := s.threadLock(threadID)
	mu.Lock()
	defer mu.Unlock()
	return s.reconcileUnlocked(ctx, threadID)
}

// reconcileUnlocked is reconcileThread for a caller that holds the thread's lock.
func (s *Service) reconcileUnlocked(ctx context.Context, threadID string) error {
	thr, err := s.app.FindRecordById("mail_threads", threadID)
	if err != nil {
		return nil // gone meanwhile
	}
	acc, err := s.app.FindRecordById("mail_accounts", thr.GetString("account"))
	if err != nil {
		return nil
	}
	rows, err := s.threadMessages(threadID)
	if err != nil {
		return err
	}
	var ms []extract.Message
	read := map[string]bool{}
	for _, r := range rows {
		if raw, ok := s.cache.Get(r.ID); ok {
			m := r.extractMessage(bodyText(raw))
			if r.IMIP == "REQUEST" || r.IMIP == "CANCEL" || r.IMIP == "PUBLISH" { // extract reads the invitation or the calendar file itself, not only its method
				if part := calendarPart(raw); part != nil {
					cal := string(part)
					m.Calendar = &cal
				}
			}
			ms = append(ms, m)
			read[r.ID] = true
		}
	}
	if len(ms) == 0 {
		return nil
	}
	cx, err := s.extractCx(ctx, acc, ms[0].Date)
	if err != nil {
		return err
	}
	_, all := extract.Thread(ms, cx)
	existing, err := s.findingRows(threadID)
	if err != nil {
		return err
	}
	byKey := map[string]*core.Record{}
	for _, r := range existing {
		byKey[rowKey(r.GetString("message"), r.GetString("key"))] = r
	}
	col, err := s.app.FindCollectionByNameOrId("mail_findings")
	if err != nil {
		return fmt.Errorf("find mail_findings: %w", err)
	}
	langs := map[string]string{}
	for _, m := range ms {
		langs[m.ID] = extract.Language(m)
	}
	loc, tz := cx.Location(), cx.TZ
	ids, seen := map[string]string{}, map[string]bool{}

	for _, f := range all {
		k := rowKey(f.Message, f.Key)
		seen[k] = true
		rec := byKey[k]
		if rec != nil && actedState(rec.GetString("state")) {
			ids[k] = rec.Id
			continue
		}
		if rec == nil {
			rec = core.NewRecord(col)
			rec.Set("thread", threadID)
			rec.Set("message", f.Message)
			rec.Set("kind", f.Kind)
			rec.Set("key", f.Key)
			if at, err := types.ParseDateTime(calendar.Now().UTC()); err == nil {
				rec.SetRaw("created", at) // PocketBase keeps a created date set with SetRaw
			}
			// the household's clock, so "offered today" follows HARBOUR_NOW as the rest of Today does
			byKey[k] = rec
		}
		payload, err := payloadOf(f, langs[f.Message], tz)
		if err != nil {
			return fmt.Errorf("encode finding %s: %w", f.Key, err)
		}
		rec.Set("state", f.State)
		rec.Set("confidence", f.Confidence)
		rec.Set("evidence", clipText(f.Evidence, 1000))
		rec.Set("payload", json.RawMessage(payload))
		rec.Set("match", matchValue(matchOf(f.Event, loc)))
		if err := s.app.Save(rec); err != nil {
			return fmt.Errorf("save finding %s: %w", f.Key, err)
		}
		ids[k] = rec.Id
	}

	// A finding replaced by a later message points at the finding that replaced it.
	for _, f := range all {
		if f.State != extract.StateSuperseded {
			continue
		}
		rec := byKey[rowKey(f.Message, f.Key)]
		if rec == nil || actedState(rec.GetString("state")) {
			continue
		}
		by := ""
		for i := range all {
			if g := &all[i]; g.Message == f.SupersededBy && g.Replaces(&f) {
				by = ids[rowKey(g.Message, g.Key)]
			}
		}
		if rec.GetString("supersededBy") != by {
			rec.Set("supersededBy", by)
			if err := s.app.Save(rec); err != nil {
				return fmt.Errorf("save finding %s: %w", f.Key, err)
			}
		}
	}

	if err := s.offerReleases(col, all, byKey, seen, threadID, langs, tz); err != nil {
		return err
	}
	for k, r := range byKey {
		if !r.IsNew() && !standingKind(r.GetString("kind")) { // a stored row of a kind that is no finding (a bring note, a closure, a sign-up)
			if err := s.app.Delete(r); err != nil {
				return fmt.Errorf("delete finding %s: %w", r.Id, err)
			}
			continue
		}
		if seen[k] || actedState(r.GetString("state")) || !read[r.GetString("message")] || r.IsNew() {
			continue
		}
		if err := s.app.Delete(r); err != nil {
			return fmt.Errorf("delete finding %s: %w", r.Id, err)
		}
	}
	return nil
}

// standingKind is a kind of finding that is still made: an event, an invitation or a calendar file.
func standingKind(kind string) bool {
	return kind == extract.KindEvent || kind == extract.KindInvite || kind == extract.KindIcs
}

func actedState(st string) bool { return st == StateAccepted || st == StateDismissed }

func matchValue(m *storedMatch) any {
	if m == nil {
		return nil
	}
	return m
}

// offerReleases handles a release of an accepted car finding: when someone else will drive on a day the reader had
// accepted, the calendar still says the reader drives, so a new finding offers Update with car false.
func (s *Service) offerReleases(col *core.Collection, all []extract.Finding, byKey map[string]*core.Record, seen map[string]bool, threadID string, langs map[string]string, tz string) error {
	for i, f := range all {
		if f.State != extract.StateSuperseded || f.Kind != extract.KindEvent || !f.Event.Car {
			continue
		}
		old := byKey[rowKey(f.Message, f.Key)]
		if old == nil || old.GetString("state") != StateAccepted {
			continue
		}
		replaced := false
		for _, g := range all[i+1:] {
			replaced = replaced || g.Key == f.Key
		}
		if replaced {
			continue
		}
		var m storedMatch
		if raw := old.GetString("match"); raw != "" && raw != "null" {
			_ = json.Unmarshal([]byte(raw), &m)
		}
		if m.Object == "" {
			var res struct {
				Objects []struct {
					ID string `json:"id"`
				} `json:"objects"`
			}
			_ = json.Unmarshal([]byte(old.GetString("result")), &res)
			if len(res.Objects) == 0 {
				continue
			}
			m = storedMatch{Object: res.Objects[0].ID}
		}
		m.Changes = map[string]any{"car": false}
		key := f.Key + "|release"
		k := rowKey(f.SupersededBy, key)
		seen[k] = true
		rec := byKey[k]
		if rec != nil && actedState(rec.GetString("state")) {
			continue
		}
		if rec == nil {
			rec = core.NewRecord(col)
			rec.Set("thread", threadID)
			rec.Set("message", f.SupersededBy)
			rec.Set("kind", extract.KindEvent)
			rec.Set("key", key)
			byKey[k] = rec
		}
		rel := f
		rel.Event = &extract.EventData{}
		*rel.Event = *f.Event
		rel.Event.Car = false
		payload, err := payloadOf(rel, langs[f.SupersededBy], tz)
		if err != nil {
			return err
		}
		rec.Set("state", extract.StateOffered)
		rec.Set("confidence", f.Confidence)
		rec.Set("evidence", clipText(f.Evidence, 1000))
		rec.Set("payload", json.RawMessage(payload))
		rec.Set("match", m)
		if err := s.app.Save(rec); err != nil {
			return fmt.Errorf("save release finding: %w", err)
		}
	}
	return nil
}

// addRollup fills the findings, each message's finding ids of a thread's answer.
func (s *Service) addRollup(p *household.Person, t *core.Record, d *ThreadDetail) {
	recs, err := s.findingRows(t.Id)
	if err != nil {
		s.app.Logger().Warn("mail: rollup", "thread", t.Id, "error", err)
		return
	}
	// The account's owner, so an offered event in the reader's own mail shows as for them; "" for the Home mailbox.
	owner, reader := "", ""
	if p != nil {
		reader = p.ID
	}
	if acc, err := s.app.FindRecordById("mail_accounts", t.GetString("account")); err == nil {
		owner = acc.GetString("owner")
	}
	var standing []FindingView
	for _, r := range recs {
		if st := r.GetString("state"); st == extract.StateSuperseded || st == StateDismissed || !standingKind(r.GetString("kind")) {
			continue
		}
		standing = append(standing, withReader(viewOfFinding(r), owner, reader))
	}
	standing = onePerThing(standing, d.Messages)
	sort.SliceStable(standing, func(i, j int) bool { return sortDay(standing[i]) < sortDay(standing[j]) })
	d.Findings = make([]any, 0, len(standing))
	byMessage := map[string][]string{}
	for _, f := range standing {
		d.Findings = append(d.Findings, f)
		byMessage[f.Message] = append(byMessage[f.Message], f.ID)
	}
	for i := range d.Messages {
		if ids := byMessage[d.Messages[i].ID]; ids != nil {
			d.Messages[i].Findings = ids
		}
	}
}

// onePerThing leaves one line for each thing of a thread. A finding the person acted on stays stored when a later mail
// says the same again, so both would show: the later one stands in for it, but when the later one has nothing to add
// (it is known) the accepted one stays, with its Undo.
func onePerThing(fs []FindingView, messages []MessageView) []FindingView {
	at := map[string]int{}
	for i, m := range messages {
		at[m.ID] = i
	}
	thing := func(f FindingView) string {
		var inv struct {
			UID string `json:"uid"`
		}
		if f.Invite != nil && json.Unmarshal(f.Invite, &inv) == nil && inv.UID != "" {
			return "invite|" + inv.UID
		}
		return f.Key
	}
	stands := map[string]FindingView{}
	for _, f := range fs {
		k := thing(f)
		old, ok := stands[k]
		if ok && at[f.Message] < at[old.Message] {
			f, old = old, f
		}
		if ok && f.State == extract.StateKnown && old.State == StateAccepted {
			f = old
		}
		stands[k] = f
	}
	return slices.DeleteFunc(fs, func(f FindingView) bool { return stands[thing(f)].ID != f.ID })
}

// sortDay is the day a finding is ordered by in the rollup; findings without one come last.
func sortDay(f FindingView) string {
	var v struct {
		Start struct{ Date, DateTime string } `json:"start"`
	}
	for _, raw := range []json.RawMessage{f.Event, f.Invite, firstIcsEvent(f.Ics)} {
		if raw == nil {
			continue
		}
		_ = json.Unmarshal(raw, &v)
	}
	switch {
	case v.Start.Date != "":
		return v.Start.Date
	case v.Start.DateTime != "":
		return v.Start.DateTime[:min(10, len(v.Start.DateTime))]
	}
	return "9999-12-31"
}

// firstIcsEvent is the first event of a calendar-file finding's payload, shaped like an event so sortDay reads its start.
func firstIcsEvent(raw json.RawMessage) json.RawMessage {
	var p struct {
		Events []json.RawMessage `json:"events"`
	}
	if json.Unmarshal(raw, &p) != nil || len(p.Events) == 0 {
		return nil
	}
	return p.Events[0]
}
