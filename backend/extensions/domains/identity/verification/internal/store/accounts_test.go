package store

import (
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func TestCASRequiresSingleAffectedAccount(t *testing.T) {
	if Matched(datastore.UpdateResult{Matched: 1}, nil) != nil || Matched(datastore.UpdateResult{}, nil) == nil {
		t.Fatal("incorrect single-document condition")
	}
	expected := errors.New("database failure")
	if err := Matched(datastore.UpdateResult{}, expected); err != expected {
		t.Fatal(err)
	}
}
