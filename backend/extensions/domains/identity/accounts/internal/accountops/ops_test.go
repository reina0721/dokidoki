package accountops_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/accountops"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type mapSection map[string]string

func (m mapSection) Lookup(key string) (string, bool) {
	v, ok := m[key]
	return v, ok
}

type fixedClock struct {
	now time.Time
}

func (c fixedClock) Now() time.Time { return c.now }

type captureAudit struct {
	events []audit.Event
}

func (c *captureAudit) Record(_ context.Context, ev audit.Event) error {
	c.events = append(c.events, ev)
	return nil
}

func TestLoadRejectsInvalidConfigWithFieldError(t *testing.T) {
	ctx := t.Context()
	cases := []struct {
		name  string
		env   mapSection
		field string
	}{
		{"invalid_action", mapSection{"ACCOUNTS_OPS_ACTION": "destroy"}, "ACCOUNTS_OPS_ACTION"},
		{"invalid_uid", mapSection{"ACCOUNTS_OPS_UID": "0"}, "ACCOUNTS_OPS_UID"},
		{"invalid_email", mapSection{"ACCOUNTS_OPS_EMAIL": "not-an-email"}, "ACCOUNTS_OPS_EMAIL"},
		{"both_uid_and_email", mapSection{"ACCOUNTS_OPS_UID": "1", "ACCOUNTS_OPS_EMAIL": "a@b.com"}, "ACCOUNTS_OPS_EMAIL"},
		{"recover_without_target", mapSection{"ACCOUNTS_OPS_ACTION": "recover"}, "ACCOUNTS_OPS_UID"},
		{"password_on_inspect", mapSection{"ACCOUNTS_OPS_ACTION": "inspect", "ACCOUNTS_OPS_NEW_PASSWORD": "secret"}, "ACCOUNTS_OPS_NEW_PASSWORD"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := accountops.Load(ctx, tc.env)
			var fe *config.FieldError
			if !errors.As(err, &fe) || fe.Field != tc.field {
				t.Fatalf("expected FieldError(%s), got %v", tc.field, err)
			}
		})
	}
}

func TestBreakGlassInspectAndRecoverRestoresMemorializedAndBannedSuperAdmin(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.accounts", store.Schema())
	clk := fixedClock{now: time.Date(2026, 12, 14, 2, 15, 0, 0, time.UTC)}
	st, err := store.NewWithCache(ds, nil, clk)
	if err != nil {
		t.Fatal(err)
	}
	pw, err := credentials.NewPasswords(credentials.PasswordSettings{
		MemoryKiB: 1024,
		Time:      1,
		Threads:   1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	initialHash, err := pw.Hash(ctx, "old-password-123")
	if err != nil {
		t.Fatal(err)
	}
	now := clk.Now().UnixMilli()
	uid := int64(1)
	if err := ds.WithinTx(ctx, func(tx context.Context) error {
		return st.InsertAccount(tx, api.Credentials{
			UUID:       "0192b5b6-58c5-722b-a4c2-bde5efb5b2d9",
			UID:        &uid,
			Email:      "xiaolin@qwq.com",
			EmailLower: "xiaolin@qwq.com",
			Password:   initialHash,
			Token:      "tok-initial",
			Roles:      []string{"user"},
			Factor:     "totp",
			Created:    now,
			Edited:     now,
		})
	}); err != nil {
		t.Fatal(err)
	}

	// Lock out UID 1: memorialized + banned -> 0 active super_admins.
	if _, err := st.SetMemorialized(ctx, 1, "accidental self-memorialize", api.MemorialCommentsClosed, "0192b5b6-58c5-722b-a4c2-bde5efb5b2d9", now+10); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRestriction(ctx, 1, "banned", nil, "locked", "0192b5b6-58c5-722b-a4c2-bde5efb5b2d9", now+20); err != nil {
		t.Fatal(err)
	}

	// 1. Run inspect.
	var inspectOut bytes.Buffer
	inspectCfg, err := accountops.Load(ctx, mapSection{
		"ACCOUNTS_OPS_ACTION": "inspect",
		"ACCOUNTS_OPS_UID":    "1",
	})
	if err != nil {
		t.Fatal(err)
	}
	inspectUnit, err := accountops.Job(accountops.Dependencies{
		Settings:  inspectCfg,
		Store:     st,
		Passwords: pw,
		Clock:     clk,
		Output:    &inspectOut,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := inspectUnit.Start(ctx, nil, nil); err != nil {
		t.Fatalf("inspect failed: %v", err)
	}
	var inspectRep accountops.Report
	if err := json.Unmarshal(inspectOut.Bytes(), &inspectRep); err != nil {
		t.Fatal(err)
	}
	if inspectRep.ActiveSuperAdmins != 0 || inspectRep.Account == nil || inspectRep.Account.LifecycleState != "memorialized" || inspectRep.Account.RestrictionState != "banned" {
		t.Fatalf("unexpected inspect report: %+v account=%+v", inspectRep, inspectRep.Account)
	}

	// 2. Run recover (clear memorial, clear ban, grant super_admin, reset 2FA, rotate password).
	aud := &captureAudit{}
	var recoverOut bytes.Buffer
	recoverCfg, err := accountops.Load(ctx, mapSection{
		"ACCOUNTS_OPS_ACTION":            "recover",
		"ACCOUNTS_OPS_UID":               "1",
		"ACCOUNTS_OPS_GRANT_SUPER_ADMIN": "true",
		"ACCOUNTS_OPS_RESET_2FA":         "true",
		"ACCOUNTS_OPS_NEW_PASSWORD":      "new-recovery-password-456",
		"ACCOUNTS_OPS_NOTE":              "emergency console break-glass recovery",
	})
	if err != nil {
		t.Fatal(err)
	}
	recoverUnit, err := accountops.Job(accountops.Dependencies{
		Settings:  recoverCfg,
		Store:     st,
		Passwords: pw,
		Audit:     aud,
		Clock:     clk,
		Output:    &recoverOut,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := recoverUnit.Start(ctx, nil, nil); err != nil {
		t.Fatalf("recover failed: %v (report=%s)", err, recoverOut.String())
	}
	var recoverRep accountops.Report
	if err := json.Unmarshal(recoverOut.Bytes(), &recoverRep); err != nil {
		t.Fatal(err)
	}
	if recoverRep.Recovered == nil || !*recoverRep.Recovered || recoverRep.ActiveSuperAdmins != 1 {
		t.Fatalf("expected recovered=true & activeSuperAdmins=1, got %+v", recoverRep)
	}
	if recoverRep.Account == nil || recoverRep.Account.LifecycleState != "active" || recoverRep.Account.RestrictionState != "active" || recoverRep.Account.Factor != "none" || !slices.Contains(recoverRep.Account.Roles, "super_admin") {
		t.Fatalf("unexpected post-recovery account state: %+v", recoverRep.Account)
	}
	if len(aud.events) != 1 || aud.events[0].Action.String() != "accounts.ops.break_glass" || aud.events[0].Outcome != audit.Succeeded {
		t.Fatalf("expected accounts.ops.break_glass Succeeded audit event, got %+v", aud.events)
	}
	after, err := st.ByUID(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := pw.Compare(ctx, after.Password, "new-recovery-password-456"); err != nil {
		t.Fatalf("expected rotated password to verify cleanly: %v", err)
	}
}
