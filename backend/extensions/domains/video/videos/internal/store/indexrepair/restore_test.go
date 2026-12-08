package indexrepair

import (
	"errors"
	"fmt"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
)

func TestRepairClassifiesNativeErrorWithoutDroppingItsCause(t *testing.T) {
	for _, tc := range []struct {
		cause error
		want  string
	}{
		{fmt.Errorf("commit outcome lost: %w", transaction.ErrCommitUnconfirmed), "uncertain"},
		{fmt.Errorf("backend busy: %w", datastore.ErrUnavailable), "database"},
	} {
		err := StorageFailure(tc.cause)
		var classified interface{ IndexStorageFailure() string }
		if !errors.Is(err, tc.cause) || !errors.As(err, &classified) || classified.IndexStorageFailure() != tc.want {
			t.Fatal("unexpected repair classification", tc.want)
		}
	}
}
