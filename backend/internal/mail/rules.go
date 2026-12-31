// @file rules.go
// @description Rules: the rules that apply to an account, in order, with the built-in "Automated and bulk mail → Updates" made when missing (a stored built-in "Family senders" rule that only keeps mail in the Inbox is neither listed nor run); the rules overview (a person's list and the Home mailbox's), making, changing, ordering and deleting a rule; and the `mail-rule-apply` job that applies a rule's move (a folder, or Spam or Trash: `action.to`, the folder of that role in each account) to the last 30 days.
// Used by: refresh.go (the chip of every thread), worker.go (folder moves of new mail), routes_rules.go, thread_actions.go ("Always for this sender"), block.go (Block sender).
//
// A rule belongs to a person and covers their own accounts; a rule on the Home mailbox (owner empty, account set) is
// shared by the adults. Each list has its own order. A change to a rule sorts the Inbox again (rechip.go).
package mail

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
	"harbour/internal/jobs"
	"harbour/internal/mailsrc"
)

const ruleApplyJob = "mail-rule-apply"

// ruleWindow is how far back "apply" reaches.
const ruleWindow = 30 * 24 * time.Hour

// builtinRules are the rules every person and every Home mailbox has, in the order they come first in.
var builtinRules = []struct {
	key, name string
	match     RuleMatch
	chip      string
}{
	{BuiltinUpdates, "Automated and bulk mail", RuleMatch{Automated: true}, ChipUpdates},
}

// retired reports the built-in Family rule while it only keeps mail in the Inbox: with one Inbox it changes
// nothing anyone sees, so it is neither listed nor run. One a person gave a folder, Spam, Trash or Updates stays.
func retired(r Rule) bool {
	return r.Builtin == BuiltinFamily && !r.Action.moves() && r.Action.Chip != ChipUpdates
}

func ruleFromRecord(r *core.Record) Rule {
	rule := Rule{ID: r.Id, Owner: r.GetString("owner"), Account: r.GetString("account"), Builtin: r.GetString("builtin"), Order: r.GetInt("order"), Enabled: r.GetBool("enabled")}
	_ = r.UnmarshalJSONField("match", &rule.Match)
	_ = r.UnmarshalJSONField("action", &rule.Action)
	return rule
}

// ensureBuiltins makes the built-in rules of a list (a person's: owner set and account empty; a Home mailbox's: owner
// empty and account set) that it lacks, first in the list.
func ensureBuiltins(app core.App, owner, account string) error {
	var have []string
	err := app.DB().NewQuery("SELECT builtin FROM mail_rules WHERE owner = {:o} AND account = {:a} AND builtin != ''").
		Bind(dbx.Params{"o": owner, "a": account}).Column(&have)
	if err != nil {
		return fmt.Errorf("list built-in rules: %w", err)
	}
	missing := false
	for _, b := range builtinRules {
		missing = missing || !slices.Contains(have, b.key)
	}
	if !missing {
		return nil
	}
	col, err := app.FindCollectionByNameOrId("mail_rules")
	if err != nil {
		return fmt.Errorf("find mail_rules: %w", err)
	}
	first := firstOrder(app, owner, account)
	for i, b := range builtinRules {
		if slices.Contains(have, b.key) {
			continue
		}
		r := core.NewRecord(col)
		r.Set("owner", owner)
		r.Set("account", account)
		r.Set("builtin", b.key)
		r.Set("name", b.name)
		r.Set("order", first-len(builtinRules)+i)
		r.Set("match", b.match)
		r.Set("action", RuleAction{Chip: b.chip})
		r.Set("enabled", true)
		if err := app.Save(r); err != nil && !strings.Contains(err.Error(), "UNIQUE") {
			return fmt.Errorf("make built-in rule %s: %w", b.key, err)
		}
	}
	return nil
}

// firstOrder is the lowest order of a list, or 1 when it is empty.
func firstOrder(app core.App, owner, account string) int {
	q := "SELECT COALESCE(MIN(`order`), 1) FROM mail_rules WHERE owner = {:o}"
	if owner == "" {
		q += " AND account = {:a}"
	}
	n := 1
	_ = app.DB().NewQuery(q).Bind(dbx.Params{"o": owner, "a": account}).Row(&n)
	return n
}

