package primitives

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// The system binding must always hand session material and upload nonces a
// secure source, including when two independent releases start concurrently.
func TestSystemSourcesAcrossInstances(t *testing.T) {
	const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	var workers sync.WaitGroup
	var seen sync.Map
	for range 2 {
		gen, src, err := RegisterRandom()
		if err != nil || gen == nil || src == nil {
			t.Fatal("missing secure source")
		}
		workers.Go(func() {
			for range 128 {
				s, err := gen.Generate(alphabet, 24)
				if err != nil || len(s) != 24 || strings.Trim(s, alphabet) != "" {
					t.Error("identifier format changed")
					return
				}
				var nonce [16]byte
				if _, err := io.ReadFull(src, nonce[:]); err != nil {
					t.Error("secure nonce unavailable")
					return
				}
				for _, value := range []string{s, hex.EncodeToString(nonce[:])} {
					if _, collision := seen.LoadOrStore(value, struct{}{}); collision {
						t.Error("duplicate generated value")
						return
					}
				}
			}
		})
	}
	workers.Wait()
}
func TestRealClockAndCancelableWait(t *testing.T) {
	before := time.Now()
	source, waiter, err := RegisterClock()
	if err != nil || source == nil || waiter == nil {
		t.Fatal("missing clock")
	}
	if at := source.Now(); at.Before(before) || at.After(time.Now()) {
		t.Fatal("wall clock outside call window")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := waiter.Wait(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation lost")
	}
	if err := waiter.Wait(t.Context(), time.Microsecond); err != nil {
		t.Fatal(err)
	}
}
