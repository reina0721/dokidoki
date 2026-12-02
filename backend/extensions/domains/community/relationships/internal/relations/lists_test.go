package relations

import (
	"testing"
)

func TestInvalidPageAndTargetFailBeforeStorage(t *testing.T) {
	f := new(Feed)
	if r := f.Stats(t.Context(), 0); r.Success || r.Message != "获取关注统计失败：参数不合法" || r.FollowingCount != nil || r.FollowerCount != nil {
		t.Fatal(r)
	}
	for _, tc := range []struct {
		uid, page, size int64
		fans            bool
		message         string
	}{{1, 0, 100, false, "获取关注列表失败：参数不合法"}, {1, 1, 0, true, "获取粉丝列表失败：参数不合法"}, {-1, 1, 1, false, "获取关注列表失败：参数不合法"}} {
		r := f.List(t.Context(), "", "", tc.uid, tc.page, tc.size, tc.fans)
		if r.Success || r.Message != tc.message || r.TotalCount != nil || r.Result != nil {
			t.Fatal(r)
		}
	}
}
