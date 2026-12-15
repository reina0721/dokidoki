package session

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
)

type testAbsentError struct{}

func (testAbsentError) Error() string       { return "account absent" }
func (testAbsentError) AccountAbsent() bool { return true }

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type issuerAuditCapture struct{ events []audit.Event }

func (c *issuerAuditCapture) Record(_ context.Context, ev audit.Event) error {
	c.events = append(c.events, ev)
	return nil
}

type issuerAlertCapture struct {
	alerts []LoginAlertInput
	err    error
}

func (a *issuerAlertCapture) SendLoginAlert(_ context.Context, in LoginAlertInput) error {
	a.alerts = append(a.alerts, in)
	return a.err
}

type issuerRegionCapture struct {
	calls []struct {
		accountID, country, region string
		now                        int64
	}
}

func (r *issuerRegionCapture) TouchActiveRegion(_ context.Context, accountID, countryCode, regionName string, nowMillis int64) error {
	r.calls = append(r.calls, struct {
		accountID, country, region string
		now                        int64
	}{accountID, countryCode, regionName, nowMillis})
	return nil
}

type issuerEnqueuerCapture struct {
	canceled []string
}

func (e *issuerEnqueuerCapture) Enqueue(context.Context, jobs.Request) (string, error) {
	return "job-1", nil
}
func (e *issuerEnqueuerCapture) CancelByDedupe(_ context.Context, key string) error {
	e.canceled = append(e.canceled, key)
	return nil
}
func (e *issuerEnqueuerCapture) GetStatus(context.Context, string) (jobs.Record, bool, error) {
	return jobs.Record{}, false, nil
}

type issuerUsernameStub struct {
	matches map[string]UsernameMatch
	err     error
}

func (u *issuerUsernameStub) ResolveByUsername(_ context.Context, username string) (UsernameMatch, bool, error) {
	if u.err != nil {
		return UsernameMatch{}, false, u.err
	}
	m, ok := u.matches[strings.ToLower(strings.TrimSpace(username))]
	return m, ok, nil
}

type fullIssuerStore struct {
	api.CredentialStore
	byID   map[string]api.Credentials
	byMail map[string]api.Credentials
	byUID  map[int64]api.Credentials

	readErr       error
	signals       []api.SessionSignal
	signalsErr    error
	createErr     error
	cancelErr     error
	cancelReturns *bool

	createdMeta []struct {
		accountID string
		uid       int64
		rawToken  string
		meta      api.SessionMeta
		now       int64
		expiresAt int64
	}
	canceledIDs []string
}

func (s *fullIssuerStore) ByAccountID(_ context.Context, id string) (api.Credentials, error) {
	if s.readErr != nil {
		return api.Credentials{}, s.readErr
	}
	rec, ok := s.byID[id]
	if !ok {
		return api.Credentials{}, testAbsentError{}
	}
	return rec, nil
}

func (s *fullIssuerStore) ByEmail(_ context.Context, email string) (api.Credentials, error) {
	if s.readErr != nil {
		return api.Credentials{}, s.readErr
	}
	rec, ok := s.byMail[strings.ToLower(email)]
	if !ok {
		return api.Credentials{}, testAbsentError{}
	}
	return rec, nil
}

func (s *fullIssuerStore) ByUID(_ context.Context, uid int64) (api.Credentials, error) {
	if s.readErr != nil {
		return api.Credentials{}, s.readErr
	}
	rec, ok := s.byUID[uid]
	if !ok {
		return api.Credentials{}, testAbsentError{}
	}
	return rec, nil
}

func (s *fullIssuerStore) CreateSessionWithMeta(_ context.Context, accountID string, uid int64, rawToken string, meta api.SessionMeta, now, expiresAt int64) (string, error) {
	if s.createErr != nil {
		return "", s.createErr
	}
	s.createdMeta = append(s.createdMeta, struct {
		accountID string
		uid       int64
		rawToken  string
		meta      api.SessionMeta
		now       int64
		expiresAt int64
	}{accountID, uid, rawToken, meta, now, expiresAt})
	return "0194a1b2-0000-7000-8000-000000000042", nil
}

