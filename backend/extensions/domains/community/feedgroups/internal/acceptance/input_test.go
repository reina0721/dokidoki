package acceptance_test

import (
	wire "github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/http"
	"github.com/reina0721/dokidoki/backend/tests/support/validationtest"
	"testing"
)

func TestDTOChecksOnlyFieldsUsedByTheGroupAction(t *testing.T) {
	vld := validationtest.Validator()
	g := wire.FeedGroupInput{Name: "group", InitialIDs: []float64{3}, ID: "id", MemberIDs: []float64{0.5}}
	if !g.Valid(wire.GroupCreate, vld) || !g.Valid(wire.GroupEdit, vld) || g.Valid(wire.GroupAdd, vld) || g.Valid(wire.GroupRemove, vld) {
		t.Fatal("inactive fields changed the result")
	}
}
