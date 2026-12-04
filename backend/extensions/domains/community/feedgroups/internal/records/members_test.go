package records

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
	"reflect"
	"testing"
)

type memberRow = struct {
	UID  int64
	UUID string
}
type memberLookup struct {
	rows  []memberRow
	calls int
}

func (m *memberLookup) UIDs(context.Context, []float64) ([]memberRow, error) {
	m.calls++
	return m.rows, nil
}

func TestMemberResolutionUsesOneBatchAndRestoresInputOrder(t *testing.T) {
	lookup := &memberLookup{rows: []memberRow{{2, "two"}, {1, "one"}}}
	s := Repository{Accounts: lookup}
	got, err := s.resolveMembers(t.Context(), []float64{1, 2, 1})
	if err != nil || !reflect.DeepEqual(got, []string{"one", "two"}) || lookup.calls != 1 {
		t.Fatal(got, err, lookup.calls)
	}
	lookup.rows = append(lookup.rows, memberRow{1, "collision"})
	if _, err := s.resolveMembers(t.Context(), []float64{1}); !errors.Is(err, api.ErrMembers) {
		t.Fatal(err)
	}
	got, err = s.resolveMembers(t.Context(), nil)
	if err != nil || got == nil || len(got) != 0 || lookup.calls != 2 {
		t.Fatal(got, err, lookup.calls)
	}
}
