// @file boxes.go
// @description Listing threads: a box over every account a person reads (the Inbox, without or only its Updates, or all of it; Sent, Archive, Spam and Trash), or one folder's threads, newest first with a cursor. The Inbox's first page also says what is under Updates (how many, how many unread, the newest three) for its one Updates row. Queries run per account on the (account, lastDate) and (account, chip, lastDate) Inbox indexes or per folder on (folder, date), and are merged, so the cost does not grow with the mailbox.
// Used by: routes_folders.go (the box and folder listings).
package mail

import (
	"fmt"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
	"harbour/internal/mailsrc"
)

// The boxes of the sidebar's "All accounts" that list threads, and the folder role each one combines.
var boxRoles = map[string]string{
	"inbox": mailsrc.RoleInbox, "sent": mailsrc.RoleSent, "archive": mailsrc.RoleArchive, "spam": mailsrc.RoleJunk, "trash": mailsrc.RoleTrash, "snoozed": mailsrc.RoleSnoozed,
}

// listOpts are the query parameters of a thread listing.
type listOpts struct {
	chip, account string
	before        string
	limit         int
	remindedSince string // set for the Inbox: threads marked "No reply yet" since then are listed ahead, not in the pages
	wokeSince     string // set for the Inbox: threads woken since then are listed ahead as "Back from snooze", not in the pages
}

// ThreadList is the answer of the box and folder listings.
type ThreadList struct {
	Box            string       `json:"box,omitempty"`
	Chip           string       `json:"chip,omitempty"`
	Threads        []ThreadView `json:"threads"`
	Next           string       `json:"next"`
	BackFromSnooze []ThreadView `json:"backFromSnooze,omitempty"` // first Inbox page only: threads that woke in the last 24 hours
	NoReply        []ThreadView `json:"noReply,omitempty"`        // first Inbox page only: threads whose reminder found no reply in the last 7 days
	Updates        *UpdatesView `json:"updates,omitempty"`        // first page of chip=inbox only, when anything is under Updates
}

// UpdatesView is what the Inbox's Updates row says: how many threads are under Updates, how many of them are
// unread, and the newest few (who wrote, the subject).
type UpdatesView struct {
	Count   int          `json:"count"`
	Unread  int          `json:"unread"`
	Threads []ThreadView `json:"threads"`
}

// updatesShown is how many of the newest Updates threads the Inbox's Updates row names.
const updatesShown = 3

// shows reports whether a listing under chip o.chip holds a thread whose chip is c.
func (o listOpts) shows(c string) bool {
	switch o.chip {
	case ChipUpdates:
		return c == ChipUpdates
	case ChipInbox:
		return c != ChipUpdates
	}
	return true
}

// inboxQuery builds the SQL of one account's Inbox listing under a chip; the plan test runs it too.
func inboxQuery(o listOpts, p dbx.Params) string {
	var q strings.Builder
	q.WriteString("SELECT t.id, t.lastDate FROM mail_threads t WHERE t.account = {:acc} AND t.inbox = TRUE")
	switch o.chip {
	case ChipUpdates:
		q.WriteString(" AND t.chip = {:chip}")
		p["chip"] = o.chip
	case ChipInbox:
		q.WriteString(" AND COALESCE(t.chip, '') != 'updates'")
	}
	if o.wokeSince != "" {
		q.WriteString(" AND (t.wokeAt = '' OR t.wokeAt < {:since})")
		p["since"] = o.wokeSince
	}
	if o.remindedSince != "" {
		q.WriteString(" AND (t.remindedAt = '' OR t.remindedAt < {:rsince})")
		p["rsince"] = o.remindedSince
	}
	q.WriteString(cursorSQL(o, p))
	q.WriteString(" ORDER BY t.lastDate DESC, t.id DESC LIMIT {:limit}")
	return q.String()
}

// folderQuery lists the threads with a message in a folder.
func folderQuery(o listOpts, p dbx.Params) string {
	return "SELECT t.id, t.lastDate FROM mail_threads t WHERE t.id IN (SELECT m.thread FROM mail_messages m WHERE m.folder = {:folder})" +
		cursorSQL(o, p) + " ORDER BY t.lastDate DESC, t.id DESC LIMIT {:limit}"
}

