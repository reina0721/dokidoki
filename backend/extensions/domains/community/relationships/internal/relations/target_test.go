package relations_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/relations"
)

type failedSubject struct {
	relations.Accounts
	err error
}

func (f failedSubject) ProfileAccount(context.Context, relations.Subject, string) (string, int64, error) {
	return "", 0, f.err
}

type missingSubject struct{ error }

func (missingSubject) AccountAbsent() bool { return true }

func TestTargetRecognizesIndependentAbsence(t *testing.T) {
	missing := missingSubject{errors.New("missing subject")}
	failure := errors.New("lookup failed")
	for _, tc := range []struct{ cause, want error }{
		{fmt.Errorf("subject: %w", missing), relations.ErrFollowTarget},
		{failure, failure},
		{context.Canceled, context.Canceled},
	} {
		feed := relations.Service{Accounts: failedSubject{err: tc.cause}}
		if _, err := feed.Target(t.Context(), 2); !errors.Is(err, tc.want) {
			t.Errorf("target for %v: got %v, want %v", tc.cause, err, tc.want)
		}
	}
}