func (s *fullIssuerStore) ListRecentSessionSignals(_ context.Context, _ string, _ int) ([]api.SessionSignal, error) {
	if s.signalsErr != nil {
		return nil, s.signalsErr
	}
	return s.signals, nil
}

func (s *fullIssuerStore) SetSessionTrusted(context.Context, string, string, bool, int64) (bool, error) {
	return false, nil
}

func (s *fullIssuerStore) RequestDeactivation(context.Context, string, int, int64, int64) (api.DeactivationRecord, error) {
	return api.DeactivationRecord{}, nil
}

func (s *fullIssuerStore) CancelDeactivation(_ context.Context, accountID string, now int64) (bool, error) {
	s.canceledIDs = append(s.canceledIDs, accountID)
	if s.cancelErr != nil {
		return false, s.cancelErr
	}
	if s.cancelReturns != nil {
		return *s.cancelReturns, nil
	}
	rec, ok := s.byID[accountID]
	if !ok || !rec.IsDeactivating() || rec.ScheduledDeletionAt == nil || *rec.ScheduledDeletionAt <= now {
		return false, nil
	}
	rec.LifecycleState = access.LifecycleActive
	rec.ScheduledDeletionAt = nil
	s.byID[accountID] = rec
	return true, nil
}

func (s *fullIssuerStore) ListDueDeactivations(context.Context, int64, int) ([]string, error) {
	return nil, nil
}
func (s *fullIssuerStore) FinalizeDeactivation(context.Context, string, int64) (bool, error) {
	return false, nil
}
func (s *fullIssuerStore) SetMemorialized(context.Context, int64, string, string, string, int64) (api.MemorialRecord, error) {
	return api.MemorialRecord{}, nil
}
func (s *fullIssuerStore) ClearMemorialized(context.Context, int64, string, int64) (api.MemorialRecord, error) {
	return api.MemorialRecord{}, nil
}

type minimalCredentialStore struct {
	api.CredentialStore
	rec       api.Credentials
	createdUA []string
}

func (m *minimalCredentialStore) ByAccountID(_ context.Context, id string) (api.Credentials, error) {
	if id != m.rec.UUID {
		return api.Credentials{}, testAbsentError{}
	}
	return m.rec, nil
}

func (m *minimalCredentialStore) CreateSession(_ context.Context, _ string, _ int64, _, ua string, _, _ int64) (string, error) {
	m.createdUA = append(m.createdUA, ua)
	return "basic-sess-1", nil
}

func newTestAccount(id string, uid int64, email string, roles ...string) api.Credentials {
	u := uid
	return api.Credentials{
		UUID:       id,
		UID:        &u,
		Email:      email,
		EmailLower: strings.ToLower(email),
		Roles:      roles,
	}
}

