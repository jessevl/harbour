// @file 035a_mail_chips.go
// @description Migration 035a (the simpler model): mail's trays become the Inbox's chips. `mail_threads` gets `chip` (family, updates or none), `manualChip` and `inbox`, filled from the old `tray` and `manualTray`; the tray and per-child columns (`tray`, `trayBy`, `manualTray` and `forPeople` of threads, `tray` and `forPeople` of messages) and the tray indexes go. `mail_rules` gets `builtin`; a rule's `action.tray` becomes `action.chip` ("needs-you" is "all"), and rules about a child (`match.forPerson`, or nothing left to do without `action.forPerson`) are deleted. Spam and Trash folders are indexed, because the sidebar's combined Spam and Trash list them.
// Used by: the migration runner. Idempotent (the backfill runs only while `tray` is still a column; the rule rewrite finds nothing to change the second time); there is no down migration.
//
// A thread's chip is recomputed by the rules on its next change; the backfill keeps what the trays said until then
// (Needs you and Done become no chip, Family and Updates stay, a move by hand stays a move by hand). A message keeps
// no chip: a move by hand is the thread's.
package migrations

import (
	"encoding/json"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunMailChips, nil)
}

var mailChips = []string{"family", "updates"}

// RunMailChips applies migration 035a; it is idempotent (the test runs it twice).
func RunMailChips(app core.App) error {
	threads, err := app.FindCollectionByNameOrId("mail_threads")
	if err != nil {
		return fmt.Errorf("035a needs mail_threads (019): %w", err)
	}
	msgs, err := app.FindCollectionByNameOrId("mail_messages")
	if err != nil {
		return fmt.Errorf("035a needs mail_messages (019): %w", err)
	}
	rules, err := app.FindCollectionByNameOrId("mail_rules")
	if err != nil {
		return fmt.Errorf("035a needs mail_rules (020): %w", err)
	}

	// New columns first, so the backfill can write them.
	if addFields(threads, &core.SelectField{Name: "chip", MaxSelect: 1, Values: mailChips}, &core.BoolField{Name: "manualChip"}, &core.BoolField{Name: "inbox"}) {
		if err := app.Save(threads); err != nil {
			return fmt.Errorf("035a: add chip to mail_threads: %w", err)
		}
	}
	if addFields(rules, &core.TextField{Name: "builtin", Max: 20}) {
		if err := app.Save(rules); err != nil {
			return fmt.Errorf("035a: add builtin to mail_rules: %w", err)
		}
	}

	if threads.Fields.GetByName("tray") != nil {
		stmts := []string{
			"UPDATE mail_threads SET chip = CASE WHEN tray IN ('family', 'updates') THEN tray ELSE '' END, manualChip = COALESCE(manualTray, FALSE)",
			`UPDATE mail_threads SET inbox = EXISTS (SELECT 1 FROM mail_messages m JOIN mail_folders f ON f.id = m.folder
				WHERE m.thread = mail_threads.id AND f.role = 'inbox')`,
			// A move by hand of an archived thread was kept on its newest incoming message.
			`UPDATE mail_threads SET chip = COALESCE((SELECT CASE WHEN m.tray IN ('family', 'updates') THEN m.tray ELSE '' END FROM mail_messages m
				WHERE m.thread = mail_threads.id AND m.own = FALSE ORDER BY m.date DESC LIMIT 1), '') WHERE manualTray = TRUE AND tray = 'done'`,
		}
		for _, s := range stmts {
			if _, err := app.DB().NewQuery(s).Execute(); err != nil {
				return fmt.Errorf("035a: backfill mail_threads: %w", err)
			}
		}
	}
	if err := rewriteRules(app); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery("UPDATE mail_folders SET indexed = TRUE WHERE role IN ('junk', 'trash') AND indexed = FALSE").Execute(); err != nil {
		return fmt.Errorf("035a: index Spam and Trash: %w", err)
	}

	// The old columns and their indexes go; an index must be dropped before its column.
	for _, idx := range []string{"idx_mail_threads_account_tray", "idx_mail_threads_tray"} {
		if _, err := app.DB().NewQuery("DROP INDEX IF EXISTS `" + idx + "`").Execute(); err != nil {
			return fmt.Errorf("035a: drop %s: %w", idx, err)
		}
	}
	changed := removeIndexes(threads, "idx_mail_threads_account_tray", "idx_mail_threads_tray")
	changed = removeFields(threads, "tray", "trayBy", "manualTray", "forPeople") || changed
	changed = addIndex(threads, "idx_mail_threads_inbox", "`account`, `lastDate`, `id`", "`inbox` = TRUE") || changed
	changed = addIndex(threads, "idx_mail_threads_inbox_chip", "`account`, `chip`, `lastDate`, `id`", "`inbox` = TRUE") || changed
	if changed {
		if err := app.Save(threads); err != nil {
			return fmt.Errorf("035a: save mail_threads: %w", err)
		}
	}
	if removeFields(msgs, "tray", "forPeople") {
		if err := app.Save(msgs); err != nil {
			return fmt.Errorf("035a: save mail_messages: %w", err)
		}
	}
	if !hasIndex(rules, "idx_mail_rules_builtin") {
		// Unique: one built-in rule of a kind per person and per Home mailbox.
		rules.AddIndex("idx_mail_rules_builtin", true, "`owner`, `account`, `builtin`", "`builtin` != ''")
		if err := app.Save(rules); err != nil {
			return fmt.Errorf("035a: save mail_rules: %w", err)
		}
	}
	return nil
}

