package httpapi

import (
	"slices"
	"testing"
)

type selectedFields struct{ fields []string }

func (s *selectedFields) ValidDTO(_ any, fields ...string) bool {
	s.fields = fields
	return !slices.Contains(fields, "MemberIDs")
}
func TestDTOChecksOnlyFieldsUsedByTheGroupAction(t *testing.T) {
	v := new(selectedFields)
	g := FeedGroupInput{Name: "group", InitialIDs: []float64{3}, ID: "id", MemberIDs: []float64{0.5}}
	if !g.Valid(GroupCreate, v) || !slices.Equal(v.fields, []string{"Name", "InitialIDs"}) || !g.Valid(GroupEdit, v) {
		t.Fatal("create/edit validated inactive input")
	}
	for _, action := range []FeedGroupAction{GroupAdd, GroupRemove} {
		if g.Valid(action, v) || !slices.Equal(v.fields, []string{"ID", "MemberIDs"}) {
			t.Fatal("membership fields", v.fields)
		}
	}
}
