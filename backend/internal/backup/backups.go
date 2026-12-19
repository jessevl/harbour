// @file backups.go
// @description Settings › Server › Backups over PocketBase's own backups: the list with date and size, a backup made now in the background with how far it got, a one-time download link, removal, and the nightly backup with a kept count (PocketBase's backup cron settings). Restore stays outside the app: it is unzipping a backup into an empty pb_data before the start (deploy/README.md).
// Used by: routes.go; internal/server (wiring).
//
// The handlers call PocketBase's backup API in Go (CreateBackup, the backups filesystem, the settings), so the PocketBase
// dashboard and its superuser token are never needed. The mail package's OnBackupCreate hook keeps the mail cache out
// of every backup made here, as it does for the dashboard's and the cron's. A backup holds secret.key and every sealed
// secret of the household, so it is as strong as the superuser: admins may see the list and make one, and only the
// owner, who is the superuser, may download, remove or schedule them.
package backup

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	// linkLife is how long a download link works; it works once.
	linkLife = time.Minute
	// autoPrefix is the name PocketBase's cron gives the nightly backups (core/backup.go).
	autoPrefix = "@auto_pb_backup_"
	// nightlyMinute and nightlyHour are when the nightly backup runs, in the household's time zone at the moment the
	// schedule is saved (PocketBase's cron runs in UTC, so a change of summer time moves it by an hour).
	nightlyMinute = 15
	nightlyHour   = 2
	// MaxKeep is the most nightly backups that can be kept.
	MaxKeep = 30
)

// keyPattern is what a backup's name looks like: PocketBase's own names, the nightly ones and Harbour's.
var keyPattern = regexp.MustCompile(`^@?[A-Za-z0-9_.-]{1,150}\.zip$`)

// ErrBusy is a backup (or a restore from the dashboard) that is under way already.
var ErrBusy = errors.New("backups: a backup is being made")

// ErrNotFound is a backup or a download link that does not exist.
var ErrNotFound = errors.New("backups: not found")

