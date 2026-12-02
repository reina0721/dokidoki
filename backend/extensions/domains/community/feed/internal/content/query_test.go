package content

import (
	"context"
	"testing"
)

type sessionCheck struct{ calls int }

func (s *sessionCheck) ValidSession(context.Context, Subject, string) (bool, error) {
	s.calls++
	return false, nil
}

func TestPageValidationAndInvalidSessionPrecedeAuthorReads(t *testing.T) {
	session := &sessionCheck{}
	query := &Feed{Identity: session}
	ctx := t.Context()
	got := query.Content(ctx, "viewer", "session", "", -1, 10)
	if got.Success || got.Message != "获取动态内容失败，参数不合法" || session.calls != 0 {
		t.Fatal(got, session.calls)
	}
	got = query.Content(ctx, "viewer", "session", "", 1, 10)
	if got.Success || got.Message != "获取动态内容失败，非法用户" || session.calls != 1 || got.IsLonely != false {
		t.Fatal(got, session.calls)
	}
}
