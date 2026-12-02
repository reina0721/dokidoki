package review

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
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
		if r.Success || r.TotalCount == nil || *r.TotalCount != 0 {
			t.Fatal(r)
		}
	}
	if r := s.Rotate(t.Context()); !r.Success || !strings.Contains(r.Message, "201") {
		t.Fatal(r)
	}
	s.Bootstrap = rotation{fail: true}
	if r := s.Rotate(t.Context()); r.Success || strings.Contains(r.Message, "unavailable") {
		t.Fatal(r)
	}
}