// rulesFor returns the enabled rules that apply to an account, in order: for a personal account its owner's rules
// (for all their accounts or this one), for the Home mailbox the Home mailbox's. The built-in ones are made first
// when they are missing.
func (s *Service) rulesFor(app core.App, account *core.Record) ([]Rule, error) {
	owner, scope := account.GetString("owner"), ""
	filter := "enabled = TRUE && owner = {:o} && owner != '' && (account = '' || account = {:a})"
	if isHome(account) {
		scope, filter = account.Id, "enabled = TRUE && owner = '' && account = {:a}"
	}
	if err := ensureBuiltins(app, owner, scope); err != nil {
		return nil, err
	}
	recs, err := app.FindRecordsByFilter("mail_rules", filter, "order,created", 0, 0, dbx.Params{"o": owner, "a": account.Id})
	if err != nil {
		return nil, fmt.Errorf("list rules of account %s: %w", account.Id, err)
	}
	out := make([]Rule, 0, len(recs))
	for _, r := range recs {
		if rule := ruleFromRecord(r); !retired(rule) {
			out = append(out, rule)
		}
	}
	return out, nil
}

// ruleView is a rule as the API shows it.
type ruleView struct {
	ID      string     `json:"id"`
	Owner   string     `json:"owner"`
	Account string     `json:"account"`
	Order   int        `json:"order"`
	Name    string     `json:"name"`
	Builtin string     `json:"builtin"`
	Match   RuleMatch  `json:"match"`
	Action  RuleAction `json:"action"`
	Enabled bool       `json:"enabled"`
}

func viewRule(r *core.Record) ruleView {
	rule := ruleFromRecord(r)
	if rule.Match.From == nil {
		rule.Match.From = []string{}
	}
	rule.Action.Chip = chipOut(rule.Action.Chip)
	return ruleView{ID: r.Id, Owner: rule.Owner, Account: rule.Account, Order: rule.Order, Name: r.GetString("name"), Builtin: rule.Builtin,
		Match: rule.Match, Action: rule.Action, Enabled: rule.Enabled}
}

// ruleInput is the body of POST and PATCH /api/mail/rules.
type ruleInput struct {
	Account *string     `json:"account"`
	Order   *int        `json:"order"`
	Name    *string     `json:"name"`
	Match   *RuleMatch  `json:"match"`
	Action  *RuleAction `json:"action"`
	Enabled *bool       `json:"enabled"`
}

func badField(field, msg string) error { return &FieldError{field, msg} }

// canUseRule reports whether p may read and change the rule: their own, or one on an account they may use.
func (s *Service) canUseRule(p *household.Person, r *core.Record) bool {
	if p.Role != household.RoleAdult {
		return false
	}
	if owner := r.GetString("owner"); owner != "" {
		return owner == p.ID
	}
	acc, err := s.app.FindRecordById("mail_accounts", r.GetString("account"))
	return err == nil && canUse(p, acc)
}

// homeAccounts are the Home mailboxes p may use.
func (s *Service) homeAccounts(p *household.Person) ([]*core.Record, error) {
	accs, err := s.accountsOf(p)
	if err != nil {
		return nil, err
	}
	var out []*core.Record
	for _, a := range accs {
		if isHome(a) {
			out = append(out, a)
		}
	}
	return out, nil
}

// ListRules returns the caller's rules, then each Home mailbox's, each by order, the built-in ones included (not a
// retired one).
func (s *Service) ListRules(p *household.Person) ([]ruleView, error) {
	if p.Role != household.RoleAdult {
		return []ruleView{}, nil
	}
	if err := ensureBuiltins(s.app, p.ID, ""); err != nil {
		return nil, err
	}
	recs, err := s.app.FindRecordsByFilter("mail_rules", "owner = {:o}", "order,created", 0, 0, dbx.Params{"o": p.ID})
	if err != nil {
		return nil, fmt.Errorf("list rules: %w", err)
	}
	homes, err := s.homeAccounts(p)
	if err != nil {
		return nil, err
	}
	for _, h := range homes {
		if err := ensureBuiltins(s.app, "", h.Id); err != nil {
			return nil, err
		}
		more, err := s.app.FindRecordsByFilter("mail_rules", "owner = '' && account = {:a}", "order,created", 0, 0, dbx.Params{"a": h.Id})
		if err != nil {
			return nil, fmt.Errorf("list rules of the Home mailbox: %w", err)
		}
		recs = append(recs, more...)
	}
	out := make([]ruleView, 0, len(recs))
	for _, r := range recs {
		if !retired(ruleFromRecord(r)) {
			out = append(out, viewRule(r))
		}
	}
	return out, nil
}

