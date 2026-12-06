package store

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store/visibility"
)

type fakeNamespace struct {
	entries map[string]hotcache.Entry
}

func (n *fakeNamespace) Get(_ context.Context, key string) (any, bool) {
	e, ok := n.entries[key]
	return e.Value, ok
}
func (n *fakeNamespace) Set(_ context.Context, key string, entry hotcache.Entry) {
	n.entries[key] = entry
}
func (n *fakeNamespace) Delete(key string) { delete(n.entries, key) }
func (n *fakeNamespace) Purge()            { clear(n.entries) }
func (n *fakeNamespace) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	if e, ok := n.entries[key]; ok {
		return e.Value, nil
	}
	e, err := load(ctx)
	if err != nil {
		return nil, err
	}
	if e.TTL >= 0 {
		n.entries[key] = e
	}
	return e.Value, nil
}

type fakeFactory struct{ ns *fakeNamespace }

func (f fakeFactory) Namespace(hotcache.Spec) (hotcache.Namespace, error) { return f.ns, nil }

func TestPolicyCacheHitAndInvalidate(t *testing.T) {
	ns := &fakeNamespace{entries: map[string]hotcache.Entry{}}
	pc, err := NewPolicyCache(fakeFactory{ns: ns})
	if err != nil {
		t.Fatal(err)
	}
	var loads atomic.Int32
	loader := func(context.Context) (api.CachedPolicy, error) {
		loads.Add(1)
		re := `(?i)spoiler\d+`
		return api.CachedPolicy{
			Rules:     api.RuleSet{Viewer: "acct-1"},
			MatchText: visibility.CompileTextMatcher([]string{"剧透"}, []*string{&re}),
		}, nil
	}
	p1, err := pc.Load(context.Background(), "acct-1", loader)
	if err != nil || p1.MatchText == nil || !p1.MatchText("前方剧透预警") || !p1.MatchText("SPOILER99") || p1.MatchText("正常弹幕") {
		t.Fatalf("unexpected compiled matcher result: err=%v", err)
	}
	_, err = pc.Load(context.Background(), "acct-1", loader)
	if err != nil || loads.Load() != 1 {
		t.Fatalf("expected cache hit (loads=1), got loads=%d err=%v", loads.Load(), err)
	}
	pc.Invalidate("acct-1")
	_, err = pc.Load(context.Background(), "acct-1", loader)
	if err != nil || loads.Load() != 2 {
		t.Fatalf("expected reload after invalidate (loads=2), got loads=%d err=%v", loads.Load(), err)
	}
}
