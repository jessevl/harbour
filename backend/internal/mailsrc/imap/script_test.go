// @file script_test.go
// @description Tests the responses imapmemserver cannot give: SPECIAL-USE attributes, CONDSTORE (HIGHESTMODSEQ, CHANGEDSINCE) and the choice not to search for removed messages when the counts add up. A tiny scripted server answers canned lines.
package imap

import (
	"bufio"
	"context"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"harbour/internal/mailsrc"
)

// scripted is a one-connection-at-a-time IMAP server that answers each command with canned untagged lines.
type scripted struct {
	ln   net.Listener
	mu   sync.Mutex
	cmds []string
	// reply returns the untagged lines for a command (after the tag), keyed by its upper-case verb prefix.
	reply func(cmd string) []string
}

func newScripted(t *testing.T, reply func(cmd string) []string) *scripted {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &scripted{ln: ln, reply: reply}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(c)
		}
	}()
	return s
}

const scriptCaps = "IMAP4rev1 CONDSTORE SPECIAL-USE LIST-EXTENDED UIDPLUS IDLE"

func (s *scripted) serve(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	_, _ = c.Write([]byte("* OK [CAPABILITY " + scriptCaps + "] ready\r\n"))
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		tag, cmd, _ := strings.Cut(strings.TrimRight(line, "\r\n"), " ")
		s.mu.Lock()
		s.cmds = append(s.cmds, cmd)
		s.mu.Unlock()
		var out []string
		switch verb := strings.ToUpper(strings.Fields(cmd)[0]); verb {
		case "CAPABILITY":
			out = []string{"* CAPABILITY " + scriptCaps}
		case "LOGIN", "LOGOUT":
		default:
			out = s.reply(cmd)
		}
		for _, l := range out {
			_, _ = c.Write([]byte(l + "\r\n"))
		}
		_, _ = c.Write([]byte(tag + " OK done\r\n"))
		if strings.HasPrefix(strings.ToUpper(cmd), "LOGOUT") {
			return
		}
	}
}

func (s *scripted) sent(prefix string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, c := range s.cmds {
		if strings.HasPrefix(strings.ToUpper(c), strings.ToUpper(prefix)) {
			out = append(out, c)
		}
	}
	return out
}

func (s *scripted) account() mailsrc.Account {
	_, port, _ := net.SplitHostPort(s.ln.Addr().String())
	p := 0
	for _, ch := range port {
		p = p*10 + int(ch-'0')
	}
	return mailsrc.Account{Username: "u", Password: "p", LAN: true, IMAP: mailsrc.Endpoint{Host: "127.0.0.1", Port: p, Security: mailsrc.SecurityNone}}
}

func TestSpecialUseAndCondstore(t *testing.T) {
	modseq := "90"
	srv := newScripted(t, func(cmd string) []string {
		up := strings.ToUpper(cmd)
		switch {
		case strings.HasPrefix(up, "LIST"):
			return []string{
				`* LIST (\HasNoChildren \Sent) "/" "Gesendet"`,
				`* LIST (\HasNoChildren) "/" "INBOX"`,
				`* LIST (\Noselect \HasChildren) "/" "[Mail]"`,
				`* LIST (\HasNoChildren \Archive) "/" "Alt"`,
			}
		case strings.HasPrefix(up, "STATUS"):
			name := strings.Trim(strings.Fields(cmd)[1], `"`)
			return []string{`* STATUS "` + name + `" (MESSAGES 4 UIDNEXT 5 UIDVALIDITY 7 HIGHESTMODSEQ ` + modseq + `)`}
		case strings.HasPrefix(up, "EXAMINE"), strings.HasPrefix(up, "SELECT"):
			return []string{`* 4 EXISTS`, `* OK [UIDVALIDITY 7] ok`, `* OK [UIDNEXT 5] ok`, `* OK [HIGHESTMODSEQ ` + modseq + `] ok`, `* FLAGS (\Seen)`}
		case strings.HasPrefix(up, "UID FETCH"):
			return []string{`* 2 FETCH (UID 2 FLAGS (\Seen \Flagged) MODSEQ (85))`}
		}
		return nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	src, err := Open(ctx, srv.account(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()

	fs, err := src.Folders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	roles := map[string]string{}
	for _, f := range fs {
		roles[f.Path] = f.Role
		if f.HighestModseq != 90 || f.UIDValidity != 7 || f.Total != 4 {
			t.Errorf("%s = %+v", f.Path, f)
		}
	}
	if len(fs) != 3 || roles["Gesendet"] != "sent" || roles["Alt"] != "archive" || roles["INBOX"] != "inbox" {
		t.Errorf("folders = %v (the \\Noselect folder must be left out)", roles)
	}
	if got := srv.sent("LIST"); len(got) != 1 || !strings.Contains(strings.ToUpper(got[0]), "SPECIAL-USE") {
		t.Errorf("LIST sent = %v, want one asking for SPECIAL-USE", got)
	}

	known := []string{"7:1", "7:2", "7:3", "7:4"}
	folder := mailsrc.Folder{Path: "INBOX"}
	// The modseq moved: only the changed flags are asked for, and no search for removed messages (4 messages = 4 known).
	ch, err := src.Sync(ctx, folder, mailsrc.SyncState{UIDValidity: 7, LastUID: 4, HighestModseq: 80, Known: known}, time.Time{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(ch.Flags) != 1 || ch.Flags[0].ID != "7:2" || !ch.Flags[0].Flags.Seen || !ch.Flags[0].Flags.Flagged {
		t.Errorf("flags = %+v", ch.Flags)
	}
	if ch.State.HighestModseq != 90 {
		t.Errorf("state modseq = %d", ch.State.HighestModseq)
	}
	fetches := srv.sent("UID FETCH")
	if len(fetches) != 1 || !strings.Contains(strings.ToUpper(fetches[0]), "CHANGEDSINCE 80") {
		t.Errorf("fetches = %v, want one with CHANGEDSINCE 80", fetches)
	}
	if got := srv.sent("UID SEARCH"); len(got) != 0 {
		t.Errorf("searched although the counts add up: %v", got)
	}
	if got := srv.sent("EXAMINE"); len(got) == 0 || !strings.Contains(strings.ToUpper(got[0]), "CONDSTORE") {
		t.Errorf("EXAMINE = %v, want CONDSTORE", got)
	}

	// The same modseq: nothing is fetched at all.
	before := len(srv.sent("UID FETCH"))
	if _, err := src.Sync(ctx, folder, mailsrc.SyncState{UIDValidity: 7, LastUID: 4, HighestModseq: 90, Known: known}, time.Time{}, 0); err != nil {
		t.Fatal(err)
	}
	if after := len(srv.sent("UID FETCH")); after != before {
		t.Errorf("fetched flags although HIGHESTMODSEQ is unchanged")
	}
}
