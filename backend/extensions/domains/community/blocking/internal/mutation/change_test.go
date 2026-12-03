package mutation_test

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/mutation"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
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
		ctx := transport.BeginRequest(t.Context(), operation.Info{})
		r := wire.RenderChange(ctx, (mutation.Actions{Store: w}).Write(ctx, "owner", "token", rules.BlockUser, false, wire.BlockWriteInput{BlockUID: &uid}))
		if result, _ := transport.RequestResult(ctx); result != transport.BusinessFailure {
			t.Fatal("missing owner rejection")
		}
		if r.Success || r.UnsafeRegex != nil || r.Message != "屏蔽用户失败，"+tc.want || w.seen.TargetUID != uid || w.seen.MaxBeforeInsert != 500 {
			t.Fatalf("result %+v, mutation %+v", r, w.seen)
		}
	}
}

type opaqueFailure struct{}

func (opaqueFailure) Error() string { panic("secret cause") }
func (opaqueFailure) Is(error) bool { panic("foreign matcher") }
func (opaqueFailure) As(any) bool   { panic("foreign matcher") }

func TestUnknownBlockFailurePreservesOnlyOwnerMessage(t *testing.T) {
	for _, tc := range []struct {
		err    error
		result transport.Result
	}{{opaqueFailure{}, transport.DependencyFailure}, {context.Canceled, transport.Canceled}} {
		ctx := transport.BeginRequest(t.Context(), operation.Info{})
		uid := 2.0
		reply := wire.RenderChange(ctx, (mutation.Actions{Store: &failingWriter{err: tc.err}}).Write(ctx, "owner", "token", rules.BlockUser, false, wire.BlockWriteInput{BlockUID: &uid}))
		result, _ := transport.RequestResult(ctx)
		if reply.Success || reply.Message != "屏蔽用户失败，查询数据失败" || result != tc.result {
			t.Fatal("unsafe or unclassified failure")
		}
	}
}
