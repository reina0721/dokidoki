package policy_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/policy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type fixedClock struct {
	now time.Time
}

func (c fixedClock) Now() time.Time { return c.now }

type liveConfigReader struct {
	mu      sync.Mutex
	raw     []byte
	version int64
	subs    []func([]byte, int64)
}

func (r *liveConfigReader) GetRaw(_ context.Context, _ string) ([]byte, int64, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.raw) == 0 {
		return nil, 0, false, nil
	}
	return append([]byte(nil), r.raw...), r.version, true, nil
}

func (r *liveConfigReader) SubscribeNamespace(_ string) runtimecfg.RawSnapshot {
	return r
}

func (r *liveConfigReader) Raw() ([]byte, int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]byte(nil), r.raw...), r.version
}

func (r *liveConfigReader) WatchRaw(fn func([]byte, int64)) func() {
	r.mu.Lock()
	r.subs = append(r.subs, fn)
	r.mu.Unlock()
	return func() {}
}

func (r *liveConfigReader) Publish(t *testing.T, payload map[string]any) {
	t.Helper()
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal runtimecfg: %v", err)
	}
	r.mu.Lock()
	r.version++
	ver := r.version
	r.raw = b
	subs := append([]func([]byte, int64){}, r.subs...)
	r.mu.Unlock()
	for _, fn := range subs {
		fn(b, ver)
	}
}

func insertTestAccount(t *testing.T, ctx context.Context, ds datastore.Store, st *store.Store, uuid string, uid int64, email string, roles []string, now int64) {
	t.Helper()
	u := uid
	err := ds.WithinTx(ctx, func(tx context.Context) error {
		return st.InsertAccount(tx, api.Credentials{
			UUID:       uuid,
			UID:        &u,
			Email:      email,
			EmailLower: email,
			Password:   "$argon2id$v=19$m=1024,t=1,p=1$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g",
			Token:      "tok-" + uuid,
			Roles:      roles,
			Created:    now,
			Edited:     now,
		})
	})
	if err != nil {
		t.Fatalf("InsertAccount(%s): %v", uuid, err)
	}
}

