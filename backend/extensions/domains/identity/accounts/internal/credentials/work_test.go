package credentials

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"golang.org/x/crypto/bcrypt"
)

type passwordSamples struct {
	telemetry.Observer
	mu            sync.Mutex
	peak, current int64
	results       map[string]int
}

func (s *passwordSamples) Active(_ context.Context, signal string, n int64) {
	if signal != "credential.password" {
		panic("unexpected signal")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current += n
	s.peak = max(s.peak, s.current)
}
func (s *passwordSamples) Record(_ context.Context, m telemetry.Sample) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.results[m.Operation+"/"+m.Outcome]++
}
func TestPasswordCostsAndLegacyHashesSurviveRollback(t *testing.T) {
	ctx := t.Context()
	defaults, err := NewPasswords(PasswordSettings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := NewPasswords(PasswordSettings{Cost: 9}, nil)
	if err != nil {
		t.Fatal(err)
	}
	prefix := strings.Repeat("p", 71) + "界"
	for _, tc := range []struct {
		engine *Passwords
		cost   int
	}{{nil, 8}, {changed, 9}, {defaults, 8}} {
		hash, err := tc.engine.Hash(ctx, prefix+"tail")
		if err != nil {
			t.Fatal(err)
		}
		cost, err := bcrypt.Cost([]byte(hash))
		if err != nil || cost != tc.cost {
			t.Fatal("unexpected new cost", cost)
		}
		for _, view := range []*Passwords{defaults, changed, nil} {
			if err := view.Compare(ctx, hash, prefix+"different tail"); err != nil {
				t.Fatal("72-byte legacy prefix or cost compatibility")
			}
			if err := view.Compare(ctx, hash, "different prefix"); err != bcrypt.ErrMismatchedHashAndPassword {
				t.Fatal("mismatch changed")
			}
		}
	}
}

func TestPasswordBudgetRetainsSlotUntilSynchronousWorkEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	samples := &passwordSamples{results: map[string]int{}}
	p, err := NewPasswords(PasswordSettings{MaxInFlight: 1, Cost: 4}, samples)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := NewPasswords(PasswordSettings{MaxInFlight: 1, Cost: 4}, nil)
	entered, finish := make(chan struct{}), make(chan struct{})
	worker := make(chan error, 1)
	go func() { worker <- p.work(ctx, "compare", func() error { close(entered); <-finish; return nil }) }()
	<-entered
	cancel()
	before := 0
	for range 12 {
		if _, err := p.Hash(t.Context(), "input"); !errors.Is(err, errBusy) {
			t.Fatal("active round released a permit early")
		}
		before++
	}
	if _, err := other.Hash(t.Context(), "input"); err != nil {
		t.Fatal("other instance inherited pressure")
	}
	close(finish)
	if err := <-worker; err != context.Canceled {
		t.Fatal("canceled proof was usable")
	}
	if _, err := p.Hash(ctx, "input"); err != context.Canceled {
		t.Fatal("canceled work started")
	}
	if _, err := p.Hash(t.Context(), "input"); err != nil {
		t.Fatal("capacity leaked after exit")
	}
	if samples.current != 0 || samples.peak != 1 || samples.results["hash/busy"] != before || samples.results["compare/canceled"] != 1 || samples.results["hash/canceled"] != 1 || samples.results["hash/ok"] != 1 {
		t.Fatal("incorrect admission telemetry", samples.results)
	}
}
