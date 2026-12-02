package discussion

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type posting struct {
	calls                    []string
	uids                     map[string]int64
	author                   string
	blocked, reverse, hidden bool
	err                      error
}

func (p *posting) ProfileAccount(_ context.Context, s Subject, _ string) (string, int64, error) {
	p.calls = append(p.calls, "account:"+s.UUID)
	return s.UUID, p.uids[s.UUID], nil
}
func (p *posting) ValidSession(context.Context, Subject, string) (bool, error) {
	panic("posting must not repeat route session check")
}
func (p *posting) PostingAuthor(context.Context, float64) (string, error) {
	p.calls = append(p.calls, "video")
	return p.author, nil
}
func (p *posting) BlockRelations(_ context.Context, actor, target string, uid int64) (bool, bool, bool, error) {
	p.calls = append(p.calls, "blocks:"+actor+":"+target)
	return p.blocked, p.reverse, p.hidden, p.err
}
func TestPostingRequiresActorAndVideoAuthorBeforeReadingBothBlockDirections(t *testing.T) {
	f := &posting{uids: map[string]int64{"actor": 7, "author": 8}, author: "author", hidden: true}
	s := Service{Accounts: f, Videos: f, Blocking: f}
	id, msg := s.mayPost(t.Context(), 1.5, "unknown")
	if id != 0 || msg != "评论发送失败，获取发送者 UID 失败。" || !reflect.DeepEqual(f.calls, []string{"account:unknown"}) {
		t.Fatal(id, msg, f.calls)
	}
	f.calls = nil
	id, msg = s.mayPost(t.Context(), 1.5, "actor")
	if id != 7 || msg != "" || !reflect.DeepEqual(f.calls, []string{"account:actor", "video", "account:author", "blocks:actor:author"}) {
		t.Fatal(id, msg, f.calls)
	}
	f.blocked = true
	f.reverse = true
	_, msg = s.mayPost(t.Context(), 1.5, "actor")
	if msg != "评论发送失败，用户被其他用户屏蔽" {
		t.Fatal(msg)
	}
	f.reverse = false
	_, msg = s.mayPost(t.Context(), 1.5, "actor")
	if msg != "评论发送失败，用户已屏蔽上传者" {
		t.Fatal(msg)
	}
	f.err = errors.New("read")
	_, msg = s.mayPost(t.Context(), 1.5, "actor")
	if msg != "评论发送失败，检查视频是否被屏蔽失败" {
		t.Fatal(msg)
	}
	f.author = "absent"
	f.calls = nil
	_, msg = s.mayPost(t.Context(), 1.5, "actor")
	if msg != "评论发送失败，检查视频是否被屏蔽失败" || !reflect.DeepEqual(f.calls, []string{"account:actor", "video", "account:absent"}) {
		t.Fatal(msg, f.calls)
	}
}
