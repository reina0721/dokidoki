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
	id, state := s.mayPost(t.Context(), 1.5, "unknown")
	if id != 0 || state != ActorUnavailable || !reflect.DeepEqual(f.calls, []string{"account:unknown"}) {
		t.Fatal(id, state, f.calls)
	}
	f.calls = nil
	id, state = s.mayPost(t.Context(), 1.5, "actor")
	if id != 7 || state != MayPost || !reflect.DeepEqual(f.calls, []string{"account:actor", "video", "account:author", "blocks:actor:author"}) {
		t.Fatal(id, state, f.calls)
	}
	f.blocked = true
	f.reverse = true
	_, state = s.mayPost(t.Context(), 1.5, "actor")
	if state != BlockedByAuthor {
		t.Fatal(state)
	}
	f.reverse = false
	_, state = s.mayPost(t.Context(), 1.5, "actor")
	if state != AuthorBlocked {
		t.Fatal(state)
	}
	f.err = errors.New("read")
	_, state = s.mayPost(t.Context(), 1.5, "actor")
	if state != RelationUnavailable {
		t.Fatal(state)
	}
	f.author = "absent"
	f.calls = nil
	_, state = s.mayPost(t.Context(), 1.5, "actor")
	if state != AuthorUnavailable || !reflect.DeepEqual(f.calls, []string{"account:actor", "video", "account:absent"}) {
		t.Fatal(state, f.calls)
	}
}
