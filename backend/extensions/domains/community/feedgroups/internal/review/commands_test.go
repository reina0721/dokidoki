package review

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"testing"
)

type adminStore struct {
	Store
	action         string
	unacknowledged bool
}

func (s *adminStore) Approve(context.Context, string) (bool, bool, error) {
	s.action = "approve"
	return !s.unacknowledged, !s.unacknowledged, nil
}
func (s *adminStore) AdminDelete(context.Context, string) (bool, bool, error) {
	s.action = "delete"
	return !s.unacknowledged, !s.unacknowledged, nil
}

type groupDecision struct{ events []audit.Event }

func (d *groupDecision) Record(_ context.Context, e audit.Event) error {
	d.events = append(d.events, e)
	return nil
}

func TestUnacknowledgedGroupWriteDoesNotClaimAChange(t *testing.T) {
	d := new(groupDecision)
	repo := &adminStore{unacknowledged: true}
	reply := (Commands{Store: repo, Audit: d}).Change(t.Context(), Approve, "admin", Input{ID: "group"})
	if reply.State != Reviewed || reply.Acknowledged || reply.Changed || len(d.events) != 1 || d.events[0].Outcome != audit.Unconfirmed {
		t.Fatal("unknown storage disposition or historical wire changed")
	}
}
func TestBothAdministratorMutationsKeepHistoricalApprovalResult(t *testing.T) {
	s := &adminStore{}
	for _, tc := range []struct {
		action Action
		want   string
	}{{Approve, "approve"}, {AdminDelete, "delete"}} {
		r := (Commands{Store: s}).Change(t.Context(), tc.action, "admin", Input{ID: "group"})
		if r.State != Reviewed || !r.Acknowledged || !r.Changed || s.action != tc.want {
			t.Fatal(r, s.action)
		}
	}
}
