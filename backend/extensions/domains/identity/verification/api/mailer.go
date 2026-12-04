package api

import "context"

// Email is the completed subject and HTML returned by the verification template capability.
type Email struct{ Subject, HTML string }

// Mailer delivers the rendered verification message once, after its reservation
// commits. A nil result confirms acceptance by the delivery service.
type Mailer interface {
	SendVerification(ctx context.Context, recipient, subject, html string) error
}

// ClassifiedMailer reports the transport stage confirmed by the sender.
type ClassifiedMailer interface {
	SendVerificationResult(context.Context, string, string, string) (string, error)
}
