package deployment

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"testing"
)

func TestSelectedInputRetainsOriginAndRejectsConflicts(t *testing.T) {
	const current = "MAINTENANCE_REPAIR"
	const previous = "PREVIOUS_" + current
	const native = "MONGO_MAINTENANCE_REPAIR"
	input := config.Values{previous: "comments.floor"}
	values, fields, err := Read(input)
	if err != nil || values[native] != input[previous] || fields[native] != previous {
		t.Fatal("legacy value or diagnostic field was lost")
	}
	input[current] = "comments.floor"
	values, fields, err = Read(input)
	if err != nil || values[native] != input[current] || fields[native] != current {
		t.Fatal("equivalent inputs did not prefer the current field")
	}
	input[previous] = "videos.id"
	_, _, err = Read(input)
	var field *config.FieldError
	if !errors.As(err, &field) || field.Field != current || err.Error() != (&config.FieldError{Field: current}).Error() {
		t.Fatal("conflict did not produce the redacted owner field")
	}
}
