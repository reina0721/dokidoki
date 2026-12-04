package maildelivery

import (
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
	if _, err := a.Deliver(t.Context(), Message{"to@example.test", "subject", "html"}); err == nil {
		t.Fatal("no SMTP settings")
	}
}
