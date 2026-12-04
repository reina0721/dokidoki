package ledger

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
)

func fact(n int) audit.Fact {
	return audit.Fact{ID: fmt.Sprintf("%032x", n), CorrelationID: strings.Repeat("a", 32), Action: "secrets.read", Actor: audit.UUID("owner").String(), Outcome: "succeeded", OccurredAt: time.Now().UTC().Truncate(time.Millisecond)}
}

type unavailable struct{}

func (unavailable) Append(context.Context, audit.Fact) error {
	return errors.New("synthetic secret error")
}
func local(t *testing.T, cfg Settings, where destination, log *slog.Logger) *Store {
	t.Helper()
	j, err := openJournal(cfg, fixtureID("fixture"))
	if err != nil {
		t.Fatal(err)
	}
	s := New(cfg, log, nil, publicView)
	s.primary = where
	s.journal = j
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	startWriter(t, s)
	return s
}

func startWriter(t *testing.T, s *Store) {
	t.Helper()
	worker, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); _ = s.RunJournal(worker) }()
	t.Cleanup(func() { stop(); <-done })
}

func publicView(context.Context) (transaction.View, error) { return transaction.Public, nil }
func fixtureID(name string) audit.DestinationIdentity {
	return audit.DestinationIdentity{Logical: name, Physical: "store." + name, Legacy: name}
}
