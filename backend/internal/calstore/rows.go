// @file rows.go
// @description Row types and column lists of dav_collections and dav_objects, and the conversions to and from Collection, Object and Index.
// Used by: collections.go, objects.go, put.go.
package calstore

import (
	"encoding/json"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
)

// timeLayout is how PocketBase stores dates.
const timeLayout = "2006-01-02 15:04:05.000Z"

func fmtTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(timeLayout)
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(timeLayout, s)
	if err != nil {
		if t, err = time.Parse(time.RFC3339Nano, strings.Replace(s, " ", "T", 1)); err != nil {
			return time.Time{}
		}
	}
	return t.UTC()
}

const collectionCols = "id, owner, kind, component, slug, name, hue, description, source, computed, connector, remote, alarmTimed, alarmDay, work, leaveOut, `order`, modseq, purgedModseq, ruleEpoch"

type collectionRow struct {
	ID           string `db:"id"`
	Owner        string `db:"owner"`
	Kind         string `db:"kind"`
	Component    string `db:"component"`
	Slug         string `db:"slug"`
	Name         string `db:"name"`
	Hue          string `db:"hue"`
	Description  string `db:"description"`
	Source       string `db:"source"`
	Computed     string `db:"computed"`
	Connector    string `db:"connector"`
	Remote       string `db:"remote"`
	AlarmTimed   string `db:"alarmTimed"`
	AlarmDay     string `db:"alarmDay"`
	Work         bool   `db:"work"`
	LeaveOut     bool   `db:"leaveOut"`
	Order        int    `db:"order"`
	Modseq       int64  `db:"modseq"`
	PurgedModseq int64  `db:"purgedModseq"`
	RuleEpoch    int64  `db:"ruleEpoch"`
}

func (r collectionRow) collection() Collection {
	return Collection{
		ID: r.ID, Owner: r.Owner, Kind: r.Kind, Component: r.Component, Slug: r.Slug, Name: r.Name, Hue: r.Hue,
		Description: r.Description, Source: r.Source, Computed: r.Computed, Connector: r.Connector, Remote: r.Remote, AlarmTimed: r.AlarmTimed, AlarmDay: r.AlarmDay, Work: r.Work, LeaveOut: r.LeaveOut, Order: r.Order,
		Modseq: r.Modseq, PurgedModseq: r.PurgedModseq, RuleEpoch: r.RuleEpoch,
	}
}

// objectCols lists the columns of dav_objects as objectRow reads them; prefix is a table alias such as "o.".
func objectCols(prefix string, withData bool) string {
	cols := []string{
		"id", "collection", "href", "uid", "component", "etag", "modseq", "deletedAt", "updated", "folder", "dtstart", "dtend", "rangeStart", "rangeEnd",
		"allDay", "recurs", "tzid", "summary", "location", "notes", "place", "transp", "status", "class", "sourceMessage",
		"fn", "sortName", "kind", "bday", "bdayMD", "userRef", "version",
	}
	var b strings.Builder
	for i, c := range cols {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(prefix + c)
	}
	if withData {
		b.WriteString(", " + prefix + "data")
	} else {
		b.WriteString(", '' AS data")
	}
	b.WriteString(", COALESCE(" + prefix + "forPeople, '[]') AS forPeople, COALESCE(" + prefix + "members, '[]') AS members")
	return b.String()
}

