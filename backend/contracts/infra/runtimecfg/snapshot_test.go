package runtimecfg_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

type racingSnapshot struct {
	stubReader
	fn func([]byte, int64)
}

func (r *racingSnapshot) SubscribeNamespace(string) runtimecfg.RawSnapshot { return r }

func (r *racingSnapshot) Raw() ([]byte, int64) {
	// A newer publication may finish while the initial Raw result is being read.
	if r.fn != nil {
		r.fn([]byte("2"), 2)
	}
	return []byte("1"), 1
}

func (r *racingSnapshot) WatchRaw(fn func([]byte, int64)) func() {
	r.fn = fn
	return func() { r.fn = nil }
}

func TestSnapshotRegistrationDoesNotLosePublication(t *testing.T) {
	r := &racingSnapshot{}
	s := runtimecfg.NewSnapshot(r, "demo", 0)
	if s.Get() != 2 || s.Version() != 2 {
		t.Fatalf("lost concurrent publication: value=%d version=%d", s.Get(), s.Version())
	}
}
