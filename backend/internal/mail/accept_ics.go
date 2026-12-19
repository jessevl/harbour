// @file accept_ics.go
// @description Acting on an `ics` finding (docs/api/mail.md, "Acting on a finding"): the person picks events of the calendar file the message carried and a calendar (Family by default), and each pick is stored as the file wrote it. The text of the pick is kept as is, with every property it has, its alarms, its overrides and the time zones it names; the only changes are that METHOD (not allowed in a stored object) and any X-HARBOUR-* line a stranger put in the file are left out, and X-HARBOUR-SOURCE names the mail. An event whose UID is already stored is updated, not doubled. The text and the store are calendar's (icsfile.go), which the calendar's own import uses too.
// Used by: accept.go (AcceptFinding's ics case).
package mail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/contentline"
	"harbour/internal/household"
	"harbour/internal/visibility"
)

// maxIcsPicks bounds one accept, like the finding's own cap.
const maxIcsPicks = 300

// acceptIcs stores the picked events of the message's calendar file.
func (s *Service) acceptIcs(ctx context.Context, v visibility.Viewer, p *household.Person, rec *core.Record, in AcceptInput) (findingResult, error) {
	var pl struct {
		Ics *struct {
			Events []struct {
				UID string `json:"uid"`
			} `json:"events"`
		} `json:"ics"`
	}
	_ = json.Unmarshal([]byte(rec.GetString("payload")), &pl)
	if pl.Ics == nil {
		return findingResult{}, conflict("This finding has no calendar file.")
	}
	offered := map[string]bool{}
	for _, e := range pl.Ics.Events {
		offered[e.UID] = true
	}
	var picks []string
	seen := map[string]bool{}
	for _, uid := range in.Picks {
		if !offered[uid] {
			return findingResult{}, fieldErr("picks", "That event is not in this file.")
		}
		if !seen[uid] {
			seen[uid] = true
			picks = append(picks, uid)
		}
	}
	if len(picks) == 0 || len(picks) > maxIcsPicks {
		return findingResult{}, fieldErr("picks", "Pick the events to add.")
	}
	msg, err := s.app.FindRecordById("mail_messages", rec.GetString("message"))
	if err != nil {
		return findingResult{}, conflict("The message of this file is gone.")
	}
	raw, err := s.MessageRaw(ctx, msg)
	if err != nil {
		return findingResult{}, wrapProvider(err)
	}
	part := calendarPart(raw)
	if part == nil {
		return findingResult{}, conflict("The calendar file is not in this message any more.")
	}
	root, err := contentline.Parse(part)
	if err != nil || root.Name != "VCALENDAR" {
		return findingResult{}, conflict("The calendar file cannot be read any more.")
	}
	collection, err := s.writableFamily(ctx, v, in.Calendar)
	if err != nil {
		return findingResult{}, err
	}
	source := strings.Trim(msg.GetString("messageId"), "<>")
	res := findingResult{Kind: "ics", Objects: []resultObject{}}
	for _, uid := range picks {
		text, ok := calendar.IcsObjectText(root, uid, source)
		if !ok {
			s.rollbackIcs(ctx, v, res.Objects)
			return findingResult{}, conflict("An event you picked is not in the file any more.")
		}
		obj, err := s.storeIcsEvent(ctx, v, collection, uid, text)
		if err != nil {
			s.rollbackIcs(ctx, v, res.Objects)
			return findingResult{}, err
		}
		res.Objects = append(res.Objects, obj)
	}
	return res, nil
}

// storeIcsEvent creates the event, or replaces the one stored under its UID (the calendar the person sees it in).
func (s *Service) storeIcsEvent(ctx context.Context, v visibility.Viewer, collection, uid string, text []byte) (resultObject, error) {
	out, err := s.cal.StoreFileEvent(ctx, v, collection, uid, text)
	if errors.Is(err, calstore.ErrPrecondition) {
		return resultObject{}, conflict("An event with this UID is stored where you cannot update it.")
	}
	if err != nil {
		return resultObject{}, calendar.APIError(err)
	}
	return resultObject{Collection: out.Collection, ID: out.ID, ETag: out.ETag, Created: out.Created}, nil
}

// rollbackIcs takes back the events an accept created before it failed; events it updated stay as the file has them.
func (s *Service) rollbackIcs(ctx context.Context, v visibility.Viewer, objs []resultObject) {
	var created []resultObject
	for _, o := range objs {
		if o.Created {
			created = append(created, o)
		}
	}
	if len(created) > 0 {
		if err := s.undoObjects(ctx, v, created); err != nil {
			s.app.Logger().Warn("mail: could not take back a partly added calendar file", "error", fmt.Sprint(err))
		}
	}
}
