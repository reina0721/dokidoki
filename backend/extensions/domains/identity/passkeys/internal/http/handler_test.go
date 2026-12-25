package httpapi

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/internal/contributions"
)

type testClock struct {
	mu  sync.RWMutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.now
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

type testGuard struct {
	mu sync.RWMutex
	p  access.Principal
}

func (g *testGuard) Set(p access.Principal) {
	g.mu.Lock()
	g.p = p
	g.mu.Unlock()
}

func (g *testGuard) current() access.Principal {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.p
}

func (g *testGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.current()) }
}

func (g *testGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.current()) }
}

func (g *testGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.current()) }
}

func (g *testGuard) RequireBearerOnly(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.current()) }
}

type testCookies struct {
	mu     sync.Mutex
	tokens []string
	ttls   []time.Duration
}

func (c *testCookies) SetSession(w http.ResponseWriter, rawToken string, ttl time.Duration) {
	c.mu.Lock()
	c.tokens = append(c.tokens, rawToken)
	c.ttls = append(c.ttls, ttl)
	c.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "dokidoki_session", Value: rawToken, HttpOnly: true, Path: "/"})
}

type testResponder struct{}

func (testResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}

func (testResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}

func (testResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (testResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message}})
}

func (testResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type testAudit struct {
	mu     sync.Mutex
	events []audit.Event
}

func (a *testAudit) Record(_ context.Context, ev audit.Event) error {
	a.mu.Lock()
	a.events = append(a.events, ev)
	a.mu.Unlock()
	return nil
}

type testAdmission struct {
	mu         sync.Mutex
	denyOrigin bool
	denyRate   bool
}

func (a *testAdmission) Begin(_ context.Context, _ admission.Class, _ admission.Subject) (func(), bool) {
	a.mu.Lock()
	deny := a.denyRate
	a.mu.Unlock()
	if deny {
		return func() {}, false
	}
	return func() {}, true
}

func (a *testAdmission) AllowOrigin(_ context.Context, _ admission.Class) bool {
	a.mu.Lock()
	deny := a.denyOrigin
	a.mu.Unlock()
	return !deny
}

type testRuntimeCfg struct {
	mu  sync.RWMutex
	raw []byte
}

func (r *testRuntimeCfg) Set(raw string) {
	r.mu.Lock()
	r.raw = []byte(raw)
	r.mu.Unlock()
}

func (r *testRuntimeCfg) GetRaw(_ context.Context, _ string) ([]byte, int64, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.raw) == 0 {
		return nil, 0, false, nil
	}
	return slices.Clone(r.raw), 1, true, nil
}

type testPeer struct{}

func (testPeer) ClientIP(_ *http.Request) (netip.Addr, bool) {
	return netip.MustParseAddr("203.0.113.45"), true
}

func (testPeer) SanitizeIP(addr netip.Addr) string {
	return geoip.SanitizeAddr(addr)
}

type testGeoIP struct{}

func (testGeoIP) LookupIP(_ context.Context, _ netip.Addr, _ []string) (geoip.Location, bool, error) {
	return geoip.Location{CountryCode: "JP", CountryName: "Japan", RegionName: "Tokyo", CityName: "Shibuya"}, true, nil
}

type testAccountDirectory struct {
	accounts map[string]api.AccountSummary
}

func (d *testAccountDirectory) ByAccountID(_ context.Context, accountID string) (api.AccountSummary, bool, error) {
	acct, ok := d.accounts[accountID]
	return acct, ok, nil
}

type testSessionIssuer struct {
	mu                sync.Mutex
	byIdent           map[string]api.IdentifierAccount
	nextResult        api.SessionIssueResult
	nextElevateResult api.SessionIssueResult
	lastInput         api.SessionIssueInput
	lastElevateInput  api.SessionIssueInput
	issueCalled       int
	elevateCalled     int
}

func (s *testSessionIssuer) IssueVerifiedSession(_ context.Context, in api.SessionIssueInput) (api.SessionIssueResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastInput = in
	s.issueCalled++
	return s.nextResult, nil
}

func (s *testSessionIssuer) IssueElevatedSession(_ context.Context, in api.SessionIssueInput) (api.SessionIssueResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastElevateInput = in
	s.elevateCalled++
	if s.nextElevateResult.Decision != "" {
		return s.nextElevateResult, nil
	}
	return s.nextResult, nil
}

func (s *testSessionIssuer) LookupByIdentifier(_ context.Context, identifier string) (api.IdentifierAccount, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	acct, ok := s.byIdent[strings.ToLower(strings.TrimSpace(identifier))]
	return acct, ok, nil
}

type memPasskeyStore struct {
	mu         sync.Mutex
	seq        int
	creds      map[string]api.CredentialRecord
	challenges map[string]api.ChallengeRecord
}

