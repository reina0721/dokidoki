package indexrepair

import (
	"errors"
	"testing"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestRepairClassifiesNativeErrorWithoutDroppingItsCause(t *testing.T) {
	for _, tc := range []struct {
		labels []string
		want   string
	}{
		{[]string{"UnknownTransactionCommitResult"}, "uncertain"},
		{[]string{"TransientTransactionError"}, "database"},
	} {
		cause := &mongo.CommandError{Code: 91, Labels: tc.labels}
		err := StorageFailure(cause)
		var classified interface{ IndexStorageFailure() string }
		if !errors.Is(err, cause) || !errors.As(err, &classified) || classified.IndexStorageFailure() != tc.want {
			t.Fatal("unexpected repair classification", tc.want)
		}
	}
}
