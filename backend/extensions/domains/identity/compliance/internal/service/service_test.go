package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realname"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/compliance/api"
)

type fixedClock struct{ now time.Time }

func (f *fixedClock) Now() time.Time { return f.now }

type memStore struct {
	verifications map[string]api.RealnameVerification
	docHashes     map[string]string
	youthModes    map[string]api.YouthModeRecord
}

func newMemStore() *memStore {
	return &memStore{
		verifications: map[string]api.RealnameVerification{},
		docHashes:     map[string]string{},
		youthModes:    map[string]api.YouthModeRecord{},
	}
}

func (m *memStore) IsYouthModeActive(_ context.Context, accountID string) (bool, error) {
	ym, ok := m.youthModes[accountID]
	return ok && ym.Enabled, nil
}

func (m *memStore) GetPolicySnapshot(_ context.Context, accountID string) (api.PolicySnapshot, error) {
	var snap api.PolicySnapshot
	if v, ok := m.verifications[accountID]; ok {
		cp := v
		snap.Verification = &cp
	}
	if ym, ok := m.youthModes[accountID]; ok {
		cp := ym
		snap.YouthMode = &cp
	}
	return snap, nil
}

func (m *memStore) FindRealnameByAccount(_ context.Context, accountID string) (api.RealnameVerification, bool, error) {
	v, ok := m.verifications[accountID]
	return v, ok, nil
}

func (m *memStore) ExistsDocumentHash(_ context.Context, documentHash string) (bool, error) {
	_, ok := m.docHashes[documentHash]
	return ok, nil
}

func (m *memStore) SaveRealnameVerification(_ context.Context, rec api.RealnameVerification) error {
	if _, exists := m.verifications[rec.AccountID]; exists {
		return api.ErrAlreadyVerified
	}
	if _, exists := m.docHashes[rec.DocumentHash]; exists {
		return api.ErrDocumentAlreadyUsed
	}
	m.verifications[rec.AccountID] = rec
	m.docHashes[rec.DocumentHash] = rec.AccountID
	return nil
}

func (m *memStore) FindYouthMode(_ context.Context, accountID string) (api.YouthModeRecord, bool, error) {
	ym, ok := m.youthModes[accountID]
	return ym, ok, nil
}

func (m *memStore) UpsertYouthMode(_ context.Context, rec api.YouthModeRecord) error {
	m.youthModes[rec.AccountID] = rec
	return nil
}

func (m *memStore) RecordYouthUsage(_ context.Context, accountID, usageDay string, deltaSeconds int, updatedAt int64) (api.YouthModeRecord, bool, error) {
	ym, ok := m.youthModes[accountID]
	if !ok || !ym.Enabled {
		return api.YouthModeRecord{}, false, nil
	}
	if ym.UsageDay == usageDay {
		ym.UsedSecondsToday += deltaSeconds
	} else {
		ym.UsageDay = usageDay
		ym.UsedSecondsToday = deltaSeconds
	}
	ym.UpdatedAt = updatedAt
	m.youthModes[accountID] = ym
	return ym, true, nil
}

func (m *memStore) SetYouthExtension(_ context.Context, accountID string, extendedUntil, updatedAt int64) (api.YouthModeRecord, bool, error) {
	ym, ok := m.youthModes[accountID]
	if !ok || !ym.Enabled {
		return api.YouthModeRecord{}, false, nil
	}
	v := extendedUntil
	ym.ExtendedUntil = &v
	ym.UpdatedAt = updatedAt
	m.youthModes[accountID] = ym
	return ym, true, nil
}

func (m *memStore) DeleteRealname(_ context.Context, accountID string) (bool, error) {
	v, ok := m.verifications[accountID]
	if !ok {
		return false, nil
	}
	delete(m.verifications, accountID)
	delete(m.docHashes, v.DocumentHash)
	return true, nil
}

