package review

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"math"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
)

type rotation struct{ fail bool }

func (r rotation) RotateHints(_ context.Context, newHint func() string) (int64, error) {
	if r.fail {
		return 0, errors.New("unavailable")
	}
	a, b := newHint(), newHint()
	if len(a) != 64 || len(b) != 64 || a == b {
		return 0, errors.New("invalid rotation")
	}
	return 201, nil
}
func TestReviewRejectsOverflowBeforeReadsAndReportsActualRotationCount(t *testing.T) {
	s := Service{Bootstrap: rotation{}}
	for _, q := range []Query{{Page: math.MaxInt64, Size: 2, Sort: "uid"}, {Page: 1, Size: 1, Sort: "roles"}} {
		r := s.Reviews(t.Context(), q, "ascend")
		if (r.Code != profile.InvalidPage && r.Code != profile.InvalidSort) || r.Count != 0 {
			t.Fatal(r)
		}
	}
	if r := s.Rotate(t.Context()); r.Code != profile.Rotated || r.Count != 201 {
		t.Fatal(r)
	}
	s.Bootstrap = rotation{fail: true}
	if r := s.Rotate(t.Context()); r.Code != profile.RotationFailed {
		t.Fatal(r)
	}
}

type legacyBootstrap func(func() string) (int64, error)

func (b legacyBootstrap) RotateHints(_ context.Context, f func() string) (int64, error) { return b(f) }
func TestLegacyRotateNeverReturnsAnEmptyHintOrSwallowsProviderPanic(t *testing.T) {
	fail := errors.New("injected generator failure")
	s := Service{Random: entropy.GenerateFunc(func(string, int) (string, error) { return "", fail })}
	s.Bootstrap = legacyBootstrap(func(next func() string) (int64, error) {
		_ = next()
		t.Fatal("failed generation returned to legacy provider")
		return 0, nil
	})
	n, err := s.rotateHints(t.Context())
	if n != 0 || !errors.Is(err, fail) {
		t.Fatal("generation error did not reach caller")
	}
	s.Bootstrap = legacyBootstrap(func(func() string) (int64, error) { panic("provider panic") })
	defer func() {
		if recover() != "provider panic" {
			t.Fatal("lost the original panic")
		}
	}()
	_, _ = s.rotateHints(t.Context())
}