func (s *Service) validateRule(p *household.Person, in *ruleInput, rec *core.Record) (account *core.Record, err error) {
	if rec == nil && (in.Match == nil || in.Action == nil) {
		return nil, badField("match", "A rule needs something to match and something to do.")
	}
	if rec != nil && rec.GetString("builtin") != "" {
		if in.Match != nil {
			return nil, badField("match", "What a built-in rule matches stays; change what it does, or turn it off.")
		}
		if in.Account != nil && *in.Account != rec.GetString("account") {
			return nil, badField("account", "A built-in rule stays with its mailbox.")
		}
	}
	if in.Match != nil {
		m := in.Match
		if m.empty() {
			return nil, badField("match", "Match on a sender, a list or a subject.")
		}
		if len(m.From) > 50 {
			return nil, badField("match.from", "At most 50 senders.")
		}
	}
	if in.Action != nil {
		a := in.Action
		if a.Chip != "" {
			chip, ok := chipInput(a.Chip)
			if !ok {
				return nil, badField("action.chip", "Use inbox or updates.")
			}
			a.Chip = chip
		}
		if a.To != "" && ruleMoveRoles[a.To] == "" {
			return nil, badField("action.to", "Use spam or trash.")
		}
		if a.To != "" && a.Folder != "" {
			return nil, badField("action.to", "Choose a folder, or Spam or Trash, not both.")
		}
		if a.Chip == "" && !a.moves() {
			return nil, badField("action", "Choose the Inbox, Updates, a folder, Spam or Trash.")
		}
	}
	if in.Name != nil && len([]rune(*in.Name)) > 100 {
		return nil, badField("name", "A name can have up to 100 letters.")
	}
	if in.Account != nil && *in.Account != "" {
		return s.loadAccount(p, *in.Account)
	}
	return nil, nil
}

// SaveRule creates (id empty) or updates a rule. A new rule without an order goes first in its list.
func (s *Service) SaveRule(ctx context.Context, p *household.Person, id string, in ruleInput) (ruleView, error) {
	var rec *core.Record
	if id != "" {
		var err error
		if rec, err = s.app.FindRecordById("mail_rules", id); err != nil || !s.canUseRule(p, rec) {
			return ruleView{}, router.NewNotFoundError("That rule does not exist.", nil)
		}
	}
	account, err := s.validateRule(p, &in, rec)
	if err != nil {
		return ruleView{}, err
	}
	if rec == nil {
		col, err := s.app.FindCollectionByNameOrId("mail_rules")
		if err != nil {
			return ruleView{}, fmt.Errorf("find mail_rules: %w", err)
		}
		rec = core.NewRecord(col)
		rec.Set("owner", p.ID)
		rec.Set("enabled", true)
		if account != nil && isHome(account) {
			rec.Set("owner", "") // the Home mailbox's rules are shared by the adults
		}
		if in.Order == nil {
			owner, scope := rec.GetString("owner"), ""
			if owner == "" {
				scope = account.Id
			}
			// The built-in rules exist before a new rule is put above them.
			if err := ensureBuiltins(s.app, owner, scope); err != nil {
				return ruleView{}, err
			}
			rec.Set("order", firstOrder(s.app, owner, scope)-1)
		}
	}
	if in.Account != nil {
		rec.Set("account", *in.Account)
	}
	if in.Order != nil {
		rec.Set("order", *in.Order)
	}
	if in.Name != nil {
		rec.Set("name", *in.Name)
	}
	if in.Match != nil {
		rec.Set("match", in.Match)
	}
	if in.Action != nil {
		rec.Set("action", in.Action)
	}
	if in.Enabled != nil {
		rec.Set("enabled", *in.Enabled)
	}
	if err := s.app.Save(rec); err != nil {
		return ruleView{}, fmt.Errorf("save rule: %w", err)
	}
	s.rechipFor(ctx, rec.GetString("owner"), rec.GetString("account"))
	return viewRule(rec), nil
}

