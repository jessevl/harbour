// @file secrets_test.go
// @description Tests Seal and Open: round trip, tampering, context binding, key creation and permissions, and the per-app box.
package secrets

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"harbour/internal/testutil"
)

func TestSealOpenRoundTrip(t *testing.T) {
	b, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := b.Seal([]byte("imap-password"), "mail_accounts/abc/secret")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("imap-password")) {
		t.Fatal("the plain text is visible in the sealed value")
	}
	plain, err := b.Open(sealed, "mail_accounts/abc/secret")
	if err != nil || string(plain) != "imap-password" {
		t.Fatalf("open: %q %v", plain, err)
	}
	again, _ := b.Seal([]byte("imap-password"), "mail_accounts/abc/secret")
	if bytes.Equal(sealed, again) {
		t.Fatal("two seals of one value must differ (random nonce)")
	}
	empty, _ := b.Seal(nil, "")
	if plain, err := b.Open(empty, ""); err != nil || len(plain) != 0 {
		t.Fatalf("empty value: %q %v", plain, err)
	}
}

func TestOpenRefusesTamperedWrongContextAndWrongKey(t *testing.T) {
	b, _ := Load(t.TempDir())
	other, _ := Load(t.TempDir())
	sealed, _ := b.Seal([]byte("token"), "row1")

	flipped := append([]byte(nil), sealed...)
	flipped[len(flipped)-1] ^= 1
	for name, c := range map[string]struct {
		box     *Box
		value   []byte
		context string
	}{
		"tampered":        {b, flipped, "row1"},
		"wrong context":   {b, sealed, "row2"},
		"wrong key":       {other, sealed, "row1"},
		"truncated":       {b, sealed[:10], "row1"},
		"empty":           {b, nil, "row1"},
		"unknown version": {b, append([]byte{9}, sealed[1:]...), "row1"},
	} {
		if _, err := c.box.Open(c.value, c.context); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}

func TestKeyIsCreatedOnceAndKept(t *testing.T) {
	dir := t.TempDir()
	first, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, KeyFile)
	info, err := os.Stat(path)
	if err != nil || info.Size() != 32 {
		t.Fatalf("key file: %v %v", info, err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("key mode %v, want 0600", info.Mode().Perm())
	}
	sealed, _ := first.Seal([]byte("x"), "")
	second, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if plain, err := second.Open(sealed, ""); err != nil || string(plain) != "x" {
		t.Fatalf("a restart lost the key: %q %v", plain, err)
	}
}

func TestLoadRejectsAKeyOfTheWrongSize(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, KeyFile), []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Fatal("a short key must be refused, not padded")
	}
}

func TestForAppCachesTheBox(t *testing.T) {
	app := testutil.NewApp(t)
	a, err := ForApp(app)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := ForApp(app)
	if a != b {
		t.Fatal("ForApp must return one box per app")
	}
	if _, err := os.Stat(filepath.Join(app.DataDir(), KeyFile)); err != nil {
		t.Fatalf("key not in the data dir: %v", err)
	}
}

func TestDeriveIsStableAndPerPurpose(t *testing.T) {
	b, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a1, a2, other := b.Derive("a"), b.Derive("a"), b.Derive("b")
	if len(a1) != 32 || !bytes.Equal(a1, a2) || bytes.Equal(a1, other) {
		t.Fatalf("derive: len %d, stable %v, distinct %v", len(a1), bytes.Equal(a1, a2), !bytes.Equal(a1, other))
	}
}
