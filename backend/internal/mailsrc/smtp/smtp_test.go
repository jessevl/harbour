// @file smtp_test.go
// @description Tests the SMTP adapter against smtpfake: sign-in over plain, STARTTLS and TLS (PLAIN and LOGIN), a wrong password (ErrAuth), the netguard and plain-connection refusals, a delivered message, a refused recipient (nothing delivered) and a failing DATA.
package smtp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/smtp/smtpfake"
)

func account(f *smtpfake.Fake, security string) mailsrc.Account {
	ep := mailsrc.Endpoint{Host: f.Host, Port: f.Port, Security: security}
	if security == mailsrc.SecurityTLS {
		ep.Port = f.TLSPort
	}
	return mailsrc.Account{Address: "jelle@harbour.test", Username: f.Username, Password: f.Password, SMTP: ep, LAN: true}
}

func ctxT(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

const raw = "From: jelle@harbour.test\r\nTo: wil@example.org\r\nSubject: Hi\r\n\r\nHello Wil\r\n"

func TestSignInModes(t *testing.T) {
	for _, loginOnly := range []bool{false, true} {
		f := smtpfake.New(t, "jelle", "pw")
		f.LoginOnly = loginOnly
		for _, sec := range []string{mailsrc.SecurityNone, mailsrc.SecuritySTARTTLS, mailsrc.SecurityTLS} {
			s, err := Open(ctxT(t), account(f, sec), Options{TLSConfig: f.TLSConfig})
			if err != nil {
				t.Errorf("login-only=%v %s: %v", loginOnly, sec, err)
				continue
			}
			_ = s.Close()
		}
	}
}

func TestSignInRefusals(t *testing.T) {
	f := smtpfake.New(t, "jelle", "pw")
	bad := account(f, mailsrc.SecurityNone)
	bad.Password = "wrong"
	if _, err := Open(ctxT(t), bad, Options{}); !errors.Is(err, mailsrc.ErrAuth) {
		t.Errorf("wrong password: %v, want ErrAuth", err)
	}
	f.RefuseAuth = true
	if _, err := Open(ctxT(t), account(f, mailsrc.SecurityNone), Options{}); !errors.Is(err, mailsrc.ErrAuth) {
		t.Errorf("refused auth: %v, want ErrAuth", err)
	}
	f.RefuseAuth = false

	noLAN := account(f, mailsrc.SecuritySTARTTLS)
	noLAN.LAN = false
	if _, err := Open(ctxT(t), noLAN, Options{TLSConfig: f.TLSConfig}); !errors.Is(err, mailsrc.ErrConnect) {
		t.Errorf("loopback without lan: %v, want ErrConnect", err)
	}
	plain := account(f, mailsrc.SecurityNone)
	plain.LAN = false
	if _, err := Open(ctxT(t), plain, Options{}); !errors.Is(err, mailsrc.ErrTLS) {
		t.Errorf("plain without lan: %v, want ErrTLS", err)
	}
	if _, err := Open(ctxT(t), account(f, mailsrc.SecurityTLS), Options{}); !errors.Is(err, mailsrc.ErrTLS) {
		t.Errorf("untrusted certificate: %v, want ErrTLS", err)
	}
	dead := account(f, mailsrc.SecurityNone)
	dead.SMTP.Port = 1
	if _, err := Open(ctxT(t), dead, Options{}); !errors.Is(err, mailsrc.ErrConnect) {
		t.Errorf("closed port: %v, want ErrConnect", err)
	}
}

func TestSendDelivers(t *testing.T) {
	f := smtpfake.New(t, "jelle", "pw")
	s, err := Open(ctxT(t), account(f, mailsrc.SecuritySTARTTLS), Options{TLSConfig: f.TLSConfig})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Send(ctxT(t), "jelle@harbour.test", []string{"wil@example.org", "silke@example.org"}, []byte(raw)); err != nil {
		t.Fatal(err)
	}
	// A second send on the same session works.
	if err := s.Send(ctxT(t), "jelle@harbour.test", []string{"wil@example.org"}, []byte(raw)); err != nil {
		t.Fatal(err)
	}
	msgs := f.Messages()
	if len(msgs) != 2 || msgs[0].From != "jelle@harbour.test" || len(msgs[0].Rcpt) != 2 || !strings.Contains(string(msgs[0].Data), "Hello Wil") {
		t.Errorf("delivered = %+v", msgs)
	}
}

func TestRefusedRecipientDeliversNothing(t *testing.T) {
	f := smtpfake.New(t, "jelle", "pw")
	f.RefuseRcpt["nobody@example.org"] = true
	s, err := Open(ctxT(t), account(f, mailsrc.SecurityNone), Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	err = s.Send(ctxT(t), "jelle@harbour.test", []string{"wil@example.org", "nobody@example.org"}, []byte(raw))
	var rej *mailsrc.RejectedError
	if !errors.As(err, &rej) || rej.Address != "nobody@example.org" || !errors.Is(err, mailsrc.ErrRejected) {
		t.Fatalf("err = %v, want a RejectedError naming nobody@example.org", err)
	}
	if n := len(f.Messages()); n != 0 {
		t.Errorf("%d messages were delivered although a recipient was refused", n)
	}
	// The session recovers: the next send works.
	if err := s.Send(ctxT(t), "jelle@harbour.test", []string{"wil@example.org"}, []byte(raw)); err != nil {
		t.Errorf("send after a refusal: %v", err)
	}
	if n := len(f.Messages()); n != 1 {
		t.Errorf("delivered = %d, want 1", n)
	}
}

func TestDataFailure(t *testing.T) {
	f := smtpfake.New(t, "jelle", "pw")
	f.FailData = true
	s, err := Open(ctxT(t), account(f, mailsrc.SecurityNone), Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	err = s.Send(ctxT(t), "jelle@harbour.test", []string{"wil@example.org"}, []byte(raw))
	var rej *mailsrc.RejectedError
	if !errors.As(err, &rej) || rej.Address != "" || !strings.Contains(rej.Detail, "554") {
		t.Errorf("err = %v, want a RejectedError for the data", err)
	}
	if len(f.Messages()) != 0 {
		t.Error("a message was recorded after DATA failed")
	}
}

func TestSendNeedsRecipients(t *testing.T) {
	f := smtpfake.New(t, "jelle", "pw")
	s, err := Open(ctxT(t), account(f, mailsrc.SecurityNone), Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Send(ctxT(t), "jelle@harbour.test", nil, []byte(raw)); !errors.Is(err, mailsrc.ErrRejected) {
		t.Errorf("no recipients: %v", err)
	}
}
