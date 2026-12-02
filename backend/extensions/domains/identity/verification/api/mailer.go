package api

import "context"

// Mailer delivers the rendered verification message once, after its reservation
// commits. A nil result confirms acceptance by the delivery service.
type Mailer interface {
	SendVerification(ctx context.Context, recipient, subject, html string) error
}
