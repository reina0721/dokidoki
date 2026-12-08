package challenge

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type failedTransactions struct {
	err   error
	calls int
}

func (f *failedTransactions) Within(context.Context, func(context.Context) error) error {
	f.calls++
	return f.err
}

type failedExtraction struct{}

func (*failedExtraction) Error() string { panic("formatted private error") }
func (*failedExtraction) As(any) bool   { panic("provider extraction failed") }

func TestReserveEmailOnlyRetriesDriverDuplicateKeys(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.verification", store.Schema())
	for _, tc := range []struct {
		name  string
		err   error
		calls int
	}{
		{"wrapped_duplicate", errors.Join(datastore.ErrDuplicateKey), 4},
		{"store_unavailable", errors.Join(datastore.ErrUnavailable), 1},
		{"unprintable", &failedExtraction{}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &failedTransactions{err: tc.err}
			service := &Challenges{Store: ds, Tx: tx}
			restore, err := service.ReserveEmail(t.Context(), store.EmailReservationInput{Owner: "sample"}, time.Now, nil)
			if restore != nil || err == nil || tx.calls != tc.calls {
				t.Fatal("wrong retry disposition", tx.calls)
			}
			if tc.calls == 1 && err != tc.err {
				t.Fatal("replaced the transaction provider error")
			}
		})
	}
}

type waitFunc func(context.Context, time.Duration) error

func (f waitFunc) Wait(ctx context.Context, d time.Duration) error { return f(ctx, d) }

func TestDuplicateReservationWaitUsesCallingDeadline(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.verification", store.Schema())
	tx := &failedTransactions{err: datastore.ErrDuplicateKey}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	s := Challenges{Store: ds, Tx: tx, Waiter: waitFunc(func(c context.Context, d time.Duration) error {
		calls++
		if c != ctx || d != time.Millisecond {
			t.Fatal("wrong wait boundary")
		}
		cancel()
		return c.Err()
	})}
	restore, err := s.ReserveEmail(ctx, store.EmailReservationInput{Owner: "sample"}, time.Now, nil)
	if restore != nil || !errors.Is(err, context.Canceled) || tx.calls != 1 || calls != 1 {
		t.Fatal("canceled retry reached another transaction")
	}
}
