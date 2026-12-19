// @file importfile.go
// @description Import a calendar file (docs/api/calendars.md, "Importing a calendar file"): the person uploads an `.ics` (a calendar downloaded from Google, a club's season), sees its events, ticks the ones to add and picks the calendar; each pick is stored as the file wrote it, an event already stored under its UID is updated, and Undo takes back the events the import made. It is the mail's calendar-file finding without the mail: the same reader (extract.ReadCalendarFile) and the same store (icsfile.go).
// Used by: routes.go.
package calendar

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/contentline"
	"harbour/internal/extract"
	"harbour/internal/household"
	"harbour/internal/visibility"
)

// MaxImportBytes is the largest calendar file taken (413 beyond).
const MaxImportBytes = 10 << 20

// MaxImportEvents bounds a list of the preview and one import, as the mail's finding does.
const MaxImportEvents = 300

// fileTime is an event time of the preview, as in the event model: a date, or a wall-clock time with the zone it is
// shown in.
type fileTime struct {
	Date     string `json:"date,omitempty"`
	DateTime string `json:"dateTime,omitempty"`
	TZID     string `json:"tzid,omitempty"`
}

// FileEventJSON is one event of a file in the preview. Known: an event with this UID is already in a calendar the
// person may change, which adding updates.
type FileEventJSON struct {
	UID      string    `json:"uid"`
	Summary  string    `json:"summary"`
	Start    fileTime  `json:"start"`
	End      *fileTime `json:"end"`
	AllDay   bool      `json:"allDay"`
	Location string    `json:"location"`
	RRule    *string   `json:"rrule"`
	Known    bool      `json:"known"`
}

// FilePreview is the answer of the preview: the events not yet over by start, and the past ones (the most recent
// MaxImportEvents), with how many of each were left out.
type FilePreview struct {
	Name        string          `json:"name"`
	Events      []FileEventJSON `json:"events"`
	Past        []FileEventJSON `json:"past"`
	LeftOut     int             `json:"leftOut"`
	PastLeftOut int             `json:"pastLeftOut"`
}

// answerMethods are the iTIP methods of a file that answers or asks about an invitation: it has no events to add.
var answerMethods = map[string]bool{"REPLY": true, "CANCEL": true, "COUNTER": true, "DECLINECOUNTER": true, "REFRESH": true}

// readCalendarUpload reads the multipart `file` and parses it as a calendar.
func readCalendarUpload(e *core.RequestEvent) ([]byte, *contentline.Component, error) {
	tooBig := &reqError{Status: http.StatusRequestEntityTooLarge, Message: "The file is over 10 MiB."}
	e.Request.Body = http.MaxBytesReader(e.Response, e.Request.Body, MaxImportBytes+(1<<20))
	if err := e.Request.ParseMultipartForm(8 << 20); err != nil {
		var mb *http.MaxBytesError
		if errors.As(err, &mb) {
			return nil, nil, tooBig
		}
		return nil, nil, badFields("Send the file as multipart form data.", map[string]string{"file": "multipart form data with a file"})
	}
	file, _, err := e.Request.FormFile("file")
	if err != nil {
		return nil, nil, badFields("Choose a calendar file.", map[string]string{"file": "required"})
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, MaxImportBytes+1))
	if err != nil {
		return nil, nil, err
	}
	if len(data) > MaxImportBytes {
		return nil, nil, tooBig
	}
	// A file that is no calendar, or one that only answers an invitation, is refused with words for the person (422).
	root, err := contentline.Parse(data)
	if err != nil || root.Name != "VCALENDAR" {
		return nil, nil, &reqError{Status: http.StatusUnprocessableEntity, Message: "This is not a calendar file. Choose an .ics file."}
	}
	if answerMethods[extract.FileMethod(string(data))] {
		return nil, nil, &reqError{Status: http.StatusUnprocessableEntity, Message: "This file answers an invitation; it has no events to add."}
	}
	return data, root, nil
}

// previewImport answers POST /api/calendar/import/preview.
func (s *Service) previewImport(e *core.RequestEvent, v visibility.Viewer) error {
	data, _, err := readCalendarUpload(e)
	if err != nil {
		return err
	}
	f, err := s.facts()
	if err != nil {
		return err
	}
	name, all := extract.ReadCalendarFile(string(data), f.TZ)
	now := Now().In(f.TZ)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	var coming, past []extract.IcsEvent
	for _, ev := range all {
		if extract.PastEvent(ev, today) {
			past = append(past, ev)
		} else {
			coming = append(coming, ev)
		}
	}
	sort.SliceStable(coming, func(i, j int) bool { return coming[i].Start < coming[j].Start })
	sort.SliceStable(past, func(i, j int) bool { return past[i].Start > past[j].Start }) // the most recent first, for the cut
	out := FilePreview{Name: name, Events: []FileEventJSON{}, Past: []FileEventJSON{}}
	if len(coming) > MaxImportEvents {
		out.LeftOut, coming = len(coming)-MaxImportEvents, coming[:MaxImportEvents]
	}
	if len(past) > MaxImportEvents {
		out.PastLeftOut, past = len(past)-MaxImportEvents, past[:MaxImportEvents]
	}
	sort.SliceStable(past, func(i, j int) bool { return past[i].Start < past[j].Start })
	uids := make([]string, 0, len(coming)+len(past))
	for _, ev := range append(append([]extract.IcsEvent{}, coming...), past...) {
		uids = append(uids, ev.UID)
	}
	stored := s.storedByUID(e.Request.Context(), v, uids)
	shape := func(ev extract.IcsEvent) FileEventJSON {
		j := FileEventJSON{UID: ev.UID, Summary: ev.Title, Start: fileTimeOf(ev.Start, ev.AllDay, f.TZ), AllDay: ev.AllDay, RRule: ev.RRule, Known: stored[ev.UID] != ""}
		if ev.End != nil {
			end := fileTimeOf(*ev.End, ev.AllDay, f.TZ)
			j.End = &end
		}
		if ev.Location != nil {
			j.Location = *ev.Location
		}
		return j
	}
	for _, ev := range coming {
		out.Events = append(out.Events, shape(ev))
	}
	for _, ev := range past {
		out.Past = append(out.Past, shape(ev))
	}
	return e.JSON(http.StatusOK, out)
}

