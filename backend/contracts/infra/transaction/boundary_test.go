package transaction_test

import (
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
)

func TestPrivateScopeRetainsItsStorageOwner(t *testing.T) {
	var first, second transaction.Owner
	plain := t.Context()
	if view, err := first.View(plain); view != transaction.Public || err != nil {
		t.Fatal(view, err)
	}
	causal, end, err := first.Enter(plain, transaction.Private)
	if err != nil {
		t.Fatal(err)
	}
	if view, err := first.View(causal); view != transaction.Private || err != nil {
		t.Fatal(view, err)
	}
	if _, _, err := second.Enter(causal, transaction.Active); !errors.Is(err, transaction.ErrForeignOwner) {
		t.Fatal(err)
	}
	tx, finish, err := first.Enter(causal, transaction.Active)
	if err != nil {
		t.Fatal(err)
	}
	defer finish()
	if view, err := first.View(tx); view != transaction.Active || err != nil {
		t.Fatal(view, err)
	}
	if _, _, err := first.Enter(tx, transaction.Active); !errors.Is(err, transaction.ErrAlreadyJoined) {
		t.Fatal(err)
	}
	end()
	if _, err := first.View(tx); !errors.Is(err, transaction.ErrScopeEnded) {
		t.Fatal(err)
	}
}