type objectRow struct {
	ID            string `db:"id"`
	Collection    string `db:"collection"`
	Href          string `db:"href"`
	UID           string `db:"uid"`
	Component     string `db:"component"`
	ETag          string `db:"etag"`
	Modseq        int64  `db:"modseq"`
	DeletedAt     string `db:"deletedAt"`
	Updated       string `db:"updated"`
	Folder        string `db:"folder"`
	DTStart       string `db:"dtstart"`
	DTEnd         string `db:"dtend"`
	RangeStart    string `db:"rangeStart"`
	RangeEnd      string `db:"rangeEnd"`
	AllDay        bool   `db:"allDay"`
	Recurs        bool   `db:"recurs"`
	TZID          string `db:"tzid"`
	Summary       string `db:"summary"`
	Location      string `db:"location"`
	Notes         string `db:"notes"`
	Place         string `db:"place"`
	Transp        string `db:"transp"`
	Status        string `db:"status"`
	Class         string `db:"class"`
	SourceMessage string `db:"sourceMessage"`
	FN            string `db:"fn"`
	SortName      string `db:"sortName"`
	Kind          string `db:"kind"`
	BDay          string `db:"bday"`
	BDayMD        string `db:"bdayMD"`
	UserRef       string `db:"userRef"`
	Version       string `db:"version"`
	Data          string `db:"data"`
	ForPeople     string `db:"forPeople"`
	Members       string `db:"members"`
}

func (r objectRow) object() Object {
	o := Object{
		ID: r.ID, Collection: r.Collection, Href: r.Href, UID: r.UID, Component: r.Component, ETag: r.ETag, Folder: r.Folder,
		Data: []byte(r.Data), Modseq: r.Modseq, Deleted: r.DeletedAt != "", Updated: parseTime(r.Updated),
	}
	ix := Index{
		DTStart: parseTime(r.DTStart), DTEnd: parseTime(r.DTEnd), RangeStart: parseTime(r.RangeStart), RangeEnd: parseTime(r.RangeEnd),
		AllDay: r.AllDay, Recurs: r.Recurs, TZID: r.TZID, Summary: r.Summary, Location: r.Location, Notes: r.Notes,
		Place: r.Place, Transp: r.Transp, Status: r.Status, Class: r.Class, SourceMessage: r.SourceMessage,
		FN: r.FN, SortName: r.SortName, Kind: r.Kind, BDay: r.BDay, BDayMD: r.BDayMD, UserRef: r.UserRef, Version: r.Version,
	}
	_ = json.Unmarshal([]byte(r.ForPeople), &ix.For)
	_ = json.Unmarshal([]byte(r.Members), &ix.Members)
	o.Index = ix
	return o
}

// indexParams are the bound values of the index columns for an INSERT or UPDATE.
func indexParams(ix Index) dbx.Params {
	forJSON, _ := json.Marshal(nonNil(ix.For))
	memJSON, _ := json.Marshal(nonNil(ix.Members))
	return dbx.Params{
		"dtstart": fmtTime(ix.DTStart), "dtend": fmtTime(ix.DTEnd), "rangeStart": fmtTime(ix.RangeStart), "rangeEnd": fmtTime(ix.RangeEnd),
		"allDay": ix.AllDay, "recurs": ix.Recurs, "tzid": ix.TZID, "summary": ix.Summary,
		"location": ix.Location, "notes": ix.Notes, "place": ix.Place, "transp": ix.Transp, "status": ix.Status, "class": ix.Class, "sourceMessage": ix.SourceMessage,
		"forPeople": string(forJSON), "fn": ix.FN, "sortName": ix.SortName, "kind": ix.Kind, "bday": ix.BDay, "bdayMD": ix.BDayMD,
		"userRef": ix.UserRef, "version": ix.Version, "members": string(memJSON),
	}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// indexColNames are the index columns of dav_objects; indexSet, indexInsertCols and indexInsertVals are the SQL built from them.
var indexColNames = []string{
	"dtstart", "dtend", "rangeStart", "rangeEnd", "allDay", "recurs", "tzid", "summary", "location", "notes", "place",
	"transp", "status", "class", "sourceMessage", "forPeople", "fn", "sortName", "kind", "bday", "bdayMD", "userRef", "version", "members",
}

var indexSet, indexInsertCols, indexInsertVals = func() (set, cols, vals string) {
	var s, v []string
	for _, c := range indexColNames {
		s = append(s, c+" = {:"+c+"}")
		v = append(v, "{:"+c+"}")
	}
	return strings.Join(s, ", "), strings.Join(indexColNames, ", "), strings.Join(v, ", ")
}()