// rewriteRules turns a rule's tray into a chip and removes what was about a child.
func rewriteRules(app core.App) error {
	recs, err := app.FindRecordsByFilter("mail_rules", "1=1", "", 0, 0)
	if err != nil {
		return fmt.Errorf("035a: list mail_rules: %w", err)
	}
	for _, r := range recs {
		var match, action map[string]any
		_ = r.UnmarshalJSONField("match", &match)
		_ = r.UnmarshalJSONField("action", &action)
		if match == nil {
			match = map[string]any{}
		}
		if action == nil {
			action = map[string]any{}
		}
		_, hadTray := action["tray"]
		_, hadFor := action["forPerson"]
		_, hadMatchFor := match["forPerson"]
		if !hadTray && !hadFor && !hadMatchFor {
			continue
		}
		if s, _ := match["forPerson"].(string); s != "" {
			if err := app.Delete(r); err != nil {
				return fmt.Errorf("035a: delete rule %s about a child: %w", r.Id, err)
			}
			continue
		}
		delete(match, "forPerson")
		if tray, _ := action["tray"].(string); tray != "" {
			if tray == "needs-you" {
				tray = "all"
			}
			action["chip"] = tray
		}
		delete(action, "tray")
		delete(action, "forPerson")
		chip, _ := action["chip"].(string)
		folder, _ := action["folder"].(string)
		if chip == "" && folder == "" {
			if err := app.Delete(r); err != nil {
				return fmt.Errorf("035a: delete rule %s with nothing left to do: %w", r.Id, err)
			}
			continue
		}
		mj, _ := json.Marshal(match)
		aj, _ := json.Marshal(action)
		r.Set("match", json.RawMessage(mj))
		r.Set("action", json.RawMessage(aj))
		if err := app.Save(r); err != nil {
			return fmt.Errorf("035a: save rule %s: %w", r.Id, err)
		}
	}
	return nil
}

// addFields adds the fields a collection does not have yet and reports whether it added any.
func addFields(c *core.Collection, fields ...core.Field) bool {
	added := false
	for _, f := range fields {
		if c.Fields.GetByName(f.GetName()) == nil {
			c.Fields.Add(f)
			added = true
		}
	}
	return added
}

// removeFields removes the fields a collection still has and reports whether it removed any.
func removeFields(c *core.Collection, names ...string) bool {
	removed := false
	for _, n := range names {
		if c.Fields.GetByName(n) != nil {
			c.Fields.RemoveByName(n)
			removed = true
		}
	}
	return removed
}

func hasIndex(c *core.Collection, name string) bool {
	for _, idx := range c.Indexes {
		if strings.Contains(idx, "`"+name+"`") || strings.Contains(idx, " "+name+" ") {
			return true
		}
	}
	return false
}

func removeIndexes(c *core.Collection, names ...string) bool {
	removed := false
	for _, n := range names {
		if hasIndex(c, n) {
			c.RemoveIndex(n)
			removed = true
		}
	}
	return removed
}

func addIndex(c *core.Collection, name, columns, where string) bool {
	if hasIndex(c, name) {
		return false
	}
	c.AddIndex(name, false, columns, where)
	return true
}
