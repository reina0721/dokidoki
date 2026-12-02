package review

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/http"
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
	reply := (Commands{Store: repo, Audit: d}).Change(t.Context(), httpapi.GroupApprove, "admin", httpapi.FeedGroupInput{ID: "group"})
	if reply.Success || reply.Message != "管理员通过动态分组信息更新审核成功" || len(d.events) != 1 || d.events[0].Outcome != audit.Unconfirmed {
		t.Fatal("unknown storage disposition or historical wire changed")
	}
}
func TestBothAdministratorMutationsKeepHistoricalApprovalResult(t *testing.T) {
	s := &adminStore{}
	for _, tc := range []struct {
		action httpapi.FeedGroupAction
		want   string
	}{{httpapi.GroupApprove, "approve"}, {httpapi.GroupAdminDelete, "delete"}} {
		r := (Commands{Store: s}).Change(t.Context(), tc.action, "admin", httpapi.FeedGroupInput{ID: "group"})
		if r.Success || r.Message != "管理员通过动态分组信息更新审核成功" || s.action != tc.want {
			t.Fatal(r, s.action)
		}
	}
}
