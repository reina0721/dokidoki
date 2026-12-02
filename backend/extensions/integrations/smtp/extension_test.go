package smtp

import (
	"testing"
)

var _ func(Settings) (*Sender, error) = Register

func TestRegisteredMailerIsInstanceLocal(t *testing.T) {
	a, err := Register(Settings{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := Register(Settings{})
	if err != nil || a == b {
		t.Fatal("shared mailer")
	}
	if err := a.SendVerification(t.Context(), "to@example.test", "subject", "html"); err == nil {
		t.Fatal("no SMTP settings")
	}
}