func newMemPasskeyStore() *memPasskeyStore {
	return &memPasskeyStore{
		creds:      make(map[string]api.CredentialRecord),
		challenges: make(map[string]api.ChallengeRecord),
	}
}

func (s *memPasskeyStore) CreateChallenge(_ context.Context, kind, accountID, sessionDataJSON string, expiresAt time.Time, nowMillis int64) (api.ChallengeRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	id := fmt.Sprintf("ch-%d", s.seq)
	rec := api.ChallengeRecord{
		ChallengeID:     id,
		Kind:            kind,
		AccountID:       accountID,
		SessionDataJSON: sessionDataJSON,
		ExpiresAt:       expiresAt.UTC(),
		Used:            false,
		CreatedAt:       nowMillis,
	}
	s.challenges[id] = rec
	return rec, nil
}

func (s *memPasskeyStore) ConsumeChallenge(_ context.Context, challengeID, kind, expectedAccountID string, now time.Time) (api.ChallengeRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.challenges[challengeID]
	if !ok || rec.Used || rec.Kind != kind || !rec.ExpiresAt.After(now.UTC()) {
		return api.ChallengeRecord{}, api.ErrChallengeInvalid
	}
	if expectedAccountID != "" && rec.AccountID != expectedAccountID {
		return api.ChallengeRecord{}, api.ErrChallengeInvalid
	}
	rec.Used = true
	s.challenges[challengeID] = rec
	return rec, nil
}

func (s *memPasskeyStore) CreateCredential(_ context.Context, in api.CreateCredentialInput) (api.CredentialRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.creds[in.Credential.CredentialID]; exists {
		return api.CredentialRecord{}, api.ErrDuplicateCredential
	}
	cnt := 0
	for _, c := range s.creds {
		if c.AccountID == in.Credential.AccountID {
			cnt++
		}
	}
	if in.MaxPerUser > 0 && cnt >= in.MaxPerUser {
		return api.CredentialRecord{}, api.ErrLimitReached
	}
	cp := in.Credential
	cp.RawID = slices.Clone(in.Credential.RawID)
	cp.PublicKey = slices.Clone(in.Credential.PublicKey)
	cp.Transports = slices.Clone(in.Credential.Transports)
	s.creds[cp.CredentialID] = cp
	return cp, nil
}

func (s *memPasskeyStore) ListCredentialsByAccount(_ context.Context, accountID string) ([]api.CredentialRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.CredentialRecord
	for _, c := range s.creds {
		if c.AccountID == accountID {
			out = append(out, c)
		}
	}
	return out, nil
}

func (s *memPasskeyStore) FindCredentialByID(_ context.Context, credentialID string) (api.CredentialRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.creds[credentialID]
	return c, ok, nil
}

func (s *memPasskeyStore) RenameCredential(_ context.Context, accountID, credentialID, label string) (api.CredentialRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.creds[credentialID]
	if !ok || c.AccountID != accountID {
		return api.CredentialRecord{}, api.ErrNotFound
	}
	c.Label = label
	s.creds[credentialID] = c
	return c, nil
}

func (s *memPasskeyStore) DeleteCredential(_ context.Context, accountID, credentialID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.creds[credentialID]
	if !ok || c.AccountID != accountID {
		return api.ErrNotFound
	}
	delete(s.creds, credentialID)
	return nil
}

func (s *memPasskeyStore) RecordAssertion(_ context.Context, update api.AssertionUpdate) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.creds[update.CredentialID]
	if !ok {
		return api.ErrNotFound
	}
	c.SignCount = update.SignCount
	c.CloneWarning = update.CloneWarning
	c.BackupState = update.BackupState
	c.UserPresent = update.UserPresent
	c.UserVerified = update.UserVerified
	if update.LastUsedAt > 0 {
		c.LastUsedAt = update.LastUsedAt
	}
	s.creds[update.CredentialID] = c
	return nil
}

func (s *memPasskeyStore) ExportAccountData(ctx context.Context, accountID string) ([]api.CredentialRecord, error) {
	return s.ListCredentialsByAccount(ctx, accountID)
}

func (s *memPasskeyStore) CleanupAccountData(_ context.Context, accountID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, c := range s.creds {
		if c.AccountID == accountID {
			delete(s.creds, id)
		}
	}
	for id, ch := range s.challenges {
		if ch.AccountID == accountID {
			delete(s.challenges, id)
		}
	}
	return nil
}

type routeMux struct{ mux *http.ServeMux }

func (m routeMux) AddRoute(rt transport.Route) error {
	m.mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	return nil
}

// Synthetic FIDO2 P-256 authenticator for end-to-end HTTP ceremony testing.
type httpSynthAuth struct {
	key        *ecdsa.PrivateKey
	credID     []byte
	signCount  uint32
	userHandle []byte
	rpID       string
	origin     string
}

