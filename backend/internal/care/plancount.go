// @file plancount.go
// @description Counting the hand-changed drop-offs and pick-ups of a series on later dates that go with an ending or a replacement: the changed occurrences and deleted days of its plan events, and day changes not yet written onto them.
// Used by: rulesreplace.go (the dry run of PUT and DELETE /api/care/series/{series}).
package care

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/care/model"
	"harbour/internal/contentline"
	"harbour/internal/props"
	"harbour/internal/recur"
)

// countGoing counts the hand changes on dates from `from` on that an ending (next nil) or a replacement removes. A
// change stays with a replacement when a new rule has the same child, weekday and kind of handoff.
func (s *Service) countGoing(ctx context.Context, recs []*core.Record, from model.Date, next []model.Rule) (int, error) {
	ids := make([]string, len(next))
	goes := func(rule *core.Record, d model.Date, kind string) bool {
		_, kept := heir(rule, kind, next, ids)
		return !kept || d.Weekday() != rule.GetInt("weekday")
	}
	n := 0
	for _, rule := range recs {
		marks, err := s.changedMarks(rule, from)
		if err != nil {
			return 0, err
		}
		for _, m := range marks {
			if d, kind, ok := legParts(m.GetString("leg")); ok && isHandChange(m) && goes(rule, d, kind) {
				n++
			}
		}
	}
	oneOffs, err := s.seriesOneOffs(ctx, recs, from)
	if err != nil {
		return 0, err
	}
	for _, o := range oneOffs {
		if goes(o.rule, o.date, o.kind) {
			n++
		}
	}
	return n, nil
}

// seriesOneOff is a changed or deleted occurrence of a plan event, on a leg of one of the series' rules.
type seriesOneOff struct {
	rule *core.Record
	date model.Date
	kind string
}

// seriesOneOffs reads the plan's events for the occurrences people changed or deleted from the date on, on legs of the rules.
func (s *Service) seriesOneOffs(ctx context.Context, recs []*core.Record, from model.Date) ([]seriesOneOff, error) {
	if s.store == nil {
		return nil, nil
	}
	fam, err := s.store.CollectionBySlug(ctx, "", "calendar", "family")
	if errors.Is(err, calstore.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_, h, err := s.readSettings()
	if err != nil {
		return nil, err
	}
	zone := s.zone(h)
	objs, err := s.store.List(ctx, fam.ID, true)
	if err != nil {
		return nil, fmt.Errorf("list the family calendar: %w", err)
	}
	byID := map[string]*core.Record{}
	for _, r := range recs {
		byID[r.Id] = r
	}
	// legsOf picks the series' legs among templates ("r:<rule>:<kind>").
	legsOf := func(tmpls []string) (rules []*core.Record, kinds []string) {
		for _, t := range tmpls {
			if p := strings.Split(strings.TrimSpace(t), ":"); len(p) == 3 && p[0] == "r" && byID[p[1]] != nil {
				rules, kinds = append(rules, byID[p[1]]), append(kinds, p[2])
			}
		}
		return rules, kinds
	}
	var out []seriesOneOff
	add := func(tmpls []string, d model.Date) {
		if d < from {
			return
		}
		rules, kinds := legsOf(tmpls)
		seen := map[string]bool{}
		for i, r := range rules {
			if !seen[kinds[i]] && d.Weekday() == r.GetInt("weekday") {
				seen[kinds[i]] = true
				out = append(out, seriesOneOff{rule: r, date: d, kind: kinds[i]})
			}
		}
	}
	for _, o := range objs {
		if o.Deleted || !strings.HasPrefix(o.UID, planUIDPrefix) {
			continue
		}
		root, err := contentline.Parse(o.Data)
		if err != nil {
			continue
		}
		master := masterOf(root)
		if master == nil || master.Get(props.PropCarePlan) == nil {
			continue
		}
		tmpls := master.Get(props.PropCarePlan).TextList()
		if _, split := master.Get(props.PropCarePlan).Param(props.ParamSplit); split {
			if ts, _, _, err := recur.DateTime(master.Get("DTSTART"), root, zone); err == nil && len(ts) > 0 {
				add(tmpls, model.DateOf(ts[0].In(zone)))
			}
			continue
		}
		for _, ch := range root.Children {
			rid := ch.Get("RECURRENCE-ID")
			if ch.Name != "VEVENT" || rid == nil {
				continue
			}
			ts, _, _, err := recur.DateTime(rid, root, zone)
			if err != nil || len(ts) == 0 {
				continue
			}
			own := tmpls
			if l := ch.Get(props.PropCarePlan); l != nil {
				own = l.TextList()
			}
			add(own, model.DateOf(ts[0].In(zone)))
		}
		for _, l := range master.All("EXDATE") {
			if _, auto := l.Param(props.ParamAuto); auto {
				continue
			}
			ts, _, _, err := recur.DateTime(l, root, zone)
			if err != nil {
				continue
			}
			for _, t := range ts {
				add(tmpls, model.DateOf(t.In(zone)))
			}
		}
	}
	return out, nil
}