func TestDefaultPolicyBlocksSelfLockoutQuorumHierarchyAndHotReloadUnlocksUniversalMechanism(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.accounts", store.Schema())
	clk := fixedClock{now: time.Date(2026, 12, 14, 2, 0, 0, 0, time.UTC)}
	st, err := store.NewWithCache(ds, nil, clk)
	if err != nil {
		t.Fatal(err)
	}
	now := clk.Now().UnixMilli()

	// Seed UID 1 (super_admin), UID 2 (moderator/admin), UID 3 (normal user).
	insertTestAccount(t, ctx, ds, st, "acc-super-1", 1, "super1@example.com", []string{"user", "super_admin"}, now)
	insertTestAccount(t, ctx, ds, st, "acc-admin-2", 2, "admin2@example.com", []string{"user", "admin"}, now)
	insertTestAccount(t, ctx, ds, st, "acc-user-3", 3, "user3@example.com", []string{"user"}, now)

	cfgReader := &liveConfigReader{}
	guard := policy.NewGuard(cfgReader, st, clk)

	// 1. Default safety guardrails enabled out of the box.
	if v := guard.CheckMemorialInput("   "); v != policy.ViolationMemorialReasonRequired {
		t.Fatalf("expected memorial reason required, got %q", v)
	}
	if !guard.IsProtectedRole("super_admin") || !guard.IsProtectedRole("admin") || !guard.IsProtectedRole("user") {
		t.Fatalf("expected built-in roles protected by default")
	}
	if guard.IsProtectedRole("custom_reviewer") {
		t.Fatalf("custom role should not be protected")
	}

	// Self-lockout checks on UID 1 (self memorialize, self ban, self profile clear, self role removal).
	for _, act := range []string{policy.ActionMemorialize, policy.ActionBan, policy.ActionMute, policy.ActionProfileClear, policy.ActionCapabilityRestrict, policy.ActionCreditDeduct} {
		v, err := guard.CheckTargetAction(ctx, "acc-super-1", 1, act)
		if err != nil || v != policy.ViolationSelfActionForbidden {
			t.Fatalf("expected self action %s forbidden, got v=%q err=%v", act, v, err)
		}
	}
	// Editing own profile is permitted (not self-disabling).
	if v, err := guard.CheckTargetAction(ctx, "acc-super-1", 1, policy.ActionProfileEdit); err != nil || v != "" {
		t.Fatalf("expected self profile_edit allowed, got v=%q err=%v", v, err)
	}
	if v, err := guard.CheckRoleAssignment(ctx, "acc-super-1", 1, []string{"user"}); err != nil || v != policy.ViolationSelfActionForbidden {
		t.Fatalf("expected self role removal forbidden, got v=%q err=%v", v, err)
	}
	if v, err := guard.CheckSelfDeactivation(ctx, "acc-super-1"); err != nil || v != policy.ViolationLastSuperAdminProtected {
		t.Fatalf("expected last super_admin self-deactivation blocked, got v=%q err=%v", v, err)
	}

	// Privilege hierarchy checks: non-super_admin (acc-admin-2) cannot touch super_admin (UID 1) or grant super_admin to UID 3.
	if v, err := guard.CheckTargetAction(ctx, "acc-admin-2", 1, policy.ActionBan); err != nil || v != policy.ViolationPrivilegeHierarchyDenied {
		t.Fatalf("expected non-super_admin banning super_admin denied by hierarchy, got v=%q err=%v", v, err)
	}
	if v, err := guard.CheckTargetAction(ctx, "acc-admin-2", 1, policy.ActionProfileEdit); err != nil || v != policy.ViolationPrivilegeHierarchyDenied {
		t.Fatalf("expected non-super_admin editing super_admin profile denied, got v=%q err=%v", v, err)
	}
	if v, err := guard.CheckRoleAssignment(ctx, "acc-admin-2", 3, []string{"user", "super_admin"}); err != nil || v != policy.ViolationPrivilegeHierarchyDenied {
		t.Fatalf("expected non-super_admin granting super_admin denied, got v=%q err=%v", v, err)
	}

	// Admin target action policy: super_admin (acc-super-1) memorializing/banning admin (UID 2) requires unassigning admin role first by default.
	if v, err := guard.CheckTargetAction(ctx, "acc-super-1", 2, policy.ActionMemorialize); err != nil || v != policy.ViolationAdminRoleUnassignRequired {
		t.Fatalf("expected admin_role_unassign_required on UID 2, got v=%q err=%v", v, err)
	}
	// Normal user (UID 3) can be memorialized/banned cleanly.
	if v, err := guard.CheckTargetAction(ctx, "acc-super-1", 3, policy.ActionMemorialize); err != nil || v != "" {
		t.Fatalf("expected normal user memorialize allowed, got v=%q err=%v", v, err)
	}

	// 2. Add a second super_admin (UID 4) to test quorum checks independently of self-lockout.
	insertTestAccount(t, ctx, ds, st, "acc-super-4", 4, "super4@example.com", []string{"user", "super_admin"}, now)
	// With minActiveSuperAdmins=2, super-4 cannot remove super_admin from UID 1 because only 1 would remain!
	cfgReader.Publish(t, map[string]any{
		"preventSelfLockout":        true,
		"minActiveSuperAdmins":      2,
		"protectSystemRoles":        true,
		"enforcePrivilegeHierarchy": true,
		"adminTargetActionPolicy":   policy.AdminTargetAllowSuperAdminDirect,
		"requireMemorialReason":     true,
	})
	if v, err := guard.CheckRoleAssignment(ctx, "acc-super-4", 1, []string{"user"}); err != nil || v != policy.ViolationLastSuperAdminProtected {
		t.Fatalf("expected minActiveSuperAdmins=2 to block demoting UID 1, got v=%q err=%v", v, err)
	}
	if v, err := guard.CheckTargetAction(ctx, "acc-super-4", 1, policy.ActionMemorialize); err != nil || v != policy.ViolationLastSuperAdminProtected {
		t.Fatalf("expected minActiveSuperAdmins=2 to block memorializing UID 1, got v=%q err=%v", v, err)
	}
	// Because adminTargetActionPolicy switched to allow_super_admin_direct, super-1 can now directly memorialize admin UID 2, while admin-2 still cannot!
	if v, err := guard.CheckTargetAction(ctx, "acc-super-1", 2, policy.ActionMemorialize); err != nil || v != "" {
		t.Fatalf("expected allow_super_admin_direct to permit super_admin direct action on admin UID 2, got v=%q err=%v", v, err)
	}

	// 3. Hot-reload relaxing policies unlocks universal underlying mechanisms immediately without restart.
	cfgReader.Publish(t, map[string]any{
		"preventSelfLockout":        false,
		"minActiveSuperAdmins":      0,
		"protectSystemRoles":        false,
		"enforcePrivilegeHierarchy": false,
		"adminTargetActionPolicy":   policy.AdminTargetAllowSuperAdminDirect,
		"requireMemorialReason":     false,
	})
	if v := guard.CheckMemorialInput(""); v != "" {
		t.Fatalf("expected empty memorial reason allowed when requireMemorialReason=false, got %q", v)
	}
	if guard.IsProtectedRole("super_admin") {
		t.Fatalf("expected protectSystemRoles=false to unlock role deletion check")
	}
	if v, err := guard.CheckTargetAction(ctx, "acc-super-1", 1, policy.ActionMemorialize); err != nil || v != "" {
		t.Fatalf("expected self memorialize unlocked when policies relaxed, got v=%q err=%v", v, err)
	}
	if v, err := guard.CheckSelfDeactivation(ctx, "acc-super-1"); err != nil || v != "" {
		t.Fatalf("expected self deactivation unlocked when minActiveSuperAdmins=0, got v=%q err=%v", v, err)
	}
}
