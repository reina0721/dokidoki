package session

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestMongoTransactionErrorKindsPreserveNativeCauses(t *testing.T) {
	commit := &mongo.CommandError{Code: 112, Labels: []string{"UnknownTransactionCommitResult", "TransientTransactionError"}, Message: "private fixture"}
	duplicate := &mongo.CommandError{Code: 11000, Message: "private fixture"}
	conflict := &mongo.CommandError{Code: 112, Message: "private fixture"}
	retry := &mongo.CommandError{Code: 251, Labels: []string{"TransientTransactionError"}, Message: "private fixture"}
	missing := fmt.Errorf("private fixture: %w", mongo.ErrNoDocuments)
	for _, tc := range []struct {
		label       string
		cause, want error
	}{
		{"unknown before cancellation", errors.Join(context.Canceled, commit), transaction.ErrCommitUnknown},
		{"duplicate", duplicate, transaction.ErrUnique},
		{"write conflict", conflict, transaction.ErrConflict},
		{"transient transaction", retry, transaction.ErrConflict},
		{"missing", missing, transaction.ErrNotFound},
	} {
		t.Run(tc.label, func(t *testing.T) {
			err := classify(tc.cause)
			if !errors.Is(err, tc.cause) || !errors.Is(err, tc.want) || strings.Contains(err.Error(), "private fixture") {
				t.Fatal("lost cause, wrong kind or leaked driver diagnostic", err)
			}
			if tc.want == transaction.ErrCommitUnknown {
				var native *mongo.CommandError
				if !errors.As(err, &native) || native != commit || !errors.Is(err, context.Canceled) || errors.Is(err, transaction.ErrConflict) {
					t.Fatal("commit uncertainty was lost", err)
				}
			}
		})
	}
	if classify(context.Canceled) != context.Canceled || classify(nil) != nil {
		t.Fatal("ordinary cancellation was reclassified")
	}
}
