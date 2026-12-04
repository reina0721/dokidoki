package nativeidentity_test

import (
	"testing"

	history "github.com/reina0721/dokidoki/backend/extensions/domains/library/history/adapters/mongo"
)

func TestHistoryWriterRequiresTheSelectedTransactionBoundary(t *testing.T) {
	if _, err := history.BindWriter(history.WriteInputs{}); err == nil {
		t.Fatal("missing history transaction boundary accepted")
	}
}