func newHTTPSynthAuth(t *testing.T, rpID, origin, accountID string) *httpSynthAuth {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	credID := make([]byte, 24)
	if _, err := rand.Read(credID); err != nil {
		t.Fatal(err)
	}
	return &httpSynthAuth{
		key:        key,
		credID:     credID,
		signCount:  1,
		userHandle: []byte(accountID),
		rpID:       rpID,
		origin:     origin,
	}
}

func (a *httpSynthAuth) buildAttestationJSON(t *testing.T, publicKeyJSON json.RawMessage) json.RawMessage {
	t.Helper()
	var opts struct {
		Challenge string `json:"challenge"`
	}
	if err := json.Unmarshal(publicKeyJSON, &opts); err != nil {
		t.Fatalf("decode publicKey options: %v", err)
	}
	clientData, _ := json.Marshal(map[string]any{
		"type":        "webauthn.create",
		"challenge":   opts.Challenge,
		"origin":      a.origin,
		"crossOrigin": false,
	})
	xBytes, yBytes := make([]byte, 32), make([]byte, 32)
	a.key.PublicKey.X.FillBytes(xBytes)
	a.key.PublicKey.Y.FillBytes(yBytes)
	coseKey := []byte{0xa5, 0x01, 0x02, 0x03, 0x26, 0x20, 0x01, 0x21, 0x58, 0x20}
	coseKey = append(coseKey, xBytes...)
	coseKey = append(coseKey, 0x22, 0x58, 0x20)
	coseKey = append(coseKey, yBytes...)

	rpHash := sha256.Sum256([]byte(a.rpID))
	authData := make([]byte, 0, 37+16+2+len(a.credID)+len(coseKey))
	authData = append(authData, rpHash[:]...)
	authData = append(authData, 0x5d) // UP|UV|BE|BS|AT
	var cnt [4]byte
	binary.BigEndian.PutUint32(cnt[:], a.signCount)
	authData = append(authData, cnt[:]...)
	authData = append(authData, make([]byte, 16)...)
	var idLen [2]byte
	binary.BigEndian.PutUint16(idLen[:], uint16(len(a.credID)))
	authData = append(authData, idLen[:]...)
	authData = append(authData, a.credID...)
	authData = append(authData, coseKey...)

	attObj := []byte{0xa3, 0x63, 'f', 'm', 't', 0x64, 'n', 'o', 'n', 'e', 0x67, 'a', 't', 't', 'S', 't', 'm', 't', 0xa0, 0x68, 'a', 'u', 't', 'h', 'D', 'a', 't', 'a'}
	if len(authData) < 256 {
		attObj = append(attObj, 0x58, byte(len(authData)))
	} else {
		attObj = append(attObj, 0x59, byte(len(authData)>>8), byte(len(authData)))
	}
	attObj = append(attObj, authData...)

	b64 := base64.RawURLEncoding.EncodeToString
	raw, _ := json.Marshal(map[string]any{
		"id":    b64(a.credID),
		"rawId": b64(a.credID),
		"type":  "public-key",
		"response": map[string]any{
			"clientDataJSON":    b64(clientData),
			"attestationObject": b64(attObj),
			"transports":        []string{"internal"},
		},
	})
	return raw
}

