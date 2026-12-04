package mailreceipt

import (
	"context"
	"errors"
)

type Message struct{ Recipient, Subject, HTML string }
type Mailer struct{}

var Sent = make(chan Message, 2)

func Register() (Mailer, error) { return Mailer{}, nil }

func (Mailer) SendVerificationResult(_ context.Context, to, subject, html string) (string, error) {
	select {
	case Sent <- Message{to, subject, html}:
		return "accepted", nil
	default:
		return "rejected", errors.New("duplicate mail")
	}
}
