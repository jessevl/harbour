// @file mail_messages_test.go
// @description Schema tests of migrations 019 and 020 (as 035a left them: chips instead of trays): the fields and indexes of the mail index, cache, findings, rules and senders collections, no API rules, the full-text triggers, cascade from the account, and a second run that changes nothing.
package migrations_test

import (
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestMailIndexCollections(t *testing.T) {
	app := testutil.NewApp(t)
	want := map[string][]string{
		"mail_threads": {"account", "providerThreadId", "subject", "subjectKey", "participants", "lastDate", "lastIncomingDate", "count", "unread", "chip", "manualChip",
			"inbox", "muted", "findingsOffered", "findingsAccepted", "findingKinds", "hasAttachments", "snippet"},
		"mail_messages": {"account", "folder", "thread", "uid", "providerId", "messageId", "inReplyTo", "references", "fromName", "fromAddr", "to", "cc", "replyTo",
			"subject", "snippet", "date", "seen", "flagged", "answered", "draft", "size", "hasAttachments", "listId", "automated", "imip", "own", "asks", "extractedAt"},
		"mail_cache":    {"message", "file", "size", "lastUsedAt"},
		"mail_findings": {"thread", "message", "kind", "state", "confidence", "key", "evidence", "payload", "match", "result", "drift", "supersededBy", "actedBy", "actedAt"},
		"mail_rules":    {"owner", "account", "order", "name", "builtin", "match", "action", "enabled"},
		"mail_senders":  {"user", "address", "images"},
	}
	for name, fields := range want {
		c, err := app.FindCollectionByNameOrId(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, f := range fields {
			if c.Fields.GetByName(f) == nil {
				t.Errorf("%s.%s missing", name, f)
			}
		}
		if c.ListRule != nil || c.ViewRule != nil || c.CreateRule != nil || c.UpdateRule != nil || c.DeleteRule != nil {
			t.Errorf("%s has API rules", name)
		}
	}
	for table, idx := range map[string][]string{
		"mail_messages":   {"idx_mail_messages_provider", "idx_mail_messages_thread", "idx_mail_messages_msgid", "idx_mail_messages_folder"},
		"mail_threads":    {"idx_mail_threads_inbox", "idx_mail_threads_inbox_chip", "idx_mail_threads_subject", "idx_mail_threads_provider"},
		"mail_cache":      {"idx_mail_cache_message", "idx_mail_cache_used"},
		"mail_body_terms": {"idx_mail_body_terms_message"},
	} {
		have := sqliteNames(t, app, "index", table)
		for _, i := range idx {
			if !have[i] {
				t.Errorf("index %s on %s missing", i, table)
			}
		}
	}
	for _, trg := range []string{"mail_index_fts_ai", "mail_index_fts_au", "mail_index_fts_ad"} {
		if !sqliteNames(t, app, "trigger", "mail_messages")[trg] {
			t.Errorf("trigger %s missing", trg)
		}
	}
	before := schemaSnapshot(t, app)
	if err := migrations.RunMailMessages(app); err != nil {
		t.Fatalf("019 second run: %v", err)
	}
	if err := migrations.RunMailCacheFindings(app); err != nil {
		t.Fatalf("020 second run: %v", err)
	}
	if after := schemaSnapshot(t, app); len(before) != len(after) {
		t.Errorf("schema changed on the second run: %d -> %d definitions", len(before), len(after))
	}
}

func TestMailMessageFullTextAndCascade(t *testing.T) {
	app := testutil.NewApp(t)
	jelle := testutil.CreateAdult(t, app, "jelle@example.com")
	accCol, _ := app.FindCollectionByNameOrId("mail_accounts")
	acc := core.NewRecord(accCol)
	acc.Set("owner", jelle.Id)
	acc.Set("address", "j@mail.test")
	acc.Set("protocol", "imap")
	acc.Set("auth", "password")
	if err := app.Save(acc); err != nil {
		t.Fatal(err)
	}
	fCol, _ := app.FindCollectionByNameOrId("mail_folders")
	f := core.NewRecord(fCol)
	f.Set("account", acc.Id)
	f.Set("path", "INBOX")
	if err := app.Save(f); err != nil {
		t.Fatal(err)
	}
	mCol, _ := app.FindCollectionByNameOrId("mail_messages")
	msg := core.NewRecord(mCol)
	msg.Set("account", acc.Id)
	msg.Set("folder", f.Id)
	msg.Set("providerId", "1:1")
	msg.Set("subject", "Sportdag op vrijdag")
	msg.Set("fromName", "Zoe Jansen")
	msg.Set("fromAddr", "zoe@school.test")
	msg.Set("to", `[{"name":"Jelle","address":"j@mail.test"}]`)
	if err := app.Save(msg); err != nil {
		t.Fatal(err)
	}
	hits := func(q string) int {
		var n int
		err := app.DB().NewQuery("SELECT COUNT(*) FROM mail_index_fts WHERE mail_index_fts MATCH {:q}").Bind(map[string]any{"q": q}).Row(&n)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if hits("sportdag") != 1 || hits("zoe") != 1 {
		t.Error("subject and names are not searchable")
	}
	msg.Set("subject", "Studiedag")
	if err := app.Save(msg); err != nil {
		t.Fatal(err)
	}
	if hits("sportdag") != 0 || hits("studiedag") != 1 {
		t.Error("an update did not replace the indexed subject")
	}
	if err := app.Delete(acc); err != nil {
		t.Fatal(err)
	}
	if hits("studiedag") != 0 {
		t.Error("deleting the account left index entries")
	}
}
