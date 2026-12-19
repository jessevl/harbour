// @file search_filters.go
// @description The filters of mail search: From (an address, or part of an address or name), To (the same, over To and Cc), Has attachment, received after and before a moment, In a folder (a role such as inbox, sent or spam, or a folder's name), Unread and Starred. They narrow every arm of the search; with no words, the filters alone are the search and read the sender index, the attachment index, the folder index or the account's date index instead of the full-text one.
// Used by: search.go, routes_index.go (the search handler reads them from the URL).
package mail

import (
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/mailsrc"
)

// searchFilter is the part of a search that is not words.
type searchFilter struct {
	from    string // lower case; an address (holds "@") matches exactly, anything else is a part of an address or name
	to      string // lower case; a part of an address or name in To or Cc
	has     bool
	after   time.Time
	before  time.Time
	unread  bool
	starred bool
	// in is the folder asked for (a role, or a folder's name), lower case; folders are the ids it names in the
	// accounts searched. A name that names no folder finds nothing.
	in      string
	folders []string
}

func filterOf(q mailsrc.Query, in string) searchFilter {
	return searchFilter{from: q.From, to: strings.ToLower(strings.TrimSpace(q.To)), has: q.HasAttachment, after: q.After, before: q.Before,
		unread: q.Unread, starred: q.Flagged, in: strings.ToLower(strings.TrimSpace(in))}
}

func (f searchFilter) none() bool {
	return f.from == "" && f.to == "" && !f.has && f.after.IsZero() && f.before.IsZero() && !f.unread && !f.starred && f.in == ""
}

// clause is the SQL (starting with " AND ") that limits a query over mail_messages (alias m) to the filter.
func (f searchFilter) clause(p dbx.Params) string {
	var sb strings.Builder
	if f.from != "" {
		p["from"] = f.from
		if strings.Contains(f.from, "@") {
			sb.WriteString(" AND m.fromAddr = {:from}")
		} else {
			sb.WriteString(" AND (instr(m.fromAddr, {:from}) > 0 OR instr(lower(m.fromName), {:from}) > 0)")
		}
	}
	if f.to != "" {
		// To and Cc are JSON lists of names and addresses; a part of either is found in the text.
		p["to"] = f.to
		sb.WriteString(" AND (instr(lower(m.`to`), {:to}) > 0 OR instr(lower(m.cc), {:to}) > 0)")
	}
	if f.has {
		sb.WriteString(" AND m.hasAttachments = TRUE")
	}
	if !f.after.IsZero() {
		p["after"] = ledgerTime(f.after)
		sb.WriteString(" AND m.date >= {:after}")
	}
	if !f.before.IsZero() {
		p["before"] = ledgerTime(f.before)
		sb.WriteString(" AND m.date < {:before}")
	}
	if f.unread {
		sb.WriteString(" AND m.seen = FALSE")
	}
	if f.starred {
		sb.WriteString(" AND m.flagged = TRUE")
	}
	if f.in != "" {
		var in []string
		for i, id := range f.folders {
			k := fmt.Sprintf("fld%d", i)
			in = append(in, "{:"+k+"}")
			p[k] = id
		}
		if len(in) == 0 {
			sb.WriteString(" AND 1 = 0")
		} else {
			sb.WriteString(" AND m.folder IN (" + strings.Join(in, ",") + ")")
		}
	}
	return sb.String()
}

// inRoles are the words `in:` takes for a folder's role; any other word is a folder's name.
var inRoles = map[string]string{
	"inbox": mailsrc.RoleInbox, "sent": mailsrc.RoleSent, "archive": mailsrc.RoleArchive, "drafts": mailsrc.RoleDrafts,
	"spam": mailsrc.RoleJunk, "junk": mailsrc.RoleJunk, "trash": mailsrc.RoleTrash, "snoozed": mailsrc.RoleSnoozed,
}

// resolveIn fills the filter's folders: those of the accounts with the role `in` names, else with that name or path
// (case ignored).
func (s *Service) resolveIn(f *searchFilter, accounts []string) error {
	if f.in == "" || len(accounts) == 0 {
		return nil
	}
	p := dbx.Params{"in": f.in, "role": inRoles[f.in]}
	cond := "(lower(name) = {:in} OR lower(path) = {:in})"
	if inRoles[f.in] != "" {
		cond = "role = {:role}"
	}
	q := "SELECT id FROM mail_folders m WHERE " + cond + " AND " + accessClause(accounts, p)
	if err := s.app.DB().NewQuery(q).Bind(p).Column(&f.folders); err != nil {
		return fmt.Errorf("find the folder %q: %w", f.in, err)
	}
	return nil
}

// foldersOfAccount are the filter's folders that belong to one account.
func (s *Service) foldersOfAccount(f searchFilter, account string) []string {
	var out []string
	for _, id := range f.folders {
		if fr, err := s.app.FindRecordById("mail_folders", id); err == nil && fr.GetString("account") == account {
			out = append(out, id)
		}
	}
	return out
}

// filterHitsSQL is the filter-only query (one arm of it), exposed for the plan test.
const filterHitsSQL = `SELECT m.id FROM mail_messages m WHERE %s ORDER BY m.date DESC LIMIT {:limit}`

// filterOnlyIDs finds messages by the filters alone: one query over the person's accounts (the sender index, the
// attachment index, the folder index or the account's date index).
func (s *Service) filterOnlyIDs(accounts []string, f searchFilter, limit int) ([]string, error) {
	if len(accounts) == 0 {
		return nil, nil
	}
	p := dbx.Params{"limit": limit}
	var ids []string
	if err := s.app.DB().NewQuery(fmt.Sprintf(filterHitsSQL, accessClause(accounts, p)+f.clause(p))).Bind(p).Column(&ids); err != nil {
		return nil, fmt.Errorf("search by filter: %w", err)
	}
	return ids, nil
}
