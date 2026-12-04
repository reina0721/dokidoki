package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/members"
)

type changeResult struct {
	members.Store
	group *api.Group
	err   error
}

func (s changeResult) ChangeMembers(context.Context, string, string, []float64, bool) (*api.Group, error) {
	return s.group, s.err
}

func TestMemberReceiptsDistinguishCapacityMissingAndUnresolved(t *testing.T) {
	group := &api.Group{ID: json.RawMessage("9007199254740993"), Extra: map[string]json.RawMessage{"future": json.RawMessage("null")}}
	failure := errors.New("write unavailable")
	for _, test := range []struct {
		err  error
		want members.State
	}{
		{nil, members.Applied},
		{fmt.Errorf("consumer: %w", api.ErrMissing), members.GroupMissing},
		{api.ErrCapacity, members.GroupFull},
		{api.ErrMembers, members.InvalidMembers},
		{failure, members.WriteFailed},
	} {
		action := members.Actions{Store: changeResult{group: group, err: test.err}}
		got := action.Change(t.Context(), members.Add, "owner", members.Input{ID: "group", IDs: []float64{7}})
		if got.State != test.want {
			t.Fatalf("error %v gave state %v, want %v", test.err, got.State, test.want)
		}
		if test.err == nil && got.Group != group || test.err != nil && got.Group != nil {
			t.Fatalf("error %v returned receipt %+v", test.err, got.Group)
		}
		if got.State == members.WriteFailed && got.Err != failure {
			t.Fatalf("storage failure changed: %v", got.Err)
		}
	}
}