func (m *memStore) ResetYouthModePin(_ context.Context, accountID string, updatedAt int64) (api.YouthModeRecord, error) {
	ym := m.youthModes[accountID]
	ym.AccountID = accountID
	ym.Enabled = false
	ym.PinHash = ""
	ym.ExtendedUntil = nil
	if ym.CurfewStartHour == 0 && ym.CurfewEndHour == 0 {
		ym.CurfewStartHour = api.DefaultCurfewStartHour
		ym.CurfewEndHour = api.DefaultCurfewEndHour
	}
	if ym.DailyLimitMinutes == 0 {
		ym.DailyLimitMinutes = api.DefaultDailyLimitMinutes
	}
	if ym.Timezone == "" {
		ym.Timezone = api.DefaultTimezone
	}
	ym.UpdatedAt = updatedAt
	m.youthModes[accountID] = ym
	return ym, nil
}

func (m *memStore) DeleteAccountCompliance(_ context.Context, accountID string) error {
	if v, ok := m.verifications[accountID]; ok {
		delete(m.docHashes, v.DocumentHash)
		delete(m.verifications, accountID)
	}
	delete(m.youthModes, accountID)
	return nil
}

// sandboxPRCProvider mirrors the GB 11643-1999 sandbox KYC verification rules locally without cross-leaf imports.
type sandboxPRCProvider struct{ clk clock.Source }

func (p sandboxPRCProvider) Verify(_ context.Context, req realname.Request) (realname.Result, error) {
	docNum := strings.ToUpper(strings.TrimSpace(req.DocumentNumber))
	if req.DocumentType != "national_id" {
		return realname.Result{}, realname.ErrInvalidDocument
	}
	ym, adult, valid := parseTestPRCID(docNum, clock.Now(p.clk))
	if !valid {
		return realname.Result{}, realname.ErrInvalidDocument
	}
	sum := sha256.Sum256([]byte(req.DocumentType + ":" + docNum))
	runes := []rune(strings.TrimSpace(req.FullName))
	maskedName := string(runes[0]) + strings.Repeat("*", len(runes)-1)
	maskedDoc := docNum[:3] + strings.Repeat("*", len(docNum)-7) + docNum[len(docNum)-4:]
	return realname.Result{
		Verified:       true,
		Adult:          adult,
		BirthYearMonth: ym,
		ProviderRef:    "sandbox:" + hex.EncodeToString(sum[:8]),
		MaskedName:     maskedName,
		MaskedDocument: maskedDoc,
	}, nil
}

func makeValidPRCID(prefix17 string) string {
	weights := [17]int{7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2}
	const alphabet = "10X98765432"
	sum := 0
	for i := 0; i < 17; i++ {
		sum += int(prefix17[i]-'0') * weights[i]
	}
	return prefix17 + string(alphabet[sum%11])
}

func parseTestPRCID(id string, now time.Time) (string, bool, bool) {
	if len(id) != 18 {
		return "", false, false
	}
	if makeValidPRCID(id[:17]) != id {
		return "", false, false
	}
	year, errY := strconv.Atoi(id[6:10])
	month, errM := strconv.Atoi(id[10:12])
	day, errD := strconv.Atoi(id[12:14])
	if errY != nil || errM != nil || errD != nil {
		return "", false, false
	}
	today := now.UTC()
	age := today.Year() - year
	if today.Month() < time.Month(month) || (today.Month() == time.Month(month) && today.Day() < day) {
		age--
	}
	return fmt.Sprintf("%04d-%02d", year, month), age >= 18, true
}

type auditRecorder struct{ events []audit.Event }

func (a *auditRecorder) Record(_ context.Context, ev audit.Event) error {
	a.events = append(a.events, ev)
	return nil
}

type denyAdmission struct{}

func (denyAdmission) Begin(context.Context, admission.Class, admission.Subject) (func(), bool) {
	return func() {}, false
}
func (denyAdmission) AllowOrigin(context.Context, admission.Class) bool { return true }

func TestPinArgon2idHashAndVerify(t *testing.T) {
	if ValidPin("123") || ValidPin("1234567") || ValidPin("12ab") {
		t.Fatal("accepted invalid PIN format")
	}
	if !ValidPin("1234") || !ValidPin("987654") {
		t.Fatal("rejected valid PIN format")
	}

	h1, err := HashPin("246810")
	if err != nil {
		t.Fatalf("HashPin: %v", err)
	}
	h2, err := HashPin("246810")
	if err != nil {
		t.Fatalf("HashPin second: %v", err)
	}
	if !strings.HasPrefix(h1, "$argon2id$v=19$") {
		t.Fatalf("unexpected hash format: %q", h1)
	}
	if h1 == h2 {
		t.Fatal("expected random per-hash Argon2id salts")
	}
	if !VerifyPin(h1, "246810") {
		t.Fatal("expected valid PIN verification to succeed")
	}
	if VerifyPin(h1, "246811") || VerifyPin("not-a-hash", "246810") {
		t.Fatal("expected mismatched PIN or malformed hash to fail")
	}
}

