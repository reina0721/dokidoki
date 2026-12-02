package history

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type subject struct {
	uid int64
	err error
}

func (s subject) ProfileAccount(context.Context, Subject, string) (string, int64, error) {
	return "viewer", s.uid, s.err
}
func (s subject) ValidSession(context.Context, Subject, string) (bool, error) {
	return s.err == nil, s.err
}

type validator bool

func (v validator) ValidDTO(any, ...string) bool { return bool(v) }
func TestMergeRejectsInvalidOwnerAndUnresolvableUID(t *testing.T) {
	for _, v := range []struct {
		valid         bool
		cookie, token string
		account       subject
		message       string
	}{
		{false, "other", "", subject{}, "更新或创建用户浏览历史时出错，参数不合法"}, {true, "other", "", subject{}, "更新或创建用户浏览历史时出错，更新历史记录的目标用户与当前登录用户不一致，不允许更新其他用户的历史记录！"},
		{true, "viewer", "", subject{}, "更新或创建用户浏览历史时出错，用户校验失败"}, {true, "viewer", "signed", subject{err: errors.New("unavailable")}, "更新或创建用户浏览历史时出错，用户校验失败"}, {true, "viewer", "signed", subject{}, "更新或创建用户浏览历史时出错，UID 不存在"},
	} {
		s := Service{Validation: validator(v.valid), Accounts: v.account}
		got := s.Merge(t.Context(), v.cookie, v.token, HistoryEntry{UUID: "viewer", Category: "video", ID: "7"})
		if got.Success || got.Result != nil || got.Message != v.message {
			t.Fatal(got)
		}
	}
}
func TestTitleLimitPrecedesSession(t *testing.T) {
	s := Service{Accounts: subject{err: errors.New("invalid")}}
	if got := s.History(t.Context(), 7, "", strings.Repeat("🌟", 100)); got.Message != "获取用户浏览历史时出错，用户校验失败" {
		t.Fatal(got)
	}
	if got := s.History(t.Context(), 7, "", strings.Repeat("🌟", 100)+"x"); got.Message != "获取用户浏览历史时出错，请求参数不合法" {
		t.Fatal(got)
	}
}
