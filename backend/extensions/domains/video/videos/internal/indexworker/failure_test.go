package indexworker

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"testing"
)

func TestFailureReasons(t *testing.T) {
	unknown := transaction.ErrCommitUnconfirmed
	for _, x := range []struct {
		err              error
		touched, expired bool
		want             string
	}{
		{unknown, true, false, "uncertain"}, {context.DeadlineExceeded, true, false, "timeout"}, {context.Canceled, false, false, "canceled"},
		{errors.New("redacted"), false, false, "database"}, {errors.New("redacted"), true, true, "timeout"}, {errors.New("redacted"), true, false, "upstream"},
	} {
		if got := failure(x.err, x.touched, x.expired); got != x.want {
			t.Error(got, x.want)
		}
	}
}
