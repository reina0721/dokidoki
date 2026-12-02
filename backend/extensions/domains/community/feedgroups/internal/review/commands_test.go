package review

import (
	"context"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/http"
	"testing"
)

type adminStore struct {
	Store
	action string
}

func (s *adminStore) Approve(context.Context, string) error     { s.action = "approve"; return nil }
func (s *adminStore) AdminDelete(context.Context, string) error { s.action = "delete"; return nil }
func TestBothAdministratorMutationsKeepHistoricalApprovalResult(t *testing.T) {
	s := &adminStore{}
	for _, tc := range []struct {
		action httpapi.FeedGroupAction
		want   string
	}{{httpapi.GroupApprove, "approve"}, {httpapi.GroupAdminDelete, "delete"}} {
		r := (Commands{s}).Change(t.Context(), tc.action, "admin", httpapi.FeedGroupInput{ID: "group"})
		if r.Success || r.Message != "管理员通过动态分组信息更新审核成功" || s.action != tc.want {
			t.Fatal(r, s.action)
		}
	}
}