func (a *httpSynthAuth) buildAssertionJSON(t *testing.T, publicKeyJSON json.RawMessage, nextCount uint32, includeHandle bool) json.RawMessage {
	t.Helper()
	var opts struct {
		Challenge string `json:"challenge"`
	}
	if err := json.Unmarshal(publicKeyJSON, &opts); err != nil {
		t.Fatalf("decode login options: %v", err)
	}
	clientData, _ := json.Marshal(map[string]any{
		"type":        "webauthn.get",
		"challenge":   opts.Challenge,
		"origin":      a.origin,
		"crossOrigin": false,
	})
	a.signCount = nextCount
	rpHash := sha256.Sum256([]byte(a.rpID))
	authData := make([]byte, 0, 37)
	authData = append(authData, rpHash[:]...)
	authData = append(authData, 0x1d) // UP|UV|BE|BS
	var cnt [4]byte
	binary.BigEndian.PutUint32(cnt[:], a.signCount)
	authData = append(authData, cnt[:]...)

	cHash := sha256.Sum256(clientData)
	signed := append(append([]byte{}, authData...), cHash[:]...)
	digest := sha256.Sum256(signed)
	sig, err := ecdsa.SignASN1(rand.Reader, a.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.RawURLEncoding.EncodeToString
	resp := map[string]any{
		"clientDataJSON":    b64(clientData),
		"authenticatorData": b64(authData),
		"signature":         b64(sig),
	}
	if includeHandle {
		resp["userHandle"] = b64(a.userHandle)
	}
	raw, _ := json.Marshal(map[string]any{
		"id":       b64(a.credID),
		"rawId":    b64(a.credID),
		"type":     "public-key",
		"response": resp,
	})
	return raw
}

func TestPasskeysHTTPFullCeremonyLifecycleCloneProtectionAndExport(t *testing.T) {
	baseTime := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	clk := &testClock{now: baseTime}
	st := newMemPasskeyStore()
	aud := &testAudit{}
	cookies := &testCookies{}
	adm := &testAdmission{}
	rtCfg := &testRuntimeCfg{}
	guard := &testGuard{}
	guard.Set(access.Principal{AccountID: "acct-1", UID: 1001, AuthMethod: access.AuthCookie, SessionID: "sess-0"})

	issuer := &testSessionIssuer{
		byIdent: map[string]api.IdentifierAccount{
			"alice@dokidoki.example": {AccountID: "acct-1", UID: 1001, Email: "alice@dokidoki.example"},
		},
		nextResult: api.SessionIssueResult{
			Decision:  api.SessionDecisionAuthenticated,
			AccountID: "acct-1",
			UID:       1001,
			SessionID: "sess-passkey-1",
			RawToken:  "raw-session-token-1",
			ExpiresAt: baseTime.Add(30 * 24 * time.Hour).UnixMilli(),
		},
	}
	acctDir := &testAccountDirectory{
		accounts: map[string]api.AccountSummary{
			"acct-1": {AccountID: "acct-1", UID: 1001, Email: "alice@dokidoki.example"},
		},
	}

	mux := http.NewServeMux()
	h := Handlers{
		Static: config.StaticSettings{
			Environment: "prod",
			RPID:        "dokidoki.example",
			RPOrigins:   []string{"https://dokidoki.example"},
			RPName:      "DokiDoki",
		},
		Store:         st,
		SessionIssuer: issuer,
		Accounts:      acctDir,
		RuntimeCfg:    rtCfg,
		Guard:         guard,
		Cookies:       cookies,
		Responder:     testResponder{},
		PeerExtractor: testPeer{},
		GeoIP:         testGeoIP{},
		Audit:         aud,
		Admission:     adm,
		Clock:         clk,
	}
	if err := h.Register(routeMux{mux: mux}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	auth := newHTTPSynthAuth(t, "dokidoki.example", "https://dokidoki.example", "acct-1")

	// 1. Register begin
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/me/passkeys/register/begin", nil))
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("register/begin failed: status=%d cache=%q body=%s", w.Code, w.Header().Get("Cache-Control"), w.Body.String())
	}
	var regBeginEnv struct {
		Data beginCeremonyResponse `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &regBeginEnv); err != nil {
		t.Fatalf("decode register/begin: %v", err)
	}
	attJSON := auth.buildAttestationJSON(t, regBeginEnv.Data.PublicKey)

	// 2. Register finish -> 201 Created + audit
	finishPayload, _ := json.Marshal(map[string]any{
		"challengeId": regBeginEnv.Data.ChallengeID,
		"label":       "MacBook Touch ID",
		"credential":  attJSON,
	})
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/me/passkeys/register/finish", bytes.NewReader(finishPayload)))
	if w.Code != http.StatusCreated {
		t.Fatalf("register/finish failed: status=%d body=%s", w.Code, w.Body.String())
	}
	var createdEnv struct {
		Data passkeyItemDTO `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &createdEnv); err != nil {
		t.Fatalf("decode register/finish: %v", err)
	}
	credID := createdEnv.Data.CredentialID
	if credID == "" || createdEnv.Data.Label != "MacBook Touch ID" {
		t.Fatalf("unexpected created passkey: %+v", createdEnv.Data)
	}

	// 3. Replay registration challenge -> 400 passkeys.challenge_invalid
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/me/passkeys/register/finish", bytes.NewReader(finishPayload)))
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "passkeys.challenge_invalid") {
		t.Fatalf("expected challenge_invalid on replay, got status=%d body=%s", w.Code, w.Body.String())
	}

	// 4. List passkeys -> NEVER leaks raw publicKey bytes
	savedCred, _, _ := st.FindCredentialByID(t.Context(), credID)
	pubKeyB64 := base64.StdEncoding.EncodeToString(savedCred.PublicKey)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/me/passkeys", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), credID) {
		t.Fatalf("GET /api/v1/me/passkeys failed: status=%d body=%s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), pubKeyB64) || strings.Contains(w.Body.String(), `"publicKey"`) {
		t.Fatalf("list leaked raw publicKey: %s", w.Body.String())
	}

	// 5. Rename passkey (valid + invalid label)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPatch, "/api/v1/me/passkeys/"+credID, bytes.NewBufferString(`{"label":"   "}`)))
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "passkeys.invalid_label") {
		t.Fatalf("expected invalid_label 422, got status=%d body=%s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPatch, "/api/v1/me/passkeys/"+credID, bytes.NewBufferString(`{"label":"Work Laptop Key"}`)))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Work Laptop Key") {
		t.Fatalf("rename failed: status=%d body=%s", w.Code, w.Body.String())
	}

	// 6. Non-discoverable login with identifier (signCount 1 -> 2)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/login/begin", bytes.NewBufferString(`{"identifier":"alice@dokidoki.example"}`)))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "allowCredentials") {
		t.Fatalf("non-discoverable login/begin failed: status=%d body=%s", w.Code, w.Body.String())
	}
	var loginBeginEnv struct {
		Data beginCeremonyResponse `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &loginBeginEnv)
	assert1 := auth.buildAssertionJSON(t, loginBeginEnv.Data.PublicKey, 2, false)
	loginFinishBody, _ := json.Marshal(map[string]any{
		"challengeId":       loginBeginEnv.Data.ChallengeID,
		"credential":        assert1,
		"deviceFingerprint": "fp-test-1",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/login/finish", bytes.NewReader(loginFinishBody))
	req.Header.Set("User-Agent", "DokiTest/1.0")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("non-discoverable login/finish failed: status=%d body=%s", w.Code, w.Body.String())
	}
	if len(cookies.tokens) != 1 || cookies.tokens[0] != "raw-session-token-1" {
		t.Fatalf("expected dokidoki_session cookie set, got %v", cookies.tokens)
	}
	if issuer.lastInput.Factor != "passkey" || issuer.lastInput.Meta.GeoCountry != "JP" || issuer.lastInput.Meta.DeviceFingerprint != "fp-test-1" {
		t.Fatalf("unexpected SessionIssueInput: %+v", issuer.lastInput)
	}

	// 7. Replay login challenge -> 400 passkeys.challenge_invalid
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/login/finish", bytes.NewReader(loginFinishBody)))
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "passkeys.challenge_invalid") {
		t.Fatalf("expected challenge_invalid on login replay, got status=%d body=%s", w.Code, w.Body.String())
	}

	// 8. Discoverable / usernameless login (signCount 2 -> 3)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/login/begin", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("discoverable login/begin failed: status=%d body=%s", w.Code, w.Body.String())
	}
	var discBeginEnv struct {
		Data beginCeremonyResponse `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &discBeginEnv)
	assert2 := auth.buildAssertionJSON(t, discBeginEnv.Data.PublicKey, 3, true)
	discFinishBody, _ := json.Marshal(map[string]any{
		"challengeId": discBeginEnv.Data.ChallengeID,
		"credential":  assert2,
	})
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/login/finish", bytes.NewReader(discFinishBody)))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"factor":"passkey"`) || !strings.Contains(w.Body.String(), credID) {
		t.Fatalf("discoverable login/finish failed: status=%d body=%s", w.Code, w.Body.String())
	}

	// 8b. Step-up elevation via Passkey (elevate/begin -> elevate/finish):
	//     - Cross-ceremony replay (login challenge sent to elevate/finish) must fail 400 passkeys.challenge_invalid!
	//     - Cross-account replay (acct-2 attempting to consume acct-1's elevate challenge) must fail 400 passkeys.challenge_invalid!
	//     - Valid assertion mints 15-minute elevated Bearer token (201 Created) via IssueElevatedSession WITHOUT touching Set-Cookie!
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/login/begin", bytes.NewBufferString(`{"identifier":"alice@dokidoki.example"}`)))
	var crossLoginEnv struct {
		Data beginCeremonyResponse `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &crossLoginEnv)
	crossAssert := auth.buildAssertionJSON(t, crossLoginEnv.Data.PublicKey, 4, false)
	crossBody, _ := json.Marshal(map[string]any{"challengeId": crossLoginEnv.Data.ChallengeID, "credential": crossAssert})
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/elevate/finish", bytes.NewReader(crossBody)))
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "passkeys.challenge_invalid") {
		t.Fatalf("expected cross-ceremony login->elevate replay to fail 400 challenge_invalid, got status=%d body=%s", w.Code, w.Body.String())
	}

	// Account with zero registered passkeys calling elevate/begin -> 404 passkeys.no_credentials
	guard.Set(access.Principal{AccountID: "acct-no-passkey", UID: 2002, AuthMethod: access.AuthCookie, SessionID: "sess-2"})
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/elevate/begin", nil))
	if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "passkeys.no_credentials") {
		t.Fatalf("expected 404 passkeys.no_credentials on elevate/begin without passkeys, got status=%d body=%s", w.Code, w.Body.String())
	}
	guard.Set(access.Principal{AccountID: "acct-1", UID: 1001, AuthMethod: access.AuthCookie, SessionID: "sess-0"})

	// Cross-account challenge binding: acct-1 begins elevation, acct-2 tries to finish it -> 400 challenge_invalid
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/elevate/begin", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("elevate/begin failed: status=%d body=%s", w.Code, w.Body.String())
	}
	var hijackedElevEnv struct {
		Data beginCeremonyResponse `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &hijackedElevEnv)
	hijackAssert := auth.buildAssertionJSON(t, hijackedElevEnv.Data.PublicKey, 4, false)
	hijackBody, _ := json.Marshal(map[string]any{"challengeId": hijackedElevEnv.Data.ChallengeID, "credential": hijackAssert})
	guard.Set(access.Principal{AccountID: "acct-2", UID: 2002, AuthMethod: access.AuthCookie, SessionID: "sess-2"})
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/elevate/finish", bytes.NewReader(hijackBody)))
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "passkeys.challenge_invalid") {
		t.Fatalf("expected cross-account elevate/finish to fail 400 challenge_invalid, got status=%d body=%s", w.Code, w.Body.String())
	}
	guard.Set(access.Principal{AccountID: "acct-1", UID: 1001, AuthMethod: access.AuthCookie, SessionID: "sess-0"})

	// Happy-path Passkey step-up elevation for passwordless / passkey admin (signCount 3 -> 4)
	cookiesBeforeElevate := len(cookies.tokens)
	issuer.nextElevateResult = api.SessionIssueResult{
		Decision:  api.SessionDecisionAuthenticated,
		AccountID: "acct-1",
		UID:       1001,
		SessionID: "sess-elevated-passkey-1",
		RawToken:  "elevated-bearer-passkey-token-1",
		ExpiresAt: baseTime.Add(15 * time.Minute).UnixMilli(),
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/elevate/begin", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "allowCredentials") {
		t.Fatalf("elevate/begin failed: status=%d body=%s", w.Code, w.Body.String())
	}
	var elevBeginEnv struct {
		Data beginCeremonyResponse `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &elevBeginEnv)
	elevAssert := auth.buildAssertionJSON(t, elevBeginEnv.Data.PublicKey, 4, false)
	elevFinishBody, _ := json.Marshal(map[string]any{
		"challengeId":       elevBeginEnv.Data.ChallengeID,
		"credential":        elevAssert,
		"deviceFingerprint": "fp-admin-passkey",
	})
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/elevate/finish", bytes.NewReader(elevFinishBody)))
	if w.Code != http.StatusCreated || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Set-Cookie") != "" {
		t.Fatalf("elevate/finish failed: status=%d set-cookie=%q body=%s", w.Code, w.Header().Get("Set-Cookie"), w.Body.String())
	}
	if len(cookies.tokens) != cookiesBeforeElevate {
		t.Fatalf("elevate/finish must NEVER overwrite dokidoki_session cookie: before=%d after=%d", cookiesBeforeElevate, len(cookies.tokens))
	}
	var elevRespEnv struct {
		Data elevatedSessionData `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &elevRespEnv); err != nil {
		t.Fatalf("decode elevate/finish: %v", err)
	}
	if elevRespEnv.Data.BearerToken != "elevated-bearer-passkey-token-1" ||
		elevRespEnv.Data.TTLSeconds != 900 ||
		elevRespEnv.Data.Factor != "passkey" ||
		elevRespEnv.Data.CredentialID != credID ||
		issuer.elevateCalled != 1 ||
		issuer.lastElevateInput.Meta.DeviceFingerprint != "fp-admin-passkey" {
		t.Fatalf("unexpected elevate/finish payload: %+v elevateCalled=%d", elevRespEnv.Data, issuer.elevateCalled)
	}
	issuer.nextElevateResult = api.SessionIssueResult{}

	// 9. Clone warning (signCount regresses 4 -> 2) -> 403 passkeys.cloned_credential + audit + NO session issued
	prevIssues := issuer.issueCalled
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/login/begin", nil))
	var cloneBeginEnv struct {
		Data beginCeremonyResponse `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &cloneBeginEnv)
	cloneAssert := auth.buildAssertionJSON(t, cloneBeginEnv.Data.PublicKey, 2, true)
	cloneBody, _ := json.Marshal(map[string]any{
		"challengeId": cloneBeginEnv.Data.ChallengeID,
		"credential":  cloneAssert,
	})
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/login/finish", bytes.NewReader(cloneBody)))
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "passkeys.cloned_credential") {
		t.Fatalf("expected 403 passkeys.cloned_credential, got status=%d body=%s", w.Code, w.Body.String())
	}
	if issuer.issueCalled != prevIssues {
		t.Fatal("cloned credential must not invoke IssueVerifiedSession")
	}
	flagged, _, _ := st.FindCredentialByID(t.Context(), credID)
	if !flagged.CloneWarning {
		t.Fatal("expected cloneWarning=true persisted on credential")
	}
	// Reset cloneWarning so we can test account status mappings with advancing signCount.
	flagged.CloneWarning = false
	st.mu.Lock()
	st.creds[credID] = flagged
	st.mu.Unlock()

	// 10. Account banned / banned_until / memorialized / deactivating decision mapping
	untilMs := baseTime.Add(48 * time.Hour).UnixMilli()
	for idx, tc := range []struct {
		decision string
		until    *int64
		wantCode string
	}{
		{api.SessionDecisionAccountBanned, nil, "passkeys.account_banned"},
		{api.SessionDecisionAccountBanned, &untilMs, "passkeys.account_banned_until"},
		{api.SessionDecisionAccountMemorialized, nil, "passkeys.account_memorialized"},
		{api.SessionDecisionAccountDeactivating, nil, "passkeys.account_deactivating"},
	} {
		issuer.nextResult = api.SessionIssueResult{Decision: tc.decision, BannedUntil: tc.until}
		w = httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/login/begin", nil))
		var env struct {
			Data beginCeremonyResponse `json:"data"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &env)
		asrt := auth.buildAssertionJSON(t, env.Data.PublicKey, uint32(10+idx), true)
		body, _ := json.Marshal(map[string]any{"challengeId": env.Data.ChallengeID, "credential": asrt})
		w = httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/login/finish", bytes.NewReader(body)))
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), tc.wantCode) {
			t.Fatalf("decision %s: expected 403 %s, got status=%d body=%s", tc.decision, tc.wantCode, w.Code, w.Body.String())
		}
	}

	// 10b. Native/Desktop Bearer passkey login (X-Client-Platform: android & tokenDelivery validation):
	//      - Unknown tokenDelivery returns 422 BEFORE consuming the challenge!
	//      - Valid bearer passkey login forwards TokenDelivery/ClientPlatform, suppresses Set-Cookie, and returns accessToken + refreshToken!
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/login/begin", nil))
	var bearerBeginEnv struct {
		Data beginCeremonyResponse `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &bearerBeginEnv)
	assertBearer := auth.buildAssertionJSON(t, bearerBeginEnv.Data.PublicKey, 15, true)

	badBearerBody, _ := json.Marshal(map[string]any{
		"challengeId":   bearerBeginEnv.Data.ChallengeID,
		"credential":    assertBearer,
		"tokenDelivery": "unknown-mode",
	})
	wBadTD := httptest.NewRecorder()
	mux.ServeHTTP(wBadTD, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/login/finish", bytes.NewReader(badBearerBody)))
	if wBadTD.Code != http.StatusUnprocessableEntity || !strings.Contains(wBadTD.Body.String(), "passkeys.invalid_token_delivery") {
		t.Fatalf("expected 422 passkeys.invalid_token_delivery, got %d %s", wBadTD.Code, wBadTD.Body.String())
	}

	prevCookieCount := len(cookies.tokens)
	issuer.nextResult = api.SessionIssueResult{
		Decision:         api.SessionDecisionAuthenticated,
		AccountID:        "acct-1",
		UID:              1001,
		SessionID:        "sess-native-pk-1",
		RawToken:         "pk-access-30m",
		ExpiresAt:        clk.Now().Add(30 * time.Minute).UnixMilli(),
		RefreshToken:     "pk-refresh-90d",
		RefreshExpiresAt: clk.Now().Add(90 * 24 * time.Hour).UnixMilli(),
	}
	goodBearerBody, _ := json.Marshal(map[string]any{
		"challengeId":   bearerBeginEnv.Data.ChallengeID,
		"credential":    assertBearer,
		"tokenDelivery": "bearer",
	})
	reqBearer := httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/login/finish", bytes.NewReader(goodBearerBody))
	reqBearer.Header.Set("X-Client-Platform", "android")
	wGoodTD := httptest.NewRecorder()
	mux.ServeHTTP(wGoodTD, reqBearer)
	if wGoodTD.Code != http.StatusOK {
		t.Fatalf("bearer passkey login/finish failed: %d %s", wGoodTD.Code, wGoodTD.Body.String())
	}
	if len(cookies.tokens) != prevCookieCount {
		t.Fatalf("bearer passkey login must NOT emit Set-Cookie, cookie count %d -> %d", prevCookieCount, len(cookies.tokens))
	}
	if issuer.lastInput.TokenDelivery != "bearer" || issuer.lastInput.ClientPlatform != "android" {
		t.Fatalf("expected TokenDelivery/ClientPlatform forwarded, got %+v", issuer.lastInput)
	}
	if !strings.Contains(wGoodTD.Body.String(), `"accessToken":"pk-access-30m"`) || !strings.Contains(wGoodTD.Body.String(), `"refreshToken":"pk-refresh-90d"`) || !strings.Contains(wGoodTD.Body.String(), `"refreshExpiresAt":`) {
		t.Fatalf("expected bearer tokens in passkey response, got %s", wGoodTD.Body.String())
	}

	// 11. Policies: discoverable disabled, PAT forbidden on writes, origin denied, rate limit, feature disabled
	rtCfg.Set(`{"allowDiscoverableLogin":false}`)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/login/begin", nil))
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "passkeys.discoverable_disabled") {
		t.Fatalf("expected discoverable_disabled 403, got status=%d body=%s", w.Code, w.Body.String())
	}

	rtCfg.Set(`{"enabled":false}`)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/me/passkeys/register/begin", nil))
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "passkeys.disabled") {
		t.Fatalf("expected disabled 403, got status=%d body=%s", w.Code, w.Body.String())
	}
	rtCfg.Set(`{"enabled":true,"allowDiscoverableLogin":true,"maxCredentialsPerAccount":1}`)

	// Quota reached (already has 1 credential)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/me/passkeys/register/begin", nil))
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "passkeys.limit_reached") {
		t.Fatalf("expected limit_reached 409, got status=%d body=%s", w.Code, w.Body.String())
	}

	// PAT rejected on writes
	guard.Set(access.Principal{AccountID: "acct-1", UID: 1001, AuthMethod: access.AuthPAT, TokenID: "pat-1"})
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/me/passkeys/"+credID, nil))
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "passkeys.session_required") {
		t.Fatalf("expected session_required 403 for PAT, got status=%d body=%s", w.Code, w.Body.String())
	}
	guard.Set(access.Principal{AccountID: "acct-1", UID: 1001, AuthMethod: access.AuthCookie, SessionID: "sess-0"})

	// Origin denied & rate limited on public login
	adm.denyOrigin = true
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/login/begin", nil))
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "passkeys.origin_denied") {
		t.Fatalf("expected origin_denied 403, got status=%d body=%s", w.Code, w.Body.String())
	}
	adm.denyOrigin = false
	adm.denyRate = true
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/login/begin", nil))
	if w.Code != http.StatusTooManyRequests || !strings.Contains(w.Body.String(), "passkeys.rate_limited") {
		t.Fatalf("expected rate_limited 429, got status=%d body=%s", w.Code, w.Body.String())
	}
	adm.denyRate = false

	// Unknown identifier -> 404 passkeys.no_credentials
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/passkeys/login/begin", bytes.NewBufferString(`{"identifier":"nobody@dokidoki.example"}`)))
	if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "passkeys.no_credentials") {
		t.Fatalf("expected no_credentials 404, got status=%d body=%s", w.Code, w.Body.String())
	}

	// 12. Data export never leaks publicKey/rawId bytes
	expSrc := contributions.NewExportSource(st)
	exported, err := expSrc.Export(t.Context(), "acct-1")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if !strings.Contains(string(exported), credID) || strings.Contains(string(exported), pubKeyB64) || strings.Contains(string(exported), `"publicKey"`) {
		t.Fatalf("unexpected export output: %s", string(exported))
	}

	// 13. Delete passkey -> 204 + audit; second delete -> 404 passkeys.not_found
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/me/passkeys/"+credID, nil))
	if w.Code != http.StatusNoContent {
		t.Fatalf("DELETE failed: status=%d body=%s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/me/passkeys/"+credID, nil))
	if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "passkeys.not_found") {
		t.Fatalf("expected not_found 404 on repeat delete, got status=%d body=%s", w.Code, w.Body.String())
	}

	// 14. Account cleanup removes credentials and challenges
	_, _ = st.CreateCredential(t.Context(), api.CreateCredentialInput{Credential: savedCred})
	_, _ = st.CreateChallenge(t.Context(), api.ChallengeKindRegistration, "acct-1", `{}`, baseTime.Add(time.Minute), baseTime.UnixMilli())
	cleanup := contributions.NewCleanupHook(st)
	if err := cleanup.AnonymizeAccount(t.Context(), "acct-1"); err != nil {
		t.Fatalf("AnonymizeAccount: %v", err)
	}
	rem, _ := st.ListCredentialsByAccount(t.Context(), "acct-1")
	if len(rem) != 0 {
		t.Fatalf("expected 0 credentials after cleanup, got %d", len(rem))
	}
	if len(aud.events) < 4 {
		t.Fatalf("expected register, login, clone_warning, and delete audit events; got %d", len(aud.events))
	}
}