func TestInCurfewWrapAroundAndNormal(t *testing.T) {
	for _, tc := range []struct {
		hour, start, end int
		want             bool
	}{
		{21, 22, 6, false},
		{22, 22, 6, true},
		{23, 22, 6, true},
		{0, 22, 6, true},
		{5, 22, 6, true},
		{6, 22, 6, false},
		{14, 22, 6, false},
		{0, 1, 5, false},
		{1, 1, 5, true},
		{4, 1, 5, true},
		{5, 1, 5, false},
		{10, 10, 10, false},
	} {
		if got := InCurfew(tc.hour, tc.start, tc.end); got != tc.want {
			t.Errorf("InCurfew(%d, %d, %d) = %v, want %v", tc.hour, tc.start, tc.end, got, tc.want)
		}
	}
}

func TestEvaluateAccessAgeRatingCurfewQuotaAndExtension(t *testing.T) {
	shanghai, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	clk := &fixedClock{now: time.Date(2026, 6, 15, 14, 0, 0, 0, shanghai)}
	st := newMemStore()
	eval := Evaluator{Store: st, Clock: clk}
	ctx := t.Context()

	// Anonymous access
	dec, err := eval.EvaluateAccess(ctx, nil, access.RatingAll, false)
	if err != nil || !dec.Allowed || dec.YouthOnly {
		t.Fatalf("anonymous all content: %+v err=%v", dec, err)
	}
	dec, err = eval.EvaluateAccess(ctx, nil, access.RatingAdult, false)
	if err != nil || dec.Allowed || dec.Code != "age_restricted" {
		t.Fatalf("anonymous adult content: %+v err=%v", dec, err)
	}

	// Unverified logged-in user
	pUnverified := &access.Principal{AccountID: "acc-unverified"}
	dec, err = eval.EvaluateAccess(ctx, pUnverified, access.RatingAdult, false)
	if err != nil || dec.Allowed || dec.Code != "age_restricted" {
		t.Fatalf("unverified adult content: %+v err=%v", dec, err)
	}

	// Verified minor vs verified adult
	st.verifications["acc-minor"] = api.RealnameVerification{AccountID: "acc-minor", IsAdult: false}
	st.verifications["acc-adult"] = api.RealnameVerification{AccountID: "acc-adult", IsAdult: true}

	dec, err = eval.EvaluateAccess(ctx, &access.Principal{AccountID: "acc-minor"}, access.RatingAdult, false)
	if err != nil || dec.Allowed || dec.Code != "age_restricted" {
		t.Fatalf("minor adult content: %+v err=%v", dec, err)
	}
	dec, err = eval.EvaluateAccess(ctx, &access.Principal{AccountID: "acc-adult"}, access.RatingAdult, false)
	if err != nil || !dec.Allowed || dec.YouthOnly {
		t.Fatalf("adult adult content: %+v err=%v", dec, err)
	}

	// Youth Mode enabled at 14:00 CST (outside 22..6 curfew), under quota
	st.youthModes["acc-youth"] = api.YouthModeRecord{
		AccountID:         "acc-youth",
		Enabled:           true,
		CurfewStartHour:   22,
		CurfewEndHour:     6,
		DailyLimitMinutes: 40,
		UsedSecondsToday:  600,
		UsageDay:          "2026-06-15",
		Timezone:          "Asia/Shanghai",
	}
	pYouth := &access.Principal{AccountID: "acc-youth"}

	dec, err = eval.EvaluateAccess(ctx, pYouth, access.RatingAll, true)
	if err != nil || !dec.Allowed || !dec.YouthOnly {
		t.Fatalf("youth approved all content: %+v err=%v", dec, err)
	}
	dec, err = eval.EvaluateAccess(ctx, pYouth, access.RatingAll, false)
	if err != nil || dec.Allowed || dec.Code != "youth_pool_only" || !dec.YouthOnly {
		t.Fatalf("youth non-approved content: %+v err=%v", dec, err)
	}
	dec, err = eval.EvaluateAccess(ctx, pYouth, access.RatingTeen, true)
	if err != nil || dec.Allowed || dec.Code != "youth_pool_only" || !dec.YouthOnly {
		t.Fatalf("youth teen rating: %+v err=%v", dec, err)
	}

	// Exhaust daily quota (40 min = 2400s)
	ym := st.youthModes["acc-youth"]
	ym.UsedSecondsToday = 2400
	st.youthModes["acc-youth"] = ym
	dec, err = eval.EvaluateAccess(ctx, pYouth, access.RatingAll, true)
	if err != nil || dec.Allowed || dec.Code != "youth_quota_exceeded" || !dec.YouthOnly {
		t.Fatalf("youth quota exceeded: %+v err=%v", dec, err)
	}

	// Next day resets quota evaluation
	clk.now = time.Date(2026, 6, 16, 10, 0, 0, 0, shanghai)
	dec, err = eval.EvaluateAccess(ctx, pYouth, access.RatingAll, true)
	if err != nil || !dec.Allowed || !dec.YouthOnly {
		t.Fatalf("next day youth quota reset: %+v err=%v", dec, err)
	}

	// Inside curfew (23:30 CST)
	clk.now = time.Date(2026, 6, 16, 23, 30, 0, 0, shanghai)
	dec, err = eval.EvaluateAccess(ctx, pYouth, access.RatingAll, true)
	if err != nil || dec.Allowed || dec.Code != "youth_curfew" || !dec.YouthOnly {
		t.Fatalf("youth curfew 23:30: %+v err=%v", dec, err)
	}

	// Guardian temporary extension bypasses curfew
	extUntil := clk.now.Add(30 * time.Minute).UnixMilli()
	ym = st.youthModes["acc-youth"]
	ym.ExtendedUntil = &extUntil
	st.youthModes["acc-youth"] = ym
	dec, err = eval.EvaluateAccess(ctx, pYouth, access.RatingAll, true)
	if err != nil || !dec.Allowed || !dec.YouthOnly {
		t.Fatalf("youth extended bypass curfew: %+v err=%v", dec, err)
	}
}

