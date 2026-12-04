package indexworker

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"testing"
)

func TestFailureReasonsPrioritizeUnconfirmedCommits(t *testing.T) {
	for _, v := range []struct {
		err              error
		touched, expired bool
		want             string
	}{{errors.Join(transaction.ErrCommitUnknown, context.DeadlineExceeded), true, true, "uncertain"}, {context.DeadlineExceeded, true, false, "timeout"}, {context.Canceled, false, false, "canceled"}, {errors.New("database"), false, false, "database"}, {errors.New("upstream"), true, false, "upstream"}} {
		if got := Failure(v.err, v.touched, v.expired); got != v.want {
			t.Fatal(got, v.want)
		}
	}
}