func cursorSQL(o listOpts, p dbx.Params) string {
	if o.before == "" {
		return ""
	}
	date, id, _ := strings.Cut(o.before, "~")
	date = strings.Replace(date, "T", " ", 1) // cursors travel URL-safe, with a T where the database has a space
	p["bd"], p["bid"] = date, id
	return " AND (t.lastDate < {:bd} OR (t.lastDate = {:bd} AND t.id < {:bid}))"
}

type idDate struct {
	ID       string `db:"id"`
	LastDate string `db:"lastDate"`
	Until    string `db:"until"`
}

func parseOpts(e *core.RequestEvent) (listOpts, error) {
	q := e.Request.URL.Query()
	o := listOpts{chip: q.Get("chip"), account: q.Get("account"), before: q.Get("before"), limit: 50}
	switch o.chip {
	case "":
		o.chip = ChipAll
	case ChipFamily: // an older name for the Inbox
		o.chip = ChipInbox
	case ChipAll, ChipInbox, ChipUpdates:
	default:
		return o, &FieldError{"chip", "Use inbox, updates or all."}
	}
	if l := q.Get("limit"); l != "" {
		if _, err := fmt.Sscanf(l, "%d", &o.limit); err != nil || o.limit < 1 || o.limit > 200 {
			return o, &FieldError{"limit", "A limit is a number from 1 to 200."}
		}
	}
	if o.before != "" && !strings.Contains(o.before, "~") {
		return o, &FieldError{"before", "That cursor is not one Harbour gave."}
	}
	return o, nil
}

// mergeRows sorts rows newest first, drops repeats and cuts them to the limit; it reports whether there are more.
func mergeRows(rows []idDate, limit int) ([]string, bool) {
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].LastDate != rows[j].LastDate {
			return rows[i].LastDate > rows[j].LastDate
		}
		return rows[i].ID > rows[j].ID
	})
	seen := map[string]bool{}
	var ids []string
	more := false
	for _, r := range rows {
		if seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		if len(ids) == limit {
			more = true
			break
		}
		ids = append(ids, r.ID)
	}
	return ids, more
}

// ListBox lists a box over the accounts p reads (or one of them).
func (s *Service) ListBox(p *household.Person, box string, o listOpts) (ThreadList, error) {
	role, ok := boxRoles[box]
	if !ok {
		return ThreadList{}, router.NewNotFoundError("There is no such box.", nil)
	}
	v, err := s.newViewer(p)
	if err != nil {
		return ThreadList{}, err
	}
	var accounts []string
	for id := range v.accsOf {
		if o.account == "" || o.account == id {
			accounts = append(accounts, id)
		}
	}
	if o.account != "" && len(accounts) == 0 {
		return ThreadList{}, notFound()
	}
	sort.Strings(accounts)
	if role == mailsrc.RoleSnoozed {
		return s.listSnoozed(v, accounts, o)
	}
	var rows []idDate
	query := func(sql string, params dbx.Params) error {
		var part []idDate
		if err := s.app.DB().NewQuery(sql).Bind(params).All(&part); err != nil {
			return err
		}
		rows = append(rows, part...)
		return nil
	}
	woke, err := s.backFromSnooze(v, accounts, &o, role == mailsrc.RoleInbox)
	if err != nil {
		return ThreadList{}, err
	}
	noReply, err := s.noReplyThreads(v, accounts, &o, role == mailsrc.RoleInbox)
	if err != nil {
		return ThreadList{}, err
	}
	for _, a := range accounts {
		if role == mailsrc.RoleInbox {
			params := dbx.Params{"acc": a, "limit": o.limit + 1}
			if err := query(inboxQuery(o, params), params); err != nil {
				return ThreadList{}, fmt.Errorf("list the Inbox of %s: %w", a, err)
			}
			continue
		}
		var folders []string
		err := s.app.DB().NewQuery("SELECT id FROM mail_folders WHERE account = {:a} AND role = {:r}").Bind(dbx.Params{"a": a, "r": role}).Column(&folders)
		if err != nil {
			return ThreadList{}, fmt.Errorf("find the %s folders of %s: %w", role, a, err)
		}
		for _, f := range folders {
			params := dbx.Params{"folder": f, "limit": o.limit + 1}
			if err := query(folderQuery(o, params), params); err != nil {
				return ThreadList{}, fmt.Errorf("list folder %s: %w", f, err)
			}
		}
	}
	list, err := s.listFromRows(v, rows, o)
	if err != nil {
		return list, err
	}
	list.BackFromSnooze = woke
	list.NoReply = noReply
	list.Box = box
	if role == mailsrc.RoleInbox {
		list.Chip = o.chip
	}
	if role == mailsrc.RoleInbox && o.chip == ChipInbox && o.before == "" {
		if list.Updates, err = s.updatesOf(v, accounts); err != nil {
			return ThreadList{}, err
		}
	}
	return list, nil
}

