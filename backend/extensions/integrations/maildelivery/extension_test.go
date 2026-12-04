package maildelivery

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/mail"
	"testing"
)

func TestRegisteredMailerIsInstanceLocal(t *testing.T) {
	a, err := BindChannels(Inputs{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := BindChannels(Inputs{})
	if err != nil || a == b {
		t.Fatal("shared mailer")
	}
	if _, err := a.Deliver(t.Context(), port.RenderedMessage{Recipient: "to@example.test", Subject: "subject", HTML: "html"}); err == nil {
		t.Fatal("no SMTP settings")
	}
}