func fileTimeOf(v string, allDay bool, tz *time.Location) fileTime {
	if allDay || len(v) == 10 {
		return fileTime{Date: v}
	}
	return fileTime{DateTime: v, TZID: tz.String()}
}

// ImportResult is the answer of an import: the events stored, in the order picked.
type ImportResult struct {
	Objects []FileObject `json:"objects"`
	Added   int          `json:"added"`
	Updated int          `json:"updated"`
}

// importFile answers POST /api/calendar/import: multipart `file`, `calendar` and `picks` (a JSON list of UIDs).
func (s *Service) importFile(e *core.RequestEvent, v visibility.Viewer) error {
	data, root, err := readCalendarUpload(e)
	if err != nil {
		return err
	}
	ctx := e.Request.Context()
	cv, err := s.writableCollection(ctx, v, e.Request.FormValue("calendar"))
	if err != nil {
		return err
	}
	if !importable(&cv.C, v) {
		return forbidden("Import into your own calendar, or as an adult into the Family calendar.")
	}
	var picks []string
	if err := json.Unmarshal([]byte(e.Request.FormValue("picks")), &picks); err != nil {
		return badFields("Pick the events to add.", map[string]string{"picks": "a JSON list of UIDs"})
	}
	f, err := s.facts()
	if err != nil {
		return err
	}
	_, all := extract.ReadCalendarFile(string(data), f.TZ)
	offered := map[string]bool{}
	for _, ev := range all {
		offered[ev.UID] = true
	}
	var uids []string
	seen := map[string]bool{}
	for _, uid := range picks {
		if !offered[uid] {
			return badFields("That event is not in this file.", map[string]string{"picks": "That event is not in this file."})
		}
		if !seen[uid] {
			seen[uid] = true
			uids = append(uids, uid)
		}
	}
	if len(uids) == 0 || len(uids) > MaxImportEvents {
		return badFields("Pick between 1 and 300 events to add.", map[string]string{"picks": "Pick between 1 and 300 events to add."})
	}
	res := ImportResult{Objects: []FileObject{}}
	for _, uid := range uids {
		text, ok := IcsObjectText(root, uid, "")
		if !ok {
			continue // offered means the file has it; kept for safety
		}
		obj, err := s.StoreFileEvent(ctx, v, cv.C.ID, uid, text)
		if err != nil {
			s.takeBack(e, v, res.Objects)
			if errors.Is(err, calstore.ErrPrecondition) {
				return &reqError{Status: http.StatusConflict, Message: "An event of the file is stored where you cannot update it; nothing was added."}
			}
			return err
		}
		res.Objects = append(res.Objects, obj)
		if obj.Created {
			res.Added++
		} else {
			res.Updated++
		}
	}
	return e.JSON(http.StatusOK, res)
}

// importable says whether a file may be imported into the calendar: the person's own, or for an adult the family
// space's. Feeds, connected and computed calendars are not.
func importable(c *calstore.Collection, v visibility.Viewer) bool {
	if c.Source != "local" || c.Computed != "" {
		return false
	}
	return c.Owner == v.User || (c.Owner == "" && v.Role == household.RoleAdult)
}

// takeBack deletes the events an import made before it failed; events it updated stay as the file has them.
func (s *Service) takeBack(e *core.RequestEvent, v visibility.Viewer, objs []FileObject) {
	for i := len(objs) - 1; i >= 0; i-- {
		if objs[i].Created {
			if err := s.Delete(e.Request.Context(), v, objs[i].ID, "series", "", ""); err != nil {
				s.app.Logger().Warn("calendar: could not take back a partly imported file", "object", objs[i].ID, "error", err.Error())
			}
		}
	}
}

// undoImport answers POST /api/calendar/import/undo `{"objects": [{"id", "etag"}]}`: the events an import made are
// deleted, but only when none of them changed since (each still has the ETag the import answered); else 409 and
// nothing is deleted.
func (s *Service) undoImport(e *core.RequestEvent, v visibility.Viewer) error {
	var in struct {
		Objects []struct {
			ID   string `json:"id"`
			ETag string `json:"etag"`
		} `json:"objects"`
	}
	if err := bind(e, &in); err != nil {
		return err
	}
	if len(in.Objects) == 0 || len(in.Objects) > MaxImportEvents {
		return badFields("Name the events to take back.", map[string]string{"objects": "1 to 300 events"})
	}
	ctx := e.Request.Context()
	for _, o := range in.Objects {
		cur, err := s.Object(ctx, v, o.ID)
		if err != nil || cur.ETag != o.ETag || cur.ReadOnly {
			return &reqError{Status: http.StatusConflict, Message: "An event was changed or removed since, so nothing was taken back."}
		}
	}
	for _, o := range in.Objects {
		if err := s.Delete(ctx, v, o.ID, "series", "", o.ETag); err != nil {
			return err
		}
	}
	return e.NoContent(http.StatusNoContent)
}
