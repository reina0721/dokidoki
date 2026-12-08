package store_test

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestAccountAccessStateUsesLatestRestriction(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.accounts", store.Schema())
	st, err := store.NewWithCache(ds, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	uid := int64(42)
	const id = "acct-access"
	const now = int64(1770000000000)
	if err := ds.WithinTx(ctx, func(tx context.Context) error {
		return st.InsertAccount(tx, api.Credentials{UUID: id, UID: &uid, Email: "a@example.test", EmailLower: "a@example.test", Created: now, Edited: now})
	}); err != nil {
		t.Fatal(err)
	}
	var reader api.Restrictions = st
	lookup := func() access.Principal {
		t.Helper()
		s, ok, err := reader.LookupAccessState(ctx, id)
		if err != nil || !ok || s.UID != uid {
			t.Fatalf("state=%+v ok=%t err=%v", s, ok, err)
		}
		return access.Principal{MutedUntil: s.MutedUntil, BannedUntil: s.BannedUntil, LifecycleState: s.LifecycleState}
	}
	if p := lookup(); p.IsBanned(now) || p.IsMuted(now) || p.IsFrozen() {
		t.Fatalf("initial state=%+v", p)
	}
	until := now + 1000
	if _, err := st.SetRestriction(ctx, uid, "muted", &until, "", "admin", now); err != nil {
		t.Fatal(err)
	}
	if p := lookup(); !p.IsMuted(now) || p.IsMuted(until) || p.IsBanned(now) {
		t.Fatalf("timed mute=%+v", p)
	}
	if _, err := st.SetRestriction(ctx, uid, "banned", nil, "", "admin", now); err != nil {
		t.Fatal(err)
	}
	if p := lookup(); !p.IsBanned(until) || p.IsMuted(now) {
		t.Fatalf("permanent ban=%+v", p)
	}
	if _, err := st.ClearRestriction(ctx, uid, "admin", now); err != nil {
		t.Fatal(err)
	}
	if p := lookup(); p.IsBanned(now) || p.IsMuted(now) {
		t.Fatalf("cleared=%+v", p)
	}
	if _, err := st.SetMemorialized(ctx, uid, "", api.MemorialCommentsFollowersOnly, "admin", now); err != nil {
		t.Fatal(err)
	}
	if p := lookup(); !p.IsMemorialized() {
		t.Fatalf("memorial=%+v", p)
	}
	if _, ok, err := reader.LookupAccessState(ctx, "missing"); err != nil || ok {
		t.Fatalf("missing ok=%t err=%v", ok, err)
	}
}
