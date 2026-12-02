package httpapi

import (
	"github.com/reina0721/dokidoki/backend/tests/support/validationtest"
	"testing"
)

func TestDTOChecksOnlyFieldsUsedByTheGroupAction(t *testing.T) {
	vld := validationtest.Validator()
	g := FeedGroupInput{Name: "group", InitialIDs: []float64{3}, ID: "id", MemberIDs: []float64{0.5}}
	if !g.Valid(GroupCreate, vld) || !g.Valid(GroupEdit, vld) || g.Valid(GroupAdd, vld) || g.Valid(GroupRemove, vld) {
		t.Fatal("inactive fields changed the result")
	}
}