func TestRealnameKYCAndYouthModeLifecycle(t *testing.T) {
	shanghai, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	clk := &fixedClock{now: time.Date(2026, 6, 15, 14, 0, 0, 0, shanghai)}
	st := newMemStore()
	aud := &auditRecorder{}
	svc := Service{
		Store:    st,
		Realname: sandboxPRCProvider{clk: clk},
		Audit:    aud,
		Clock:    clk,
		Settings: Settings{HashPepper: "unit-test-pepper"},
	}
	ctx := t.Context()

	adultID := makeValidPRCID("11010519950412001")
	minorID := makeValidPRCID("11010520120412001")

	// Verify adult PRC ID
	status, err := svc.VerifyRealname(ctx, "acc-1", VerifyRealnameInput{
		FullName:       "Zhang San",
		DocumentType:   "national_id",
		DocumentNumber: adultID,
	})
	if err != nil {
		t.Fatalf("VerifyRealname adult: %v", err)
	}
	if !status.Verified || !status.Adult || status.BirthYearMonth != "1995-04" {
		t.Fatalf("unexpected adult status: %+v", status)
	}
	// Raw ID must never be stored in persistence record
	stored := st.verifications["acc-1"]
	if strings.Contains(stored.DocumentHash, adultID) || strings.Contains(stored.MaskedDocument, adultID) {
		t.Fatal("raw ID number leaked into stored verification record")
	}
	if stored.DocumentHash != HashDocument("national_id", adultID, "unit-test-pepper") {
		t.Fatal("documentHash mismatch with HMAC-SHA256 pepper")
	}

	// Duplicate account rejected
	if _, err := svc.VerifyRealname(ctx, "acc-1", VerifyRealnameInput{
		FullName: "Zhang San", DocumentType: "national_id", DocumentNumber: adultID,
	}); !errors.Is(err, api.ErrAlreadyVerified) {
		t.Fatalf("expected ErrAlreadyVerified, got %v", err)
	}

	// Duplicate document on another account rejected
	if _, err := svc.VerifyRealname(ctx, "acc-2", VerifyRealnameInput{
		FullName: "Zhang San", DocumentType: "national_id", DocumentNumber: adultID,
	}); !errors.Is(err, api.ErrDocumentAlreadyUsed) {
		t.Fatalf("expected ErrDocumentAlreadyUsed, got %v", err)
	}

	// Minor PRC ID verifies with Adult=false
	minorStatus, err := svc.VerifyRealname(ctx, "acc-minor", VerifyRealnameInput{
		FullName: "Li Si", DocumentType: "national_id", DocumentNumber: minorID,
	})
	if err != nil || !minorStatus.Verified || minorStatus.Adult || minorStatus.BirthYearMonth != "2012-04" {
		t.Fatalf("unexpected minor status: %+v err=%v", minorStatus, err)
	}

	// Rate-limited admission denies verification
	throttledSvc := svc
	throttledSvc.Admission = denyAdmission{}
	var rl RateLimitError
	if _, err := throttledSvc.VerifyRealname(ctx, "acc-3", VerifyRealnameInput{
		FullName: "Wang Wu", DocumentType: "national_id", DocumentNumber: makeValidPRCID("11010519900101001"),
	}); !errors.As(err, &rl) {
		t.Fatalf("expected RateLimitError, got %v", err)
	}

	// Youth Mode enable -> heartbeat -> extend -> disable
	limit := 10
	ymStatus, err := svc.UpdateYouthMode(ctx, "acc-1", UpdateYouthModeInput{
		Enabled:           true,
		Pin:               "135790",
		DailyLimitMinutes: &limit,
		Timezone:          "Asia/Shanghai",
	})
	if err != nil || !ymStatus.Enabled || ymStatus.RemainingSeconds != 600 || ymStatus.Locked {
		t.Fatalf("enable youth mode: %+v err=%v", ymStatus, err)
	}

	// Wrong PIN rejected
	if _, err := svc.UpdateYouthMode(ctx, "acc-1", UpdateYouthModeInput{
		Enabled: false,
		Pin:     "000000",
	}); !errors.Is(err, api.ErrInvalidPin) {
		t.Fatalf("expected ErrInvalidPin, got %v", err)
	}

	// Heartbeat increments usage and locks when quota reached
	if _, err := svc.RecordHeartbeat(ctx, "acc-1", 300); err != nil {
		t.Fatalf("heartbeat 1: %v", err)
	}
	ymStatus, err = svc.RecordHeartbeat(ctx, "acc-1", 300)
	if err != nil || ymStatus.RemainingSeconds != 0 || !ymStatus.Locked || ymStatus.LockReason != "youth_quota_exceeded" {
		t.Fatalf("heartbeat quota lock: %+v err=%v", ymStatus, err)
	}

	// Guardian PIN extension unlocks temporarily
	ymStatus, err = svc.ExtendYouthMode(ctx, "acc-1", "135790", 30)
	if err != nil || ymStatus.Locked || ymStatus.ExtendedUntil == nil {
		t.Fatalf("extend youth mode: %+v err=%v", ymStatus, err)
	}

	// Export must include masked verification + youth settings and NEVER pinHash or documentHash
	exported, err := ExportAccountData(ctx, st, "acc-1")
	if err != nil {
		t.Fatalf("ExportAccountData: %v", err)
	}
	text := string(exported)
	if strings.Contains(text, "argon2id") || strings.Contains(text, stored.DocumentHash) || strings.Contains(text, adultID) {
		t.Fatalf("sensitive material leaked into compliance export: %s", text)
	}
	var parsed map[string]any
	if err := json.Unmarshal(exported, &parsed); err != nil {
		t.Fatalf("exported JSON invalid: %v", err)
	}
	if _, ok := parsed["realnameVerification"]; !ok {
		t.Fatalf("missing realnameVerification in export: %s", text)
	}

	// Disable with correct PIN
	ymStatus, err = svc.UpdateYouthMode(ctx, "acc-1", UpdateYouthModeInput{
		Enabled: false,
		Pin:     "135790",
	})
	if err != nil || ymStatus.Enabled {
		t.Fatalf("disable youth mode: %+v err=%v", ymStatus, err)
	}

	// Verify audit trail recorded actions
	if len(aud.events) == 0 {
		t.Fatal("expected audit events to be recorded")
	}
}
