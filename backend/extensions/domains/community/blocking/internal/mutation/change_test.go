package mutation

import (
	"context"
	"testing"

	wire "github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
)

type failingWriter struct {
	err  error
	seen rules.BlockMutation
}

func (w *failingWriter) Write(_ context.Context, _ string, _ string, m rules.BlockMutation) error {
	w.seen = m
	return w.err
}
func TestUserMutationReportsQuotaAndCredentialFailures(t *testing.T) {
	uid := 2.0
	for _, tc := range []struct {
		err  error
		want string
	}{{rules.ErrBlockSession, "用户 Token 不合法"}, {rules.ErrBlockUserMissing, "用户不存在"}, {rules.ErrBlockSelf, "不能屏蔽自己"}, {rules.ErrBlockQuota, "屏蔽列表已达上限"}, {rules.ErrBlockExists, "该用户已经被你屏蔽"}} {
		w := &failingWriter{err: tc.err}
		r := (Actions{Store: w}).Write(t.Context(), "owner", "token", rules.BlockUser, false, wire.BlockWriteInput{BlockUID: &uid})
		if r.Success || r.UnsafeRegex != nil || r.Message != "屏蔽用户失败，"+tc.want || w.seen.TargetUID != uid || w.seen.MaxBeforeInsert != 500 {
			t.Fatalf("result %+v, mutation %+v", r, w.seen)
		}
	}
}