// Backup is one backup as the list shows it.
type Backup struct {
	Key      string `json:"key"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
	// Auto is a nightly backup (PocketBase's cron); the kept count applies only to those.
	Auto bool `json:"auto"`
}

// Making is the backup under way: its name and how many bytes of its archive are written so far.
type Making struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
}

// Schedule is the nightly backup: on or off, how many are kept, and whether the cron was set elsewhere (the dashboard)
// to something other than Harbour's nightly time.
type Schedule struct {
	Enabled bool `json:"enabled"`
	Keep    int  `json:"keep"`
	Custom  bool `json:"custom"`
}

// Service makes backups in the background and hands out download links.
type Service struct {
	app core.App
	now func() time.Time

	mu      sync.Mutex
	running string // the backup this service is making
	failed  string // why the last backup made here failed; "" when it worked
	links   map[string]link
	wg      sync.WaitGroup
}

type link struct {
	key     string
	expires time.Time
}

// New returns the backup service of app.
func New(app core.App) *Service {
	return &Service{app: app, now: time.Now, links: map[string]link{}}
}

// RegisterHooks waits, at shutdown, for a backup this service is making, so the archive is not cut off half-way.
func (s *Service) RegisterHooks(app core.App) {
	app.OnTerminate().BindFunc(func(e *core.TerminateEvent) error {
		s.wg.Wait()
		return e.Next()
	})
}

// List returns every backup, the newest first.
func (s *Service) List(ctx context.Context) ([]Backup, error) {
	fsys, err := s.app.NewBackupsFilesystem()
	if err != nil {
		return nil, fmt.Errorf("open backups: %w", err)
	}
	defer fsys.Close()
	fsys.SetContext(ctx)
	objects, err := fsys.List("")
	if err != nil {
		return nil, fmt.Errorf("list backups: %w", err)
	}
	out := make([]Backup, 0, len(objects))
	for _, o := range objects {
		out = append(out, Backup{Key: o.Key, Size: o.Size, Modified: o.ModTime.UTC().Format(time.RFC3339), Auto: strings.HasPrefix(o.Key, autoPrefix)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Modified != out[j].Modified {
			return out[i].Modified > out[j].Modified
		}
		return out[i].Key < out[j].Key
	})
	return out, nil
}

// Making returns the backup under way, from this service, the nightly cron or the dashboard, or nil.
func (s *Service) Making() *Making {
	s.mu.Lock()
	name := s.running
	s.mu.Unlock()
	if name == "" {
		if v, ok := s.app.Store().Get(core.StoreKeyActiveBackup).(string); ok {
			name = v
		}
		if name == "" && !s.app.Store().Has(core.StoreKeyActiveBackup) {
			return nil
		}
	}
	return &Making{Name: name, Bytes: s.written()}
}

// written is the size of the archive being written: PocketBase builds it in its temp folder before storing it.
func (s *Service) written() int64 {
	files, _ := filepath.Glob(filepath.Join(s.app.DataDir(), core.LocalTempDirName, "pb_backup_*"))
	var newest os.FileInfo
	for _, f := range files {
		if info, err := os.Stat(f); err == nil && (newest == nil || info.ModTime().After(newest.ModTime())) {
			newest = info
		}
	}
	if newest == nil {
		return 0
	}
	return newest.Size()
}

// Failed is why the last backup made here failed, or "".
func (s *Service) Failed() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failed
}

// Start begins a backup in the background and returns its name. ErrBusy when one is under way.
func (s *Service) Start() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running != "" || s.app.Store().Has(core.StoreKeyActiveBackup) {
		return "", ErrBusy
	}
	name := "harbour_" + s.now().UTC().Format("20060102_150405") + ".zip"
	s.running = name
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		err := s.app.CreateBackup(context.Background(), name)
		s.mu.Lock()
		s.running = ""
		s.failed = ""
		if err != nil {
			s.failed = err.Error()
		}
		s.mu.Unlock()
		if err != nil {
			s.app.Logger().Error("backups: making a backup failed", "name", name, "error", err.Error())
		}
	}()
	return name, nil
}

// Wait blocks until the backup this service is making is done.
func (s *Service) Wait() { s.wg.Wait() }

// exists reports whether key names a backup; a malformed key is ErrNotFound.
func (s *Service) exists(ctx context.Context, key string) error {
	if !keyPattern.MatchString(key) {
		return ErrNotFound
	}
	fsys, err := s.app.NewBackupsFilesystem()
	if err != nil {
		return fmt.Errorf("open backups: %w", err)
	}
	defer fsys.Close()
	fsys.SetContext(ctx)
	ok, err := fsys.Exists(key)
	if err != nil {
		return fmt.Errorf("find backup %s: %w", key, err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// Delete removes a backup. ErrBusy for the one being made or restored.
func (s *Service) Delete(ctx context.Context, key string) error {
	if err := s.exists(ctx, key); err != nil {
		return err
	}
	if active, _ := s.app.Store().Get(core.StoreKeyActiveBackup).(string); active == key {
		return ErrBusy
	}
	fsys, err := s.app.NewBackupsFilesystem()
	if err != nil {
		return fmt.Errorf("open backups: %w", err)
	}
	defer fsys.Close()
	fsys.SetContext(ctx)
	if err := fsys.Delete(key); err != nil {
		return fmt.Errorf("delete backup %s: %w", key, err)
	}
	return nil
}

// Link returns a token that downloads the backup once, within a minute.
func (s *Service) Link(ctx context.Context, key string) (string, error) {
	if err := s.exists(ctx, key); err != nil {
		return "", err
	}
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("download token: %w", err)
	}
	token := hex.EncodeToString(raw)
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for t, l := range s.links { // drop the stale ones while here
		if now.After(l.expires) {
			delete(s.links, t)
		}
	}
	s.links[token] = link{key: key, expires: now.Add(linkLife)}
	return token, nil
}

// redeem spends a download token and returns its backup's key.
func (s *Service) redeem(token string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.links[token]
	delete(s.links, token)
	if !ok || s.now().After(l.expires) {
		return "", ErrNotFound
	}
	return l.key, nil
}

// GetSchedule reads the nightly backup from PocketBase's settings.
func (s *Service) GetSchedule() Schedule {
	b := s.app.Settings().Backups
	keep := b.CronMaxKeep
	if keep <= 0 {
		keep = 7
	}
	return Schedule{Enabled: b.Cron != "", Keep: keep, Custom: b.Cron != "" && !nightlyPattern.MatchString(b.Cron)}
}

// nightlyPattern matches every cron NightlyCron makes (once a day), whatever the offset was when it was saved.
var nightlyPattern = regexp.MustCompile(`^\d{1,2} \d{1,2} \* \* \*$`)

// SetSchedule turns the nightly backup on (keeping the newest keep of them) or off.
func (s *Service) SetSchedule(enabled bool, keep int, timeZone string) (Schedule, error) {
	if keep < 1 || keep > MaxKeep {
		return Schedule{}, fmt.Errorf("keep %d: %w", keep, errKeep)
	}
	settings := s.app.Settings()
	settings.Backups.CronMaxKeep = keep
	settings.Backups.Cron = ""
	if enabled {
		settings.Backups.Cron = NightlyCron(timeZone, s.now())
	}
	if err := s.app.Save(settings); err != nil {
		return Schedule{}, fmt.Errorf("save backup schedule: %w", err)
	}
	return s.GetSchedule(), nil
}

var errKeep = errors.New("keep must be 1 to 30")

// NightlyCron is the cron expression (in UTC, as PocketBase's cron runs) for a quarter past two at night in the
// household's time zone, at its offset on the day of now. An unknown zone counts as UTC.
func NightlyCron(timeZone string, now time.Time) string {
	loc, err := time.LoadLocation(timeZone)
	if err != nil || timeZone == "" {
		loc = time.UTC
	}
	y, m, d := now.In(loc).Date()
	local := time.Date(y, m, d, nightlyHour, nightlyMinute, 0, 0, loc).UTC()
	return fmt.Sprintf("%d %d * * *", local.Minute(), local.Hour())
}
