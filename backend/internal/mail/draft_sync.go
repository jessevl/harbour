// @file draft_sync.go
// @description The provider copy of a draft and a draft's attachments: the `mail-draft-sync` job appends the message to the account's Drafts folder after 5 seconds without another save and removes the previous copy, so Drafts holds one copy however much was typed; attachments are sealed files under drafts/<draft id>/ in the data directory (draft_files.go) that stay until the draft is sent or discarded.
// Used by: drafts.go (SaveDraft, DeleteDraft), outbox.go (the sender job removes both after a send), routes_compose.go (attachments).
package mail

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/calendar"
	"harbour/internal/household"
	"harbour/internal/jobs"
	"harbour/internal/mailsrc"
)

const (
	draftSyncJob   = "mail-draft-sync"
	draftQuietTime = 5 * time.Second
)

// now is the service's clock: the job manager's, so tests that move the manager's clock move the Undo window and
// Send later with it.
func (s *Service) now() time.Time {
	if m := jobs.Get(s.app); m != nil && m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

// draftLock serialises the writers of one draft (a save, the provider sync, a send).
func (s *Service) draftLock(id string) *sync.Mutex {
	m, _ := s.draftLocks.LoadOrStore(id, &sync.Mutex{})
	return m.(*sync.Mutex)
}

// scheduleDraftSync (re)starts the 5 second wait of a draft's provider copy: a pending job is moved on, else one is
// queued. A restart loses nothing: the job is in the database.
func (s *Service) scheduleDraftSync(id string) {
	m := jobs.Get(s.app)
	if m == nil {
		return
	}
	at := s.now().Add(draftQuietTime)
	res, err := s.app.DB().NewQuery("UPDATE jobs SET runAfter = {:at} WHERE type = {:t} AND target = {:id} AND state = 'pending'").
		Bind(dbx.Params{"at": at.UTC().Format("2006-01-02 15:04:05.000Z"), "t": draftSyncJob, "id": id}).Execute()
	if err == nil {
		if n, _ := res.RowsAffected(); n > 0 {
			return
		}
	}
	if _, err := m.Enqueue(context.Background(), draftSyncJob, id, at); err != nil {
		s.app.Logger().Warn("mail: could not queue the draft copy", "draft", id, "error", err)
	}
}

// syncDraft appends the draft to the provider's Drafts folder and removes the copy before it.
func (s *Service) syncDraft(ctx context.Context, id string) error {
	mu := s.draftLock(id)
	mu.Lock()
	defer mu.Unlock()
	rec, err := s.app.FindRecordById("mail_drafts", id)
	if err != nil {
		return nil // discarded or sent meanwhile
	}
	saved := rec.GetDateTime("savedAt")
	if !rec.GetDateTime("providerSavedAt").IsZero() && !rec.GetDateTime("providerSavedAt").Time().Before(saved.Time()) {
		return nil
	}
	d, err := s.draftOf(rec)
	if err != nil {
		return err
	}
	acc, err := s.app.FindRecordById("mail_accounts", rec.GetString("account"))
	if err != nil {
		return nil
	}
	built, err := s.buildMessage(d, acc, false)
	if err != nil {
		return fmt.Errorf("build draft %s: %w", id, err)
	}
	old := rec.GetString("providerId")
	var newID string
	err = s.withSource(ctx, acc, func(src mailsrc.Source) error {
		folder, ok := s.providerFolder(ctx, src, acc.Id, mailsrc.RoleDrafts)
		if !ok {
			return fmt.Errorf("account %s has no Drafts folder", acc.Id)
		}
		var aerr error
		if newID, aerr = src.Append(ctx, folder, built.Raw, mailsrc.Flags{Draft: true, Seen: true}); aerr != nil {
			return aerr
		}
		if old != "" {
			if derr := src.Delete(ctx, folder, []string{old}); derr != nil {
				s.app.Logger().Warn("mail: previous draft copy stays", "draft", id, "error", derr)
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("append draft %s: %w", id, err)
	}
	rec.Set("providerId", newID)
	rec.Set("providerSavedAt", saved)
	if err := s.app.Save(rec); err != nil {
		return fmt.Errorf("record the provider copy of draft %s: %w", id, err)
	}
	s.announce(acc.Id, "drafts")
	return nil
}

// deleteProviderDraft removes the provider's copy of a draft; a failure is logged, never fatal (the copy is only a
// copy, and a discard must not wait for the network).
func (s *Service) deleteProviderDraft(rec *core.Record) {
	old := rec.GetString("providerId")
	if old == "" {
		return
	}
	acc, err := s.app.FindRecordById("mail_accounts", rec.GetString("account"))
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	err = s.withSource(ctx, acc, func(src mailsrc.Source) error {
		folder, ok := s.providerFolder(ctx, src, acc.Id, mailsrc.RoleDrafts)
		if !ok {
			return nil
		}
		return src.Delete(ctx, folder, []string{old})
	})
	if err != nil {
		s.app.Logger().Warn("mail: provider draft not removed", "draft", rec.Id, "error", err)
	}
}

// providerFolder finds the account's folder with a role: from the index when the worker has listed it, else from the
// provider itself (an account that was just added, or a test that never started the worker).
func (s *Service) providerFolder(ctx context.Context, src mailsrc.Source, accountID, role string) (mailsrc.Folder, bool) {
	if rec, _ := s.roleFolder(accountID, role); rec != nil {
		return folderOf(rec), true
	}
	fs, err := src.Folders(ctx)
	if err != nil {
		return mailsrc.Folder{}, false
	}
	for _, f := range fs {
		if f.Role == role {
			return f, true
		}
	}
	return mailsrc.Folder{}, false
}

// --- attachments ---

func attachSealCtx(draft, att string) string { return "mailcache:draft:" + draft + ":" + att }

// removeDraftFiles deletes a draft's attachment files.
func (s *Service) removeDraftFiles(id string) { _ = os.RemoveAll(s.draftDir(id)) }

// readAttachment opens a draft's attachment.
func (s *Service) readAttachment(draft string, a AttachmentRef) ([]byte, error) {
	sealed, err := os.ReadFile(filepath.Join(s.draftDir(draft), a.ID+".bin"))
	if err != nil {
		return nil, fmt.Errorf("read attachment %s: %w", a.ID, err)
	}
	box, err := s.box()
	if err != nil {
		return nil, err
	}
	plain, err := box.Open(sealed, attachSealCtx(draft, a.ID))
	if err != nil {
		return nil, fmt.Errorf("open attachment %s: %w", a.ID, err)
	}
	return plain, nil
}

// writeAttachment seals data into the draft's directory and returns its reference.
func (s *Service) writeAttachment(draft, name, typ string, data []byte) (AttachmentRef, error) {
	ref := AttachmentRef{ID: "att" + core.GenerateDefaultRandomId()[:12], Name: cleanName(name), Type: typ, Size: int64(len(data))}
	if ref.Name == "" {
		ref.Name = "attachment"
	}
	if ref.Type == "" {
		ref.Type = "application/octet-stream"
	}
	box, err := s.box()
	if err != nil {
		return ref, err
	}
	sealed, err := box.Seal(data, attachSealCtx(draft, ref.ID))
	if err != nil {
		return ref, fmt.Errorf("seal attachment: %w", err)
	}
	dir := s.draftDir(draft)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ref, fmt.Errorf("make attachment directory: %w", err)
	}
	tmp := filepath.Join(dir, "."+ref.ID+".tmp")
	if err := os.WriteFile(tmp, sealed, 0o600); err != nil {
		return ref, fmt.Errorf("write attachment: %w", err)
	}
	if err := renameRetry(tmp, filepath.Join(dir, ref.ID+".bin")); err != nil {
		_ = os.Remove(tmp)
		return ref, fmt.Errorf("store attachment: %w", err)
	}
	return ref, nil
}

func tooBig() error {
	return router.NewApiError(http.StatusRequestEntityTooLarge, "A message can carry up to 25 MiB of attachments.", nil)
}

// pictureTypes are the picture formats a mail carries inline (what every mail client shows).
var pictureTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

// AddAttachment attaches a file to a draft; inline writes it into the body as a picture instead (only a picture can).
func (s *Service) AddAttachment(p *household.Person, id, name, typ string, data []byte, inline bool) (AttachmentRef, error) {
	ref, _, err := s.addAttachment(p, id, name, typ, data, inline)
	return ref, err
}

// addAttachment is AddAttachment that also says the version the draft has now, so the editor's next save is not stale.
func (s *Service) addAttachment(p *household.Person, id, name, typ string, data []byte, inline bool) (AttachmentRef, int, error) {
	if inline {
		typ = http.DetectContentType(data)
		if !pictureTypes[typ] {
			return AttachmentRef{}, 0, router.NewBadRequestError("That file is not a picture a mail can carry (PNG, JPEG, GIF or WebP).", nil)
		}
	}
	mu := s.draftLock(id)
	mu.Lock()
	defer mu.Unlock()
	rec, err := s.loadDraftRecord(p, id)
	if err != nil {
		return AttachmentRef{}, 0, err
	}
	d, err := s.draftOf(rec)
	if err != nil {
		return AttachmentRef{}, 0, err
	}
	total := int64(len(data))
	for _, a := range d.Attachments {
		total += a.Size
	}
	if total > maxAttachBytes {
		return AttachmentRef{}, 0, tooBig()
	}
	ref, err := s.writeAttachment(id, name, typ, data)
	if err != nil {
		return ref, 0, err
	}
	ref.Inline = inline
	d.Attachments = append(d.Attachments, ref)
	d.Untouched = false
	if err := s.storeDraft(rec, d, p.ID); err != nil {
		return ref, 0, err
	}
	s.scheduleDraftSync(id)
	return ref, rec.GetInt("version"), nil
}

// ReadDraftAttachment returns the bytes and the reference of a draft's attachment, for the editor to show a picture it
// holds.
func (s *Service) ReadDraftAttachment(p *household.Person, id, attID string) (AttachmentRef, []byte, error) {
	rec, err := s.loadDraftRecord(p, id)
	if err != nil {
		return AttachmentRef{}, nil, err
	}
	d, err := s.draftOf(rec)
	if err != nil {
		return AttachmentRef{}, nil, err
	}
	for _, a := range d.Attachments {
		if a.ID == attID {
			data, err := s.readAttachment(id, a)
			return a, data, err
		}
	}
	return AttachmentRef{}, nil, router.NewNotFoundError("That attachment does not exist.", nil)
}

// RemoveAttachment detaches a file.
func (s *Service) RemoveAttachment(p *household.Person, id, attID string) error {
	_, err := s.removeAttachment(p, id, attID)
	return err
}

// removeAttachment is RemoveAttachment that also says the version the draft has now.
func (s *Service) removeAttachment(p *household.Person, id, attID string) (int, error) {
	mu := s.draftLock(id)
	mu.Lock()
	defer mu.Unlock()
	rec, err := s.loadDraftRecord(p, id)
	if err != nil {
		return 0, err
	}
	d, err := s.draftOf(rec)
	if err != nil {
		return 0, err
	}
	kept := d.Attachments[:0]
	found := false
	for _, a := range d.Attachments {
		if a.ID == attID {
			found = true
			continue
		}
		kept = append(kept, a)
	}
	if !found {
		return 0, router.NewNotFoundError("That attachment does not exist.", nil)
	}
	d.Attachments = kept
	d.Untouched = false
	_ = os.Remove(filepath.Join(s.draftDir(id), attID+".bin"))
	if err := s.storeDraft(rec, d, p.ID); err != nil {
		return 0, err
	}
	s.scheduleDraftSync(id)
	return rec.GetInt("version"), nil
}

// userNow is the clock of every answer a person reads: the free times, the date "Saturday" means in a reply,
// the default start of the free-time search. It is calendar.Now, so HARBOUR_NOW (with HARBOUR_FAKE=1) moves it
// together with the family and the calendar; in real mode it is the real clock. Work the jobs scheduler runs (the Undo
// window, Send later's due time, retries) stays on now(): the scheduler polls the real clock, so a due time on a pinned
// clock would never come or come at once.
func (s *Service) userNow() time.Time { return calendar.Now() }