// DeleteRule removes a rule. A built-in rule is turned off instead.
func (s *Service) DeleteRule(ctx context.Context, p *household.Person, id string) error {
	rec, err := s.app.FindRecordById("mail_rules", id)
	if err != nil || !s.canUseRule(p, rec) {
		return router.NewNotFoundError("That rule does not exist.", nil)
	}
	if rec.GetString("builtin") != "" {
		return badField("builtin", "A built-in rule cannot be deleted; turn it off instead.")
	}
	if err := s.app.Delete(rec); err != nil {
		return fmt.Errorf("delete rule %s: %w", id, err)
	}
	s.rechipFor(ctx, rec.GetString("owner"), rec.GetString("account"))
	return nil
}

// OrderRules puts the rules of one list in the given order; the list's other rules follow in their own order.
func (s *Service) OrderRules(ctx context.Context, p *household.Person, ids []string) ([]ruleView, error) {
	if len(ids) == 0 || len(ids) > 500 {
		return nil, badField("ids", "Give the rules of one list, in their new order.")
	}
	var owner, scope string
	for i, id := range ids {
		rec, err := s.app.FindRecordById("mail_rules", id)
		if err != nil || !s.canUseRule(p, rec) {
			return nil, router.NewNotFoundError("That rule does not exist.", nil)
		}
		o, sc := rec.GetString("owner"), ""
		if o == "" {
			sc = rec.GetString("account")
		}
		if i > 0 && (o != owner || sc != scope) {
			return nil, badField("ids", "Order the rules of one list at a time.")
		}
		owner, scope = o, sc
	}
	filter := "owner = {:o}"
	if owner == "" {
		filter = "owner = '' && account = {:a}"
	}
	all, err := s.app.FindRecordsByFilter("mail_rules", filter, "order,created", 0, 0, dbx.Params{"o": owner, "a": scope})
	if err != nil {
		return nil, fmt.Errorf("list rules to order: %w", err)
	}
	slices.SortStableFunc(all, func(a, b *core.Record) int {
		ia, ib := slices.Index(ids, a.Id), slices.Index(ids, b.Id)
		switch {
		case ia >= 0 && ib >= 0:
			return ia - ib
		case ia >= 0:
			return -1
		case ib >= 0:
			return 1
		}
		return 0
	})
	err = s.app.RunInTransaction(func(tx core.App) error {
		for i, r := range all {
			if r.GetInt("order") == i+1 {
				continue
			}
			r.Set("order", i+1)
			if err := tx.Save(r); err != nil {
				return fmt.Errorf("order rule %s: %w", r.Id, err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.rechipFor(ctx, owner, scope)
	return s.ListRules(p)
}

// QueueApplyRule enqueues the job that applies a rule to the last 30 days.
func (s *Service) QueueApplyRule(ctx context.Context, p *household.Person, id string) error {
	rec, err := s.app.FindRecordById("mail_rules", id)
	if err != nil || !s.canUseRule(p, rec) {
		return router.NewNotFoundError("That rule does not exist.", nil)
	}
	m := jobs.Get(s.app)
	if m == nil {
		return router.NewApiError(http.StatusServiceUnavailable, "Background work is not running.", nil)
	}
	_, err = m.Enqueue(ctx, ruleApplyJob, id, time.Time{})
	return err
}

// rulesAccounts are the accounts a rule's list covers: the account it names, or every account of its owner.
func (s *Service) rulesAccounts(owner, account string) []*core.Record {
	if owner == "" || account != "" {
		if a, err := s.app.FindRecordById("mail_accounts", account); err == nil {
			return []*core.Record{a}
		}
		return nil
	}
	accs, _ := s.app.FindRecordsByFilter("mail_accounts", "owner = {:o}", "", 0, 0, dbx.Params{"o": owner})
	return accs
}

// ApplyRule moves the Inbox mail of the last 30 days that a rule files in a folder (or Spam or Trash), at the
// provider, in the accounts it covers; chips follow every rule change already (rechip.go).
func (s *Service) ApplyRule(ctx context.Context, ruleID string) error {
	rec, err := s.app.FindRecordById("mail_rules", ruleID)
	if err != nil {
		return nil // deleted meanwhile
	}
	rule := ruleFromRecord(rec)
	if !rule.Action.moves() {
		return nil
	}
	for _, acc := range s.rulesAccounts(rule.Owner, rule.Account) {
		if err := s.applyRuleTo(ctx, rule, acc); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) applyRuleTo(ctx context.Context, rule Rule, acc *core.Record) error {
	cenv, err := s.loadClassifyEnv(s.app, acc)
	if err != nil {
		return err
	}
	dst := s.ruleDestination(acc, rule.Action)
	if dst == nil {
		return nil // the folder was removed, is another account's, or the account has no Spam or Trash
	}
	var rows []struct {
		ProviderID string `db:"providerId"`
		Folder     string `db:"folder"`
		FromAddr   string `db:"fromAddr"`
		FromName   string `db:"fromName"`
		Subject    string `db:"subject"`
		ListID     string `db:"listId"`
		Automated  bool   `db:"automated"`
		IMIP       string `db:"imip"`
	}
	err = s.app.DB().NewQuery(`SELECT m.providerId, m.folder, m.fromAddr, m.fromName, m.subject, m.listId, m.automated, m.imip
		FROM mail_messages m JOIN mail_folders f ON f.id = m.folder LEFT JOIN mail_threads t ON t.id = m.thread
		WHERE m.account = {:a} AND m.own = FALSE AND f.role = 'inbox' AND m.date >= {:from} ORDER BY m.date DESC`).
		Bind(dbx.Params{"a": acc.Id, "from": ledgerTime(time.Now().Add(-ruleWindow))}).All(&rows)
	if err != nil {
		return fmt.Errorf("list recent mail of %s: %w", acc.Id, err)
	}
	moves := map[string][]string{} // source folder id -> provider ids
	for _, r := range rows {
		m := Msg{FromAddr: r.FromAddr, FromName: r.FromName, Subject: r.Subject, ListID: r.ListID, Automated: r.Automated,
			Wants:  WantsReader(r.FromAddr, r.Subject, r.IMIP),
			Family: IsFamily(cenv.ownAddress(r.FromAddr), s.cards.Sender(ctx, r.FromAddr))}
		if rule.matches(m) {
			moves[r.Folder] = append(moves[r.Folder], r.ProviderID)
		}
	}
	if len(moves) == 0 {
		return nil
	}
	err = s.withSource(ctx, acc, func(src mailsrc.Source) error {
		for from, ids := range moves {
			fr, err := s.app.FindRecordById("mail_folders", from)
			if err != nil {
				continue
			}
			if _, err := src.Move(ctx, folderOf(fr), ids, folderOf(dst)); err != nil {
				return fmt.Errorf("move mail for rule %s: %w", rule.ID, err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.SyncNow(acc.Id)
	return nil
}

// ruleDestination is the folder of acc a rule's move files mail in: its folder when that is acc's, else acc's folder
// of the role `to` names (Spam or Trash); nil when acc has none.
func (s *Service) ruleDestination(acc *core.Record, a RuleAction) *core.Record {
	if a.Folder != "" {
		dst, err := s.app.FindRecordById("mail_folders", a.Folder)
		if err != nil || dst.GetString("account") != acc.Id {
			return nil
		}
		return dst
	}
	if role := ruleMoveRoles[a.To]; role != "" {
		dst, _ := s.roleFolder(acc.Id, role)
		return dst
	}
	return nil
}

// ruleMoveRoles are the places a rule can move mail to besides a folder: Spam (Block sender) and Trash.
var ruleMoveRoles = map[string]string{"spam": mailsrc.RoleJunk, "trash": mailsrc.RoleTrash}

// RegisterJobs registers mail's background jobs with the job manager.
func RegisterJobs(m *jobs.Manager, s *Service) {
	m.Register(ruleApplyJob, func(ctx context.Context, j jobs.Job) error { return s.ApplyRule(ctx, j.Target) }, jobs.Options{Timeout: time.Hour})
	m.Register(rechipJob, func(ctx context.Context, j jobs.Job) error { return s.Rechip(ctx, j.Target) }, jobs.Options{Timeout: time.Hour})
	jobs.Every(s.app, "mail_cache_evict", "*/10 * * * *", func() error {
		if err := s.cache.Evict(); err != nil {
			return err
		}
		return s.cache.Sweep()
	})
	jobs.Every(s.app, "mail-snooze-wake", "* * * * *", func() error { return s.WakeDue(context.Background()) })
	jobs.Every(s.app, "mail-reminder-due", "* * * * *", func() error { return s.RemindDue(context.Background()) })
	m.Register(cacheEmptyJob, func(context.Context, jobs.Job) error { return s.emptyCache() }, jobs.Options{Timeout: 10 * time.Minute})
	s.registerSendJob(m)
}
