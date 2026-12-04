package deployment

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"testing"
)

func TestSelectedInputRetainsOriginAndRejectsConflicts(t *testing.T) {
	const current = "VIDEO_SEARCH_READ_PASSWORD"
	const previous = "PREVIOUS_" + current
	const native = "ELASTICSEARCH_READ_PASSWORD"
	input := config.Values{previous: "read-secret"}
	values, fields, err := Read(input)
	if err != nil || values[native] != input[previous] || fields[native] != previous {
		t.Fatal("legacy value or diagnostic field was lost")
	}
	input[current] = "read-secret"
	values, fields, err = Read(input)
	if err != nil || values[native] != input[current] || fields[native] != current {
		t.Fatal("equivalent inputs did not prefer the current field")
	}
	input[previous] = "write-secret"
	_, _, err = Read(input)
	var field *config.FieldError
	if !errors.As(err, &field) || field.Field != current || err.Error() != (&config.FieldError{Field: current}).Error() {
		t.Fatal("conflict did not produce the redacted owner field")
	}
}