func TestIssueVerifiedSessionNormalLogin(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	rec := newTestAccount("acct-1", 1001, "alice@example.test", "user")
	st := &fullIssuerStore{byID: map[string]api.Credentials{rec.UUID: rec}}
	aud := &issuerAuditCapture{}
	alerts := &issuerAlertCapture{}
	regions := &issuerRegionCapture{}

	svc := &Accounts{
		Clock:         fixedClock{now},
		Audit:         aud,
		Store:         st,
		SecurityAlert: alerts,
		ActiveRegion:  regions,
	}

	res, err := svc.IssueVerifiedSession(t.Context(), api.SessionIssueInput{
		AccountID: "acct-1",
		Factor:    "passkey",
		Locale:    "zh-Hans",
		Meta: api.SessionIssueMeta{
			UserAgent:         "DokiBrowser/1.0",
			MaskedIP:          "203.0.113.0/24",
			IPHash:            "hash-abc",
			GeoCountry:        "JP",
			GeoRegion:         "Tokyo",
			GeoCity:           "Shibuya",
			DeviceFingerprint: "  fp-device-1  ",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantExpires := now.UnixMilli() + DefaultSessionTTL.Milliseconds()
	if res.Decision != api.SessionDecisionAuthenticated ||
		res.AccountID != "acct-1" ||
		res.UID != 1001 ||
		res.SessionID != "0194a1b2-0000-7000-8000-000000000042" ||
		res.RawToken == "" ||
		res.ExpiresAt != wantExpires ||
		res.BannedUntil != nil ||
		res.ScheduledDeletionAt != nil {
		t.Fatalf("unexpected result: %+v", res)
	}
	if len(st.createdMeta) != 1 {
		t.Fatalf("expected 1 session created, got %d", len(st.createdMeta))
	}
	created := st.createdMeta[0]
	if created.rawToken != res.RawToken ||
		created.meta.UserAgent != "DokiBrowser/1.0" ||
		created.meta.MaskedIP != "203.0.113.0/24" ||
		created.meta.IPHash != "hash-abc" ||
		created.meta.GeoCountry != "JP" ||
		created.meta.GeoRegion != "Tokyo" ||
		created.meta.GeoCity != "Shibuya" ||
		created.meta.DeviceFingerprint != "fp-device-1" {
		t.Fatalf("unexpected session metadata persisted: %+v", created)
	}
	if len(regions.calls) != 1 || regions.calls[0].accountID != "acct-1" || regions.calls[0].country != "JP" || regions.calls[0].region != "Tokyo" || regions.calls[0].now != now.UnixMilli() {
		t.Fatalf("unexpected TouchActiveRegion calls: %+v", regions.calls)
	}
	if len(alerts.alerts) != 0 || len(aud.events) != 0 {
		t.Fatalf("first login must not trigger anomaly alert, got alerts=%+v audit=%+v", alerts.alerts, aud.events)
	}
}

func TestIssueVerifiedSessionFallbackBasicStore(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	st := &minimalCredentialStore{rec: newTestAccount("acct-basic", 77, "basic@example.test")}
	svc := &Accounts{Clock: fixedClock{now}, Store: st}

	res, err := svc.IssueVerifiedSession(t.Context(), api.SessionIssueInput{
		AccountID: "acct-basic",
		Factor:    "oauth",
		Meta:      api.SessionIssueMeta{UserAgent: "BasicUA"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Decision != api.SessionDecisionAuthenticated || res.SessionID != "basic-sess-1" || res.RawToken == "" || res.UID != 77 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if !slices.Equal(st.createdUA, []string{"BasicUA"}) {
		t.Fatalf("expected fallback CreateSession with BasicUA, got %v", st.createdUA)
	}
}

func TestIssueElevatedSessionMintsIsolated15MinuteBearerAndAudits(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	rec := newTestAccount("acct-elev-1", 9001, "admin@example.test", "super_admin")
	st := &fullIssuerStore{byID: map[string]api.Credentials{rec.UUID: rec}}
	aud := &issuerAuditCapture{}

	svc := &Accounts{
		Clock: fixedClock{now},
		Audit: aud,
		Store: st,
	}

	res, err := svc.IssueElevatedSession(t.Context(), api.SessionIssueInput{
		AccountID: rec.UUID,
		Factor:    "passkey",
		Locale:    "en",
		Meta: api.SessionIssueMeta{
			UserAgent:         "DokiAdmin/1.0",
			DeviceFingerprint: " fp-passkey-1 ",
		},
	})
	if err != nil {
		t.Fatalf("IssueElevatedSession failed: %v", err)
	}
	wantExp := now.UnixMilli() + ElevatedSessionTTL.Milliseconds()
	if res.Decision != api.SessionDecisionAuthenticated || res.ExpiresAt != wantExp || res.RawToken == "" {
		t.Fatalf("unexpected elevated result: %+v wantExp=%d", res, wantExp)
	}
	if len(st.createdMeta) != 1 || st.createdMeta[0].meta.SessionKind != api.SessionKindElevated || st.createdMeta[0].meta.DeviceFingerprint != "fp-passkey-1" {
		t.Fatalf("expected SessionKind=%q persisted, got %+v", api.SessionKindElevated, st.createdMeta)
	}
	if len(aud.events) != 1 || aud.events[0].Action.String() != "accounts.session.elevate" || aud.events[0].Outcome != audit.Succeeded {
		t.Fatalf("expected accounts.session.elevate audit event, got %+v", aud.events)
	}
}

func TestIssueVerifiedSessionAccountMissingCases(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	anon := newTestAccount("acct-anon", 2001, "deleted@anonymized.invalid")
	anon.LifecycleState = access.LifecycleAnonymized
	noUID := api.Credentials{UUID: "acct-nouid", Email: "nouid@example.test"}

	st := &fullIssuerStore{byID: map[string]api.Credentials{
		anon.UUID:  anon,
		noUID.UUID: noUID,
	}}
	svc := &Accounts{Clock: fixedClock{now}, Store: st}

	for _, tc := range []struct {
		name      string
		accountID string
	}{
		{"empty account id", "   "},
		{"not found", "acct-nonexistent"},
		{"anonymized", anon.UUID},
		{"incomplete without uid", noUID.UUID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := svc.IssueVerifiedSession(t.Context(), api.SessionIssueInput{AccountID: tc.accountID})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if res.Decision != api.SessionDecisionAccountMissing || res.RawToken != "" || res.SessionID != "" {
				t.Fatalf("expected account_missing, got %+v", res)
			}
		})
	}
	if len(st.createdMeta) != 0 {
		t.Fatalf("no sessions may be created for missing accounts, got %d", len(st.createdMeta))
	}
}

func TestIssueVerifiedSessionBanned(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	future := now.Add(24 * time.Hour).UnixMilli()
	past := now.Add(-1 * time.Hour).UnixMilli()

	tempBanned := newTestAccount("acct-temp-ban", 3001, "temp@example.test")
	tempBanned.RestrictionState = "banned"
	tempBanned.BannedUntil = &future

	permBanned := newTestAccount("acct-perm-ban", 3002, "perm@example.test")
	permBanned.RestrictionState = "banned"

	expiredBan := newTestAccount("acct-expired-ban", 3003, "expired@example.test")
	expiredBan.RestrictionState = "banned"
	expiredBan.BannedUntil = &past

	st := &fullIssuerStore{byID: map[string]api.Credentials{
		tempBanned.UUID: tempBanned,
		permBanned.UUID: permBanned,
		expiredBan.UUID: expiredBan,
	}}
	svc := &Accounts{Clock: fixedClock{now}, Store: st}

	t.Run("temporary active ban", func(t *testing.T) {
		res, err := svc.IssueVerifiedSession(t.Context(), api.SessionIssueInput{AccountID: tempBanned.UUID})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Decision != api.SessionDecisionAccountBanned || res.BannedUntil == nil || *res.BannedUntil != future || res.RawToken != "" {
			t.Fatalf("expected temporary account_banned with BannedUntil=%d, got %+v", future, res)
		}
	})

	t.Run("permanent ban", func(t *testing.T) {
		res, err := svc.IssueVerifiedSession(t.Context(), api.SessionIssueInput{AccountID: permBanned.UUID})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Decision != api.SessionDecisionAccountBanned || res.BannedUntil != nil || res.RawToken != "" {
			t.Fatalf("expected permanent account_banned with nil BannedUntil, got %+v", res)
		}
	})

	t.Run("expired ban allows session", func(t *testing.T) {
		res, err := svc.IssueVerifiedSession(t.Context(), api.SessionIssueInput{AccountID: expiredBan.UUID})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Decision != api.SessionDecisionAuthenticated || res.RawToken == "" || len(st.createdMeta) != 1 {
			t.Fatalf("expected authenticated after ban expiry, got %+v", res)
		}
	})
}

func TestIssueVerifiedSessionMemorialized(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	rec := newTestAccount("acct-memorial", 4001, "memorial@example.test")
	rec.LifecycleState = access.LifecycleMemorialized
	rec.RestrictionState = "banned" // memorialized takes precedence just like Login

	st := &fullIssuerStore{byID: map[string]api.Credentials{rec.UUID: rec}}
	svc := &Accounts{Clock: fixedClock{now}, Store: st}

	res, err := svc.IssueVerifiedSession(t.Context(), api.SessionIssueInput{AccountID: rec.UUID, CancelDeactivation: true})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Decision != api.SessionDecisionAccountMemorialized || res.AccountID != rec.UUID || res.UID != 4001 || res.RawToken != "" || len(st.createdMeta) != 0 {
		t.Fatalf("expected account_memorialized, got %+v", res)
	}
}

func TestIssueVerifiedSessionDeactivating(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	scheduled := now.Add(7 * 24 * time.Hour).UnixMilli()
	expired := now.Add(-1 * time.Minute).UnixMilli()

	t.Run("without cancel returns account_deactivating", func(t *testing.T) {
		rec := newTestAccount("acct-deact-1", 5001, "deact1@example.test")
		rec.LifecycleState = access.LifecycleDeactivating
		rec.ScheduledDeletionAt = &scheduled

		st := &fullIssuerStore{byID: map[string]api.Credentials{rec.UUID: rec}}
		aud := &issuerAuditCapture{}
		enq := &issuerEnqueuerCapture{}
		svc := &Accounts{Clock: fixedClock{now}, Store: st, Audit: aud, Enqueuer: enq}

		res, err := svc.IssueVerifiedSession(t.Context(), api.SessionIssueInput{
			AccountID:          rec.UUID,
			CancelDeactivation: false,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Decision != api.SessionDecisionAccountDeactivating ||
			res.ScheduledDeletionAt == nil ||
			*res.ScheduledDeletionAt != scheduled ||
			res.RawToken != "" ||
			len(st.createdMeta) != 0 ||
			len(st.canceledIDs) != 0 ||
			len(enq.canceled) != 0 ||
			len(aud.events) != 0 {
			t.Fatalf("unexpected result for deactivating without cancel: res=%+v canceled=%v enq=%v audit=%+v", res, st.canceledIDs, enq.canceled, aud.events)
		}
	})

	t.Run("with cancel restores account, cancels job, audits, and issues session", func(t *testing.T) {
		rec := newTestAccount("acct-deact-2", 5002, "deact2@example.test")
		rec.LifecycleState = access.LifecycleDeactivating
		rec.ScheduledDeletionAt = &scheduled

		st := &fullIssuerStore{byID: map[string]api.Credentials{rec.UUID: rec}}
		aud := &issuerAuditCapture{}
		enq := &issuerEnqueuerCapture{}
		svc := &Accounts{Clock: fixedClock{now}, Store: st, Audit: aud, Enqueuer: enq}

		res, err := svc.IssueVerifiedSession(t.Context(), api.SessionIssueInput{
			AccountID:          rec.UUID,
			Factor:             "passkey",
			CancelDeactivation: true,
			Meta:               api.SessionIssueMeta{UserAgent: "PasskeyClient/2.0"},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Decision != api.SessionDecisionAuthenticated || res.SessionID == "" || res.RawToken == "" || res.UID != 5002 {
			t.Fatalf("expected authenticated after cancel deactivation, got %+v", res)
		}
		if !slices.Equal(st.canceledIDs, []string{rec.UUID}) {
			t.Fatalf("expected atomic CancelDeactivation call, got %v", st.canceledIDs)
		}
		if !slices.Equal(enq.canceled, []string{DeactivationDedupeKey(rec.UUID)}) {
			t.Fatalf("expected dedupe job cancel for %s, got %v", DeactivationDedupeKey(rec.UUID), enq.canceled)
		}
		if len(aud.events) != 1 || aud.events[0].Action.String() != "accounts.deactivation.cancel" || aud.events[0].Outcome != audit.Succeeded {
			t.Fatalf("expected accounts.deactivation.cancel audit event, got %+v", aud.events)
		}
		if len(st.createdMeta) != 1 {
			t.Fatalf("expected 1 created session, got %d", len(st.createdMeta))
		}
	})

	t.Run("expired cooling-off window returns account_missing even with cancel", func(t *testing.T) {
		rec := newTestAccount("acct-deact-expired", 5003, "expired-deact@example.test")
		rec.LifecycleState = access.LifecycleDeactivating
		rec.ScheduledDeletionAt = &expired

		st := &fullIssuerStore{byID: map[string]api.Credentials{rec.UUID: rec}}
		svc := &Accounts{Clock: fixedClock{now}, Store: st}

		res, err := svc.IssueVerifiedSession(t.Context(), api.SessionIssueInput{
			AccountID:          rec.UUID,
			CancelDeactivation: true,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Decision != api.SessionDecisionAccountMissing || len(st.canceledIDs) != 0 || len(st.createdMeta) != 0 {
			t.Fatalf("expected account_missing for expired cooling-off, got %+v", res)
		}
	})

	t.Run("atomic cancel race returns account_missing", func(t *testing.T) {
		rec := newTestAccount("acct-deact-race", 5004, "race@example.test")
		rec.LifecycleState = access.LifecycleDeactivating
		rec.ScheduledDeletionAt = &scheduled
		nope := false
		st := &fullIssuerStore{byID: map[string]api.Credentials{rec.UUID: rec}, cancelReturns: &nope}
		svc := &Accounts{Clock: fixedClock{now}, Store: st}

		res, err := svc.IssueVerifiedSession(t.Context(), api.SessionIssueInput{
			AccountID:          rec.UUID,
			CancelDeactivation: true,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Decision != api.SessionDecisionAccountMissing || len(st.createdMeta) != 0 {
			t.Fatalf("expected account_missing on cancel race, got %+v", res)
		}
	})

	t.Run("cancel store error returns session_create_failed", func(t *testing.T) {
		rec := newTestAccount("acct-deact-err", 5005, "err@example.test")
		rec.LifecycleState = access.LifecycleDeactivating
		rec.ScheduledDeletionAt = &scheduled
		wantErr := errors.New("write timeout")
		st := &fullIssuerStore{byID: map[string]api.Credentials{rec.UUID: rec}, cancelErr: wantErr}
		svc := &Accounts{Clock: fixedClock{now}, Store: st}

		res, err := svc.IssueVerifiedSession(t.Context(), api.SessionIssueInput{
			AccountID:          rec.UUID,
			CancelDeactivation: true,
		})
		if !errors.Is(err, wantErr) || res.Decision != api.SessionDecisionSessionCreateFailed || len(st.createdMeta) != 0 {
			t.Fatalf("expected session_create_failed with %v, got res=%+v err=%v", wantErr, res, err)
		}
	})
}

func TestIssueVerifiedSessionAnomalyAlert(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 30, 0, 0, time.UTC)
	rec := newTestAccount("acct-anomaly", 6001, "alert@example.test")

	prior := []api.SessionSignal{
		{DeviceFingerprint: "fp-known", GeoCountry: "JP", GeoRegion: "Tokyo", Trusted: true},
	}

	t.Run("unseen device and region triggers audit and security alert", func(t *testing.T) {
		st := &fullIssuerStore{
			byID:    map[string]api.Credentials{rec.UUID: rec},
			signals: prior,
		}
		aud := &issuerAuditCapture{}
		alerts := &issuerAlertCapture{}
		regions := &issuerRegionCapture{}
		svc := &Accounts{
			Clock:         fixedClock{now},
			Audit:         aud,
			Store:         st,
			SecurityAlert: alerts,
			ActiveRegion:  regions,
		}

		res, err := svc.IssueVerifiedSession(t.Context(), api.SessionIssueInput{
			AccountID: rec.UUID,
			Factor:    "oauth",
			Locale:    "en",
			Meta: api.SessionIssueMeta{
				UserAgent:         "Mozilla/5.0",
				MaskedIP:          "198.51.100.0/24",
				GeoCountry:        "US",
				GeoRegion:         "California",
				GeoCity:           "San Jose",
				DeviceFingerprint: "fp-unseen",
			},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Decision != api.SessionDecisionAuthenticated {
			t.Fatalf("expected authenticated, got %+v", res)
		}
		if len(aud.events) != 1 || aud.events[0].Action.String() != "accounts.login.alert" || aud.events[0].Outcome != audit.Succeeded {
			t.Fatalf("expected accounts.login.alert audit, got %+v", aud.events)
		}
		if len(alerts.alerts) != 1 {
			t.Fatalf("expected 1 security alert, got %+v", alerts.alerts)
		}
		gotAlert := alerts.alerts[0]
		if gotAlert.RecipientEmail != "alert@example.test" ||
			gotAlert.Locale != "en" ||
			gotAlert.MaskedIP != "198.51.100.0/24" ||
			gotAlert.Region != "California" ||
			gotAlert.UserAgent != "Mozilla/5.0" ||
			gotAlert.OccurredAt != now.UTC().Format(time.RFC3339) {
			t.Fatalf("unexpected login alert payload: %+v", gotAlert)
		}
		if len(regions.calls) != 1 || regions.calls[0].country != "US" || regions.calls[0].region != "California" {
			t.Fatalf("unexpected TouchActiveRegion call: %+v", regions.calls)
		}
	})

	t.Run("known device and known location emits no alert", func(t *testing.T) {
		st := &fullIssuerStore{
			byID:    map[string]api.Credentials{rec.UUID: rec},
			signals: prior,
		}
		aud := &issuerAuditCapture{}
		alerts := &issuerAlertCapture{}
		svc := &Accounts{
			Clock:         fixedClock{now},
			Audit:         aud,
			Store:         st,
			SecurityAlert: alerts,
		}

		res, err := svc.IssueVerifiedSession(t.Context(), api.SessionIssueInput{
			AccountID: rec.UUID,
			Factor:    "passkey",
			Locale:    "ja",
			Meta: api.SessionIssueMeta{
				GeoCountry:        "JP",
				GeoRegion:         "Tokyo",
				DeviceFingerprint: "fp-known",
			},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Decision != api.SessionDecisionAuthenticated {
			t.Fatalf("expected authenticated, got %+v", res)
		}
		if len(aud.events) != 0 || len(alerts.alerts) != 0 {
			t.Fatalf("expected zero anomaly alerts for known device+location, got audit=%+v alerts=%+v", aud.events, alerts.alerts)
		}
	})
}

func TestIssueVerifiedSessionErrors(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	rec := newTestAccount("acct-err", 7001, "err@example.test")

	t.Run("session create failure", func(t *testing.T) {
		wantErr := errors.New("insert failed")
		st := &fullIssuerStore{
			byID:      map[string]api.Credentials{rec.UUID: rec},
			createErr: wantErr,
		}
		svc := &Accounts{Clock: fixedClock{now}, Store: st}

		res, err := svc.IssueVerifiedSession(t.Context(), api.SessionIssueInput{AccountID: rec.UUID})
		if !errors.Is(err, wantErr) || res.Decision != api.SessionDecisionSessionCreateFailed || res.RawToken != "" {
			t.Fatalf("expected session_create_failed with %v, got res=%+v err=%v", wantErr, res, err)
		}
	})

	t.Run("account read failure", func(t *testing.T) {
		wantErr := errors.New("db unavailable")
		st := &fullIssuerStore{readErr: wantErr}
		svc := &Accounts{Clock: fixedClock{now}, Store: st}

		res, err := svc.IssueVerifiedSession(t.Context(), api.SessionIssueInput{AccountID: rec.UUID})
		if !errors.Is(err, wantErr) || res.Decision != api.SessionDecisionSessionCreateFailed {
			t.Fatalf("expected session_create_failed with %v, got res=%+v err=%v", wantErr, res, err)
		}
	})
}

func TestLookupByIdentifier(t *testing.T) {
	alice := newTestAccount("acct-alice", 42, "Alice@Example.Test", "user", "creator")
	anon := newTestAccount("acct-anon", 99, "deleted-acct-anon@anonymized.invalid", "user")
	anon.LifecycleState = access.LifecycleAnonymized

	deactivating := newTestAccount("acct-deact", 100, "deact@example.test", "user")
	deactivating.LifecycleState = access.LifecycleDeactivating

	st := &fullIssuerStore{
		byID: map[string]api.Credentials{
			alice.UUID:        alice,
			anon.UUID:         anon,
			deactivating.UUID: deactivating,
		},
		byMail: map[string]api.Credentials{
			alice.EmailLower:        alice,
			anon.EmailLower:         anon,
			deactivating.EmailLower: deactivating,
		},
		byUID: map[int64]api.Credentials{
			42:  alice,
			99:  anon,
			100: deactivating,
		},
	}
	usernames := &issuerUsernameStub{
		matches: map[string]UsernameMatch{
			"alice_handle": {AccountID: alice.UUID, UID: 42, Username: "alice_handle"},
			"ghost_handle": {AccountID: "acct-gone", UID: 500, Username: "ghost_handle"},
			"anon_handle":  {AccountID: anon.UUID, UID: 99, Username: "anon_handle"},
		},
	}
	svc := &Accounts{Store: st, UsernameLookup: usernames}

	t.Run("by email", func(t *testing.T) {
		got, found, err := svc.LookupByIdentifier(t.Context(), "  Alice@Example.Test ")
		if err != nil || !found {
			t.Fatalf("expected found by email, got found=%v err=%v", found, err)
		}
		if got.AccountID != alice.UUID || got.UID != 42 || got.Email != alice.Email || !slices.Equal(got.Roles, []string{"user", "creator"}) {
			t.Fatalf("unexpected account: %+v", got)
		}
		// Mutating returned Roles must not mutate stored credentials.
		got.Roles[0] = "tampered"
		if st.byMail[alice.EmailLower].Roles[0] != "user" {
			t.Fatal("LookupByIdentifier aliased stored Roles slice")
		}
	})

	t.Run("by numeric uid", func(t *testing.T) {
		got, found, err := svc.LookupByIdentifier(t.Context(), " 42 ")
		if err != nil || !found {
			t.Fatalf("expected found by UID, got found=%v err=%v", found, err)
		}
		if got.AccountID != alice.UUID || got.UID != 42 || got.Email != alice.Email {
			t.Fatalf("unexpected account: %+v", got)
		}
	})

	t.Run("by username", func(t *testing.T) {
		got, found, err := svc.LookupByIdentifier(t.Context(), "alice_handle")
		if err != nil || !found {
			t.Fatalf("expected found by username, got found=%v err=%v", found, err)
		}
		if got.AccountID != alice.UUID || got.UID != 42 || got.Email != alice.Email {
			t.Fatalf("unexpected account: %+v", got)
		}
	})

	t.Run("deactivating account remains resolvable for policy decision", func(t *testing.T) {
		got, found, err := svc.LookupByIdentifier(t.Context(), "100")
		if err != nil || !found || got.AccountID != deactivating.UUID {
			t.Fatalf("expected deactivating account resolvable, got found=%v acct=%+v err=%v", found, got, err)
		}
	})

	t.Run("not found and invalid inputs", func(t *testing.T) {
		for _, id := range []string{
			"",
			"   ",
			"bad@",
			"missing@example.test",
			"999999",
			"99999999999999999999999999999",
			"unknown_user",
			"ghost_handle",
			"bad user",
			"bad\nuser",
			"99",
			"anon_handle",
			anon.Email,
		} {
			got, found, err := svc.LookupByIdentifier(t.Context(), id)
			if err != nil || found || got.AccountID != "" {
				t.Fatalf("identifier %q: expected (zero, false, nil), got (%+v, %v, %v)", id, got, found, err)
			}
		}
	})

	t.Run("username lookup nil returns false without error", func(t *testing.T) {
		noLookupSvc := &Accounts{Store: st}
		_, found, err := noLookupSvc.LookupByIdentifier(t.Context(), "alice_handle")
		if err != nil || found {
			t.Fatalf("expected (false, nil) when UsernameLookup is nil, got found=%v err=%v", found, err)
		}
	})

	t.Run("error propagation", func(t *testing.T) {
		wantErr := errors.New("lookup backend failed")
		errSvc := &Accounts{Store: &fullIssuerStore{readErr: wantErr}}
		if _, found, err := errSvc.LookupByIdentifier(t.Context(), "alice@example.test"); !errors.Is(err, wantErr) || found {
			t.Fatalf("expected store error propagation, got found=%v err=%v", found, err)
		}
		errUserSvc := &Accounts{Store: st, UsernameLookup: &issuerUsernameStub{err: wantErr}}
		if _, found, err := errUserSvc.LookupByIdentifier(t.Context(), "alice_handle"); !errors.Is(err, wantErr) || found {
			t.Fatalf("expected username lookup error propagation, got found=%v err=%v", found, err)
		}
	})
}