// updatesCountSQL counts one account's Inbox threads under Updates and the unread ones among them; the plan test runs it.
const updatesCountSQL = "SELECT COUNT(*) AS count, COALESCE(SUM(t.unread > 0), 0) AS unread FROM mail_threads t WHERE t.account = {:acc} AND t.inbox = TRUE AND t.chip = 'updates'"

// updatesOf says what is under Updates in the Inbox of these accounts, or nil when nothing is.
func (s *Service) updatesOf(v *viewer, accounts []string) (*UpdatesView, error) {
	out := UpdatesView{}
	var rows []idDate
	for _, a := range accounts {
		var n struct {
			Count  int `db:"count"`
			Unread int `db:"unread"`
		}
		err := s.app.DB().NewQuery(updatesCountSQL).Bind(dbx.Params{"acc": a}).One(&n)
		if err != nil {
			return nil, fmt.Errorf("count the Updates of %s: %w", a, err)
		}
		out.Count += n.Count
		out.Unread += n.Unread
		if n.Count == 0 {
			continue
		}
		o := listOpts{chip: ChipUpdates, limit: updatesShown}
		params := dbx.Params{"acc": a, "limit": updatesShown}
		var part []idDate
		if err := s.app.DB().NewQuery(inboxQuery(o, params)).Bind(params).All(&part); err != nil {
			return nil, fmt.Errorf("list the Updates of %s: %w", a, err)
		}
		rows = append(rows, part...)
	}
	if out.Count == 0 {
		return nil, nil
	}
	newest, err := s.listFromRows(v, rows, listOpts{limit: updatesShown})
	if err != nil {
		return nil, err
	}
	out.Threads = newest.Threads
	return &out, nil
}

func (s *Service) listFromRows(v *viewer, rows []idDate, o listOpts) (ThreadList, error) {
	ids, more := mergeRows(rows, o.limit)
	list := ThreadList{Threads: []ThreadView{}}
	last := ""
	for _, id := range ids {
		t, err := s.app.FindRecordById("mail_threads", id)
		if err != nil {
			continue
		}
		tv, err := s.threadView(v, t)
		if err != nil {
			return list, err
		}
		list.Threads = append(list.Threads, tv)
		last = strings.Replace(t.GetDateTime("lastDate").String(), " ", "T", 1)
		last += "~" + id
	}
	if more {
		list.Next = last
	}
	s.addLines(list.Threads)
	return list, nil
}

// ListFolder lists a folder's threads.
func (s *Service) ListFolder(p *household.Person, folderID string, o listOpts) (ThreadList, error) {
	fr, err := s.app.FindRecordById("mail_folders", folderID)
	if err != nil {
		return ThreadList{}, router.NewNotFoundError("That folder does not exist.", nil)
	}
	if _, err := s.loadAccount(p, fr.GetString("account")); err != nil {
		return ThreadList{}, router.NewNotFoundError("That folder does not exist.", nil)
	}
	v, err := s.newViewer(p)
	if err != nil {
		return ThreadList{}, err
	}
	params := dbx.Params{"folder": folderID, "limit": o.limit + 1}
	var rows []idDate
	if err := s.app.DB().NewQuery(folderQuery(o, params)).Bind(params).All(&rows); err != nil {
		return ThreadList{}, fmt.Errorf("list folder %s: %w", folderID, err)
	}
	return s.listFromRows(v, rows, o)
}
