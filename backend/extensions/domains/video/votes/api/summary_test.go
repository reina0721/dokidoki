package api_test

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/ballot"
	"testing"
)

type countFunc func(context.Context, int64, int64, bool) (int64, bool, error)

func (f countFunc) Direction(ctx context.Context, video, uid int64, down bool) (int64, bool, error) {
	return f(ctx, video, uid, down)
}

type missingAccount struct{ err error }

func (a missingAccount) ViewerUID(context.Context, string) (int64, error) { return 0, a.err }

func TestFailedDirectionKeepsOtherTotalAndMissingViewerCanRead(t *testing.T) {
	failure := errors.New("upvote count failed")
	calls := 0
	counts := countFunc(func(_ context.Context, video, uid int64, down bool) (int64, bool, error) {
		calls++
		if video != 17 || uid != 0 {
			t.Fatalf("unexpected vote subject %d/%d", video, uid)
		}
		if down {
			return 6, false, nil
		}
		return 0, false, failure
	})
	s := ballot.Summary{Accounts: missingAccount{}, Counts: counts}
	got, err := s.Votes(t.Context(), 17, "unknown")
	if !errors.Is(err, failure) || got.Downvotes != 6 || got.Downvoted || got.Upvotes != 0 || calls != 2 {
		t.Fatalf("partial count %+v, %v, calls=%d", got, err, calls)
	}
	s.Accounts = missingAccount{failure}
	_, err = s.Votes(t.Context(), 17, "viewer")
	if !errors.Is(err, failure) || calls != 2 {
		t.Fatalf("account failure %v, calls=%d", err, calls)
	}
}
