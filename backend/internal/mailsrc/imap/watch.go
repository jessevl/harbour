// @file watch.go
// @description Watch: IDLE on a connection of its own, calling back when the folder's message count or flags change. imapclient re-issues IDLE every 28 minutes itself, inside the usual 30-minute server limit.
// Used by: imap.go (Source), internal/mail's workers.
package imap

import (
	"context"
	"fmt"

	goimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"harbour/internal/mailsrc"
)

// Watch blocks until ctx ends or the connection drops (then it returns the error), calling changed on every change.
// It returns mailsrc.ErrNoWatch when the server has no IDLE.
func (s *Source) Watch(ctx context.Context, f mailsrc.Folder, changed func()) error {
	poke := func() {
		select {
		case <-ctx.Done():
		default:
			changed()
		}
	}
	handler := &imapclient.UnilateralDataHandler{
		Mailbox: func(d *imapclient.UnilateralDataMailbox) {
			if d.NumMessages != nil {
				poke()
			}
		},
		Expunge: func(uint32) { poke() },
		Fetch:   func(m *imapclient.FetchMessageData) { _, _ = m.Collect(); poke() },
	}
	c, err := connect(ctx, s.acc, s.opts, handler)
	if err != nil {
		return err
	}
	defer c.Close()
	if !c.Caps().Has(goimap.CapIdle) && !c.Caps().Has(goimap.CapIMAP4rev2) {
		return mailsrc.ErrNoWatch
	}
	if _, err := c.Select(f.Path, &goimap.SelectOptions{ReadOnly: true}).Wait(); err != nil {
		return wrap(ctx, "select "+f.Path, err)
	}
	idle, err := c.Idle()
	if err != nil {
		return wrap(ctx, "idle", err)
	}
	select {
	case <-ctx.Done():
		_ = idle.Close()
		_ = c.Logout().Wait()
		return nil
	case <-c.Closed():
		_ = idle.Close()
		return fmt.Errorf("%w: the connection closed while waiting", mailsrc.ErrConnect)
	}
}
