// @file dial.go
// @description DialError: maps a failed dial through netguard to the mailsrc errors, so a refused private address tells the admin how to allow it.
// Used by: internal/mailsrc/imap, internal/mailsrc/smtp.
package mailsrc

import (
	"context"
	"errors"
	"fmt"
	"net"

	"harbour/internal/netguard"
)

// DialError maps a failed dial to ErrConnect or ErrTimeout, keeping the detail.
func DialError(err error) error {
	switch {
	case errors.Is(err, netguard.ErrBlocked):
		return fmt.Errorf("%w: Harbour only reaches public addresses; an admin can allow a server on the local network (%v)", ErrConnect, err)
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("%w: %v", ErrTimeout, err)
	default:
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return fmt.Errorf("%w: %v", ErrTimeout, err)
		}
		return fmt.Errorf("%w: %v", ErrConnect, err)
	}
}
