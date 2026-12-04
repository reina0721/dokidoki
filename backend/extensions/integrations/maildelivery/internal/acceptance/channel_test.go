package acceptance

import (
	"context"
	"errors"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/mail"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	smtp "github.com/reina0721/dokidoki/backend/extensions/integrations/maildelivery"
)

type mailGate struct {
	deny    error
	starts  int
	failed  []bool
	budget  time.Duration
	expired bool
}

func (g *mailGate) Open(d dependency.Descriptor, _ dependency.Policy) (dependency.Gate, error) {
	if d.Purpose != "mail.deliver" {
		panic("unexpected dependency channel")
	}
	return g, nil
}

func (g *mailGate) Begin(ctx context.Context) (context.Context, func(bool), error) {
	g.starts++
	if g.deny != nil {
		return nil, nil, g.deny
	}
	if g.budget == 0 {
		return ctx, func(failed bool) { g.failed = append(g.failed, failed) }, nil
	}
	work, cancel := context.WithTimeout(ctx, g.budget)
	return work, func(failed bool) {
		g.expired = errors.Is(work.Err(), context.DeadlineExceeded)
		g.failed = append(g.failed, failed)
		cancel()
	}, nil
}

func TestUnavailableSMTPIsRejectedBeforeTransport(t *testing.T) {
	g := &mailGate{deny: errors.New("admission denied")}
	disabled, err := smtp.BindChannels(smtp.Inputs{Settings: smtp.Settings{}, Gates: g})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := disabled.Deliver(t.Context(), port.RenderedMessage{Recipient: "to@example.test", Subject: "subject", HTML: "body"}); err == nil || g.starts != 0 {
		t.Fatal("missing credentials consumed admission")
	}
	sender, err := smtp.BindChannels(smtp.Inputs{Settings: smtp.Settings{Host: "127.0.0.1", Port: "1", Username: "test", Password: "synthetic", From: "from@example.test"}, Gates: g})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sender.Deliver(t.Context(), port.RenderedMessage{Recipient: "to@example.test", Subject: "subject", HTML: "body"}); !errors.Is(err, g.deny) || g.starts != 1 || len(g.failed) != 0 {
		t.Fatal("admission rejection was lost")
	}
}
