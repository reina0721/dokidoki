package submission_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"github.com/reina0721/dokidoki/backend/tests/support/validationtest"
)

func TestDTOZeroValuesAndActiveFields(t *testing.T) {
	submission := publication.Service{Validation: validationtest.Validator()}
	input := publication.Input{
		Title: "t", Parts: []publication.Part{{ID: new(0.0), Title: "part", Link: "url"}},
		Image: "img", Duration: new(-1.0), Category: "music", Copyright: "original",
		PushToFeed: new(false), EnsureOriginal: new(false),
	}
	if !submission.PrepareVideoUpload(&input) {
		t.Fatal("zero part ID and explicit false flags must be accepted")
	}
	input.Parts[0].ID = nil
	if submission.PrepareVideoUpload(&input) {
		t.Fatal("missing part ID accepted")
	}
	input.Parts[0].ID = new(0.0)
	input.EnsureOriginal = nil
	if submission.PrepareVideoUpload(&input) {
		t.Fatal("missing original-content declaration accepted")
	}
}
