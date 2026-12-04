package mailreceipt

import (
	"context"
	"errors"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/mail"
)

type Message struct{ Recipient, Subject, HTML string }
type Mailer struct{}

var Sent = make(chan Message, 2)

func Register() (Mailer, error) { return Mailer{}, nil }

func (Mailer) Deliver(_ context.Context, v port.RenderedMessage) (port.DeliveryOutcome, error) {
	select {
	case Sent <- Message{v.Recipient, v.Subject, v.HTML}:
		return "accepted", nil
	default:
		return "rejected", errors.New("duplicate mail")
	}
}
