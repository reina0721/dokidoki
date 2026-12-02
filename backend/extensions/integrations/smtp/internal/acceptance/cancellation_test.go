package acceptance

import (
	"context"
	"net"
	"testing"
	"time"

	smtpconfig "github.com/reina0721/dokidoki/backend/extensions/integrations/smtp/internal"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/smtp/internal/delivery"
)

func TestVerificationCancellationDuringGreeting(t *testing.T) {
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	listener.SetDeadline(time.Now().Add(3 * time.Second))
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	mailer := delivery.New(smtpconfig.SMTP{Host: host, Port: port, Username: "test", Password: "test", From: "a@example.test"})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- mailer.SendVerification(ctx, "b@example.test", "Verification", "code")
	}()
	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected SMTP cancellation")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("SMTP session did not stop after cancellation")
	}
}
