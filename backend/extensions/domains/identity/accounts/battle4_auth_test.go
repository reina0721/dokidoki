package accounts_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/session"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type battle4Guard struct {
	resolve       func(context.Context, string) (access.Principal, bool, error)
	directResolve func(context.Context, string) (access.Principal, bool, error)
	admin         *access.Principal
}

func (g battle4Guard) principalFromReq(r *http.Request) (*access.Principal, bool) {
	if r.Header.Get("X-Test-Admin") == "1" && g.admin != nil {
		p := *g.admin
		return &p, true
	}
	if authz := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(authz), "bearer ") {
		raw := strings.TrimSpace(authz[len("Bearer "):])
		if raw != "" {
			p, ok, err := g.resolve(r.Context(), raw)
			if err == nil && ok && !p.IsFrozen() {
				p.AuthMethod = access.AuthBearer
				return &p, true
			}
		}
		return nil, false
	}
	c, err := r.Cookie("dokidoki_session")
	if err != nil || c.Value == "" {
		return nil, false
	}
	p, ok, err := g.resolve(r.Context(), c.Value)
	if err != nil || !ok || p.IsFrozen() {
		return nil, false
	}
	p.AuthMethod = access.AuthCookie
	return &p, true
}

func (g battle4Guard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := g.principalFromReq(r)
		next(w, r, p)
	}
}

func (g battle4Guard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := g.principalFromReq(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r, *p)
	}
}

func (g battle4Guard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test-Admin") != "1" || g.admin == nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next(w, r, *g.admin)
	}
}

func (g battle4Guard) RequireBearerOnly(perm string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequirePermission(perm, next)
}

type strictEmailOTPProofs struct {
	mu    sync.Mutex
	codes map[string]string // key: lowerEmailOrUUID + "|" + purpose -> 6-digit code
}

func (p *strictEmailOTPProofs) SetCode(owner, purpose, code string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.codes == nil {
		p.codes = make(map[string]string)
	}
	p.codes[strings.ToLower(strings.TrimSpace(owner))+"|"+purpose] = code
}

func (p *strictEmailOTPProofs) VerifyEmail(_ context.Context, email, code, purpose string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	key := strings.ToLower(strings.TrimSpace(email)) + "|" + purpose
	want, ok := p.codes[key]
	if !ok || want != code {
		return errors.New("invalid email verification code")
	}
	delete(p.codes, key)
	return nil
}

func (p *strictEmailOTPProofs) VerifyAccount(_ context.Context, uuid, _, code, purpose string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	key := strings.ToLower(strings.TrimSpace(uuid)) + "|" + purpose
	want, ok := p.codes[key]
	if !ok || want != code {
		return errors.New("invalid account verification code")
	}
	delete(p.codes, key)
	return nil
}

func (p *strictEmailOTPProofs) VerifyLoginTOTP(context.Context, string, string, string) error {
	return nil
}

type authSessionEnvelope struct {
	Data struct {
		AccountID        string `json:"accountId"`
		UID              int64  `json:"uid"`
		SessionID        string `json:"sessionId"`
		Factor           string `json:"factor"`
		AccessToken      string `json:"accessToken"`
		RefreshToken     string `json:"refreshToken"`
		ExpiresAt        string `json:"expiresAt"`
		RefreshExpiresAt string `json:"refreshExpiresAt"`
	} `json:"data"`
}

func TestBattle4DualModeAuthRefreshReplayOTPAndCascadeRevocation(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.accounts", store.Schema())
	clk := &wave1Clock{now: time.Now().UTC().Truncate(time.Second)}

	storeOut, err := accounts.BindStore(accounts.StoreInputs{
		Store: ds,
		Clock: clk,
	})
	if err != nil {
		t.Fatalf("BindStore: %v", err)
	}

	if ps, ok := storeOut.Credentials.(api.RegistrationPolicyStore); ok {
		if _, err := ps.SetRegistrationPolicy(ctx, api.RegistrationModeOpen, "boot", clk.Now().UnixMilli()); err != nil {
			t.Fatalf("SetRegistrationPolicy: %v", err)
		}
	}

	pw, err := accounts.BindPasswords(accounts.PasswordInputs{
		Settings: accounts.PasswordSettings{MemoryKiB: 1024, Time: 1, Threads: 1, MaxInFlight: 4},
	})
	if err != nil {
		t.Fatalf("BindPasswords: %v", err)
	}

	proofs := &strictEmailOTPProofs{}
	invites := &stubInvitations{valid: map[string]bool{}}
	profiles := &stubProfiles{}
	auditRec := &captureAudit{}
	magic := &stubMagicLink{tokens: map[string]session.MagicLinkResult{}}

	regSvc, err := accounts.BindRegistrationSources(accounts.RegistrationInputs{
		Credentials: storeOut.Credentials,
		Proofs:      proofs,
		Invitations: invites,
		Profiles:    profiles,
		Audit:       auditRec,
		Passwords:   pw,
		Clock:       clk,
	})
	if err != nil {
		t.Fatalf("BindRegistrationSources: %v", err)
	}

	adminPrincipal := &access.Principal{AccountID: "admin-placeholder", UID: 1, SessionID: "admin-sess", AuthMethod: access.AuthCookie}
	guard := battle4Guard{
		resolve:       storeOut.Credentials.ResolveSession,
		directResolve: storeOut.Credentials.ResolveSessionDirect,
		admin:         adminPrincipal,
	}

	routes := wave1Routes{}
	if err := accounts.BindHTTPSources(accounts.HTTPInputs{
		Routes:         routes,
		Registration:   regSvc,
		Credentials:    storeOut.Credentials,
		Proofs:         proofs,
		Guard:          guard,
		Cookies:        wave1Cookies{},
		Responder:      wave1Responder{},
		Audit:          auditRec,
		Passwords:      pw,
		Clock:          clk,
		PeerExtractor:  stubPeerExtractor{},
		UsernameLookup: profiles,
	}); err != nil {
		t.Fatalf("BindHTTPSources: %v", err)
	}
	if err := accounts.BindSecurityHTTP(accounts.SecurityHTTPInputs{
		Routes:         routes,
		Credentials:    storeOut.Credentials,
		Proofs:         proofs,
		Guard:          guard,
		Cookies:        wave1Cookies{},
		Responder:      wave1Responder{},
		Audit:          auditRec,
		Passwords:      pw,
		Clock:          clk,
		PeerExtractor:  stubPeerExtractor{},
		MagicLink:      magic,
		UsernameLookup: profiles,
	}); err != nil {
		t.Fatalf("BindSecurityHTTP: %v", err)
	}

	// Initialize super_admin via POST /api/v1/auth/setup so minActiveSuperAdmins=1 is satisfied.
	setupReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/setup", strings.NewReader(`{"email":"root@dokidoki.example","username":"root","password":"root-password-123"}`))
	setupReq.Header.Set("Content-Type", "application/json")
	setupRec := httptest.NewRecorder()
	routes["POST /api/v1/auth/setup"].ServeHTTP(setupRec, setupReq)
	if setupRec.Code != http.StatusCreated {
		t.Fatalf("setup super_admin failed: %d %s", setupRec.Code, setupRec.Body.String())
	}
	var rootEnv authSessionEnvelope
	_ = json.Unmarshal(setupRec.Body.Bytes(), &rootEnv)
	adminPrincipal.AccountID = rootEnv.Data.AccountID
	adminPrincipal.UID = rootEnv.Data.UID

	callBearerLogin := func(identifier, password, platform, tokenDelivery string) authSessionEnvelope {
		t.Helper()
		payload := map[string]any{"identifier": identifier, "password": password}
		if tokenDelivery != "" {
			payload["tokenDelivery"] = tokenDelivery
		}
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(string(raw)))
		req.Header.Set("Content-Type", "application/json")
		if platform != "" {
			req.Header.Set("X-Client-Platform", platform)
		}
		rec := httptest.NewRecorder()
		routes["POST /api/v1/auth/login"].ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || len(rec.Result().Cookies()) != 0 {
			t.Fatalf("bearer login failed: status=%d cookies=%v body=%s", rec.Code, rec.Result().Cookies(), rec.Body.String())
		}
		var env authSessionEnvelope
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("decode bearer login: %v", err)
		}
		if env.Data.AccessToken == "" || env.Data.RefreshToken == "" {
			t.Fatalf("missing bearer tokens: %+v", env.Data)
		}
		return env
	}

	expectRefreshRejected := func(refreshToken string, wantStatus int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", strings.NewReader(`{"refreshToken":"`+refreshToken+`"}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		routes["POST /api/v1/auth/refresh"].ServeHTTP(rec, req)
		if rec.Code != wantStatus {
			t.Fatalf("expected refresh status %d, got %d (%s)", wantStatus, rec.Code, rec.Body.String())
		}
	}

	// 1. Default Browser Cookie Registration: 30d Set-Cookie emitted, NO raw tokens in JSON body!
	proofs.SetCode("web@dokidoki.example", "registration", "111222")
	webRegReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"email":"web@dokidoki.example","username":"webuser","password":"password-12345","verificationCode":"111222"}`))
	webRegReq.Header.Set("Content-Type", "application/json")
	webRegRec := httptest.NewRecorder()
	routes["POST /api/v1/auth/register"].ServeHTTP(webRegRec, webRegReq)
	if webRegRec.Code != http.StatusCreated {
		t.Fatalf("web register failed: %d %s", webRegRec.Code, webRegRec.Body.String())
	}
	if len(webRegRec.Result().Cookies()) != 1 || webRegRec.Result().Cookies()[0].Name != "dokidoki_session" {
		t.Fatalf("expected 1 dokidoki_session cookie in default web mode, got %v", webRegRec.Result().Cookies())
	}
	var webEnv authSessionEnvelope
	if err := json.Unmarshal(webRegRec.Body.Bytes(), &webEnv); err != nil {
		t.Fatalf("decode web register body: %v", err)
	}
	if webEnv.Data.AccessToken != "" || webEnv.Data.RefreshToken != "" || webEnv.Data.RefreshExpiresAt != "" {
		t.Fatalf("browser cookie mode leaked bearer fields: %+v", webEnv.Data)
	}

	// 2. Native Android Bearer Registration (via X-Client-Platform: Android):
	//    - NO Set-Cookie emitted!
	//    - Returns 30m accessToken + 90d refreshToken!
	//    - Normal 30m accessToken resolves via ResolveSession, but MUST BE REJECTED by DirectSessionResolver (RequireBearerOnly)!
	proofs.SetCode("mobile@dokidoki.example", "registration", "333444")
	mobRegReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"email":"mobile@dokidoki.example","username":"mobileuser","password":"password-12345","verificationCode":"333444","deviceFingerprint":"android-pixel-9"}`))
	mobRegReq.Header.Set("Content-Type", "application/json")
	mobRegReq.Header.Set("X-Client-Platform", "Android")
	mobRegRec := httptest.NewRecorder()
	routes["POST /api/v1/auth/register"].ServeHTTP(mobRegRec, mobRegReq)
	if mobRegRec.Code != http.StatusCreated {
		t.Fatalf("mobile bearer register failed: %d %s", mobRegRec.Code, mobRegRec.Body.String())
	}
	if len(mobRegRec.Result().Cookies()) != 0 {
		t.Fatalf("bearer delivery mode must NOT emit Set-Cookie, got %v", mobRegRec.Result().Cookies())
	}
	var mobEnv authSessionEnvelope
	if err := json.Unmarshal(mobRegRec.Body.Bytes(), &mobEnv); err != nil {
		t.Fatalf("decode mobile register body: %v", err)
	}
	if mobEnv.Data.AccessToken == "" || mobEnv.Data.RefreshToken == "" {
		t.Fatalf("expected accessToken and refreshToken in bearer mode, got %+v", mobEnv.Data)
	}
	wantAccessExp := clk.Now().Add(30 * time.Minute).UTC().Format(time.RFC3339)
	wantRefreshExp := clk.Now().Add(90 * 24 * time.Hour).UTC().Format(time.RFC3339)
	if mobEnv.Data.ExpiresAt != wantAccessExp || mobEnv.Data.RefreshExpiresAt != wantRefreshExp {
		t.Fatalf("unexpected TTLs: expiresAt=%q (want %q), refreshExpiresAt=%q (want %q)", mobEnv.Data.ExpiresAt, wantAccessExp, mobEnv.Data.RefreshExpiresAt, wantRefreshExp)
	}

	if p, ok, err := storeOut.Credentials.ResolveSession(ctx, mobEnv.Data.AccessToken); err != nil || !ok || p.AccountID != mobEnv.Data.AccountID {
		t.Fatalf("ResolveSession failed for 30m bearer accessToken: p=%+v ok=%v err=%v", p, ok, err)
	}
	if _, ok, err := storeOut.Credentials.ResolveSessionDirect(ctx, mobEnv.Data.AccessToken); err != nil || ok {
		t.Fatalf("DirectSessionResolver (RequireBearerOnly) MUST reject normal 30m bearer accessToken! ok=%v err=%v", ok, err)
	}

	// 3. Unknown tokenDelivery value must return 422!
	badTDReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"identifier":"mobileuser","password":"password-12345","tokenDelivery":"jwt"}`))
	badTDReq.Header.Set("Content-Type", "application/json")
	badTDRec := httptest.NewRecorder()
	routes["POST /api/v1/auth/login"].ServeHTTP(badTDRec, badTDReq)
	if badTDRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for unknown tokenDelivery, got %d %s", badTDRec.Code, badTDRec.Body.String())
	}

	// 4. POST /api/v1/auth/refresh rotates refresh token, invalidates old accessToken, and detects stolen token replay!
	oldAccess1 := mobEnv.Data.AccessToken
	oldRefresh1 := mobEnv.Data.RefreshToken

	clk.Advance(25 * time.Minute)
	refReq1 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", strings.NewReader(`{"refreshToken":"`+oldRefresh1+`","deviceFingerprint":"android-pixel-9"}`))
	refReq1.Header.Set("Content-Type", "application/json")
	refRec1 := httptest.NewRecorder()
	routes["POST /api/v1/auth/refresh"].ServeHTTP(refRec1, refReq1)
	if refRec1.Code != http.StatusOK || refRec1.Header().Get("Cache-Control") != "no-store" || len(refRec1.Result().Cookies()) != 0 {
		t.Fatalf("refresh 1 failed: status=%d cc=%q cookies=%v body=%s", refRec1.Code, refRec1.Header().Get("Cache-Control"), refRec1.Result().Cookies(), refRec1.Body.String())
	}
	var refEnv1 authSessionEnvelope
	if err := json.Unmarshal(refRec1.Body.Bytes(), &refEnv1); err != nil {
		t.Fatalf("decode refresh 1: %v", err)
	}
	if refEnv1.Data.AccessToken == "" || refEnv1.Data.AccessToken == oldAccess1 || refEnv1.Data.RefreshToken == "" || refEnv1.Data.RefreshToken == oldRefresh1 || refEnv1.Data.SessionID != mobEnv.Data.SessionID {
		t.Fatalf("refresh did not rotate tokens cleanly: %+v", refEnv1.Data)
	}
	if _, ok, _ := storeOut.Credentials.ResolveSession(ctx, refEnv1.Data.AccessToken); !ok {
		t.Fatal("expected rotated accessToken2 to resolve")
	}
	if _, ok, _ := storeOut.Credentials.ResolveSession(ctx, oldAccess1); ok {
		t.Fatal("expected oldAccess1 to be invalidated after refresh rotation")
	}

	// Stolen refresh token REPLAY: attacker presents already-consumed oldRefresh1!
	clk.Advance(1 * time.Minute)
	replayReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", strings.NewReader(`{"refreshToken":"`+oldRefresh1+`"}`))
	replayReq.Header.Set("Content-Type", "application/json")
	replayRec := httptest.NewRecorder()
	routes["POST /api/v1/auth/refresh"].ServeHTTP(replayRec, replayReq)
	if replayRec.Code != http.StatusUnauthorized || !strings.Contains(replayRec.Body.String(), "accounts.invalid_refresh_token") {
		t.Fatalf("expected 401 accounts.invalid_refresh_token on replay, got %d %s", replayRec.Code, replayRec.Body.String())
	}
	if !auditRec.HasAction("accounts.refresh_token.replay_revoked") {
		t.Fatalf("expected audit event accounts.refresh_token.replay_revoked on stolen token replay")
	}
	if _, ok, _ := storeOut.Credentials.ResolveSession(ctx, refEnv1.Data.AccessToken); ok {
		t.Fatal("compromised family's active accessToken2 MUST be revoked immediately on replay")
	}
	expectRefreshRejected(refEnv1.Data.RefreshToken, http.StatusUnauthorized)

	// 5. In-App 6-Digit Email OTP Passwordless Sign-In (POST /api/v1/auth/magic-link/verify with {email, code}):
	//    - Both cookie mode and bearer mode (desktop/ios/native/tokenDelivery="bearer")
	//    - Anti-enumeration: wrong code and unregistered email return identical 401 accounts.email_code_invalid!
	//    - Mutually exclusive validation: passing both token & email/code or neither returns 422!
	for _, badBody := range []string{
		`{}`,
		`{"token":"tok","email":"mobile@dokidoki.example","code":"123456"}`,
		`{"email":"mobile@dokidoki.example"}`,
		`{"code":"123456"}`,
		`{"email":"not-an-email","code":"123456"}`,
		`{"email":"mobile@dokidoki.example","code":"12345"}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/magic-link/verify", strings.NewReader(badBody))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		routes["POST /api/v1/auth/magic-link/verify"].ServeHTTP(rec, req)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422 for malformed magic-link/verify body %s, got %d %s", badBody, rec.Code, rec.Body.String())
		}
	}

	// Wrong code -> 401 accounts.email_code_invalid; unregistered email with valid OTP -> same 401 accounts.email_code_invalid!
	proofs.SetCode("nobody@dokidoki.example", "login", "654321")
	for _, body := range []string{
		`{"email":"mobile@dokidoki.example","code":"000000"}`,
		`{"email":"nobody@dokidoki.example","code":"654321"}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/magic-link/verify", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		routes["POST /api/v1/auth/magic-link/verify"].ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "accounts.email_code_invalid") {
			t.Fatalf("expected 401 accounts.email_code_invalid for %s, got %d %s", body, rec.Code, rec.Body.String())
		}
	}

	// Valid 6-digit email OTP sign-in in Desktop Bearer mode!
	proofs.SetCode("mobile@dokidoki.example", "login", "789012")
	otpBearerReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/magic-link/verify", strings.NewReader(`{"email":"mobile@dokidoki.example","code":"789012","deviceFingerprint":"tauri-desktop"}`))
	otpBearerReq.Header.Set("Content-Type", "application/json")
	otpBearerReq.Header.Set("X-Client-Platform", "desktop")
	otpBearerRec := httptest.NewRecorder()
	routes["POST /api/v1/auth/magic-link/verify"].ServeHTTP(otpBearerRec, otpBearerReq)
	if otpBearerRec.Code != http.StatusOK || len(otpBearerRec.Result().Cookies()) != 0 {
		t.Fatalf("email OTP bearer login failed: status=%d cookies=%v body=%s", otpBearerRec.Code, otpBearerRec.Result().Cookies(), otpBearerRec.Body.String())
	}
	var otpEnv authSessionEnvelope
	_ = json.Unmarshal(otpBearerRec.Body.Bytes(), &otpEnv)
	if otpEnv.Data.Factor != "email" || otpEnv.Data.AccessToken == "" || otpEnv.Data.RefreshToken == "" {
		t.Fatalf("unexpected email OTP bearer response: %+v", otpEnv.Data)
	}

	// Valid 6-digit email OTP sign-in in Web Cookie mode!
	proofs.SetCode("web@dokidoki.example", "login", "890123")
	otpWebReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/magic-link/verify", strings.NewReader(`{"email":"web@dokidoki.example","code":"890123"}`))
	otpWebReq.Header.Set("Content-Type", "application/json")
	otpWebRec := httptest.NewRecorder()
	routes["POST /api/v1/auth/magic-link/verify"].ServeHTTP(otpWebRec, otpWebReq)
	if otpWebRec.Code != http.StatusOK || len(otpWebRec.Result().Cookies()) != 1 {
		t.Fatalf("email OTP web cookie login failed: status=%d cookies=%v body=%s", otpWebRec.Code, otpWebRec.Result().Cookies(), otpWebRec.Body.String())
	}

	// 6. Cascade Revocation Checks:
	// 6a. Bearer Logout (with optional refreshToken body) revokes session + refresh token family and emits NO Set-Cookie.
	logoutReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", strings.NewReader(`{"refreshToken":"`+otpEnv.Data.RefreshToken+`"}`))
	logoutReq.Header.Set("Content-Type", "application/json")
	logoutReq.Header.Set("Authorization", "Bearer "+otpEnv.Data.AccessToken)
	logoutRec := httptest.NewRecorder()
	routes["POST /api/v1/auth/logout"].ServeHTTP(logoutRec, logoutReq)
	if logoutRec.Code != http.StatusNoContent || len(logoutRec.Result().Cookies()) != 0 {
		t.Fatalf("bearer logout failed: status=%d cookies=%v", logoutRec.Code, logoutRec.Result().Cookies())
	}
	expectRefreshRejected(otpEnv.Data.RefreshToken, http.StatusUnauthorized)

	// 6b. DELETE /api/v1/me/sessions/{sessionId} & POST /api/v1/auth/logout-all?keepCurrent=true
	devA := callBearerLogin("mobileuser", "password-12345", "ios", "")
	devB := callBearerLogin("mobileuser", "password-12345", "", "bearer")
	devC := callBearerLogin("mobileuser", "password-12345", "native", "")

	revDevBReq := httptest.NewRequest(http.MethodDelete, "/api/v1/me/sessions/"+devB.Data.SessionID, nil)
	revDevBReq.SetPathValue("sessionId", devB.Data.SessionID)
	revDevBReq.Header.Set("Authorization", "Bearer "+devA.Data.AccessToken)
	revDevBRec := httptest.NewRecorder()
	routes["DELETE /api/v1/me/sessions/{sessionId}"].ServeHTTP(revDevBRec, revDevBReq)
	if revDevBRec.Code != http.StatusNoContent {
		t.Fatalf("DELETE /me/sessions/{id} failed: %d", revDevBRec.Code)
	}
	expectRefreshRejected(devB.Data.RefreshToken, http.StatusUnauthorized)

	// logout-all?keepCurrent=true from devA revokes devC's refresh token while keeping devA's refresh token valid!
	logoutOthersReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout-all?keepCurrent=true", nil)
	logoutOthersReq.Header.Set("Authorization", "Bearer "+devA.Data.AccessToken)
	logoutOthersRec := httptest.NewRecorder()
	routes["POST /api/v1/auth/logout-all"].ServeHTTP(logoutOthersRec, logoutOthersReq)
	if logoutOthersRec.Code != http.StatusNoContent {
		t.Fatalf("logout-all?keepCurrent=true failed: %d", logoutOthersRec.Code)
	}
	expectRefreshRejected(devC.Data.RefreshToken, http.StatusUnauthorized)

	// devA's refresh token still rotates!
	devARefReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", strings.NewReader(`{"refreshToken":"`+devA.Data.RefreshToken+`"}`))
	devARefReq.Header.Set("Content-Type", "application/json")
	devARefRec := httptest.NewRecorder()
	routes["POST /api/v1/auth/refresh"].ServeHTTP(devARefRec, devARefReq)
	if devARefRec.Code != http.StatusOK {
		t.Fatalf("expected kept current session devA refresh to succeed, got %d %s", devARefRec.Code, devARefRec.Body.String())
	}
	_ = json.Unmarshal(devARefRec.Body.Bytes(), &devA)

	// 6c. Password Change revokes other devices' refresh tokens; Password Reset revokes ALL refresh tokens!
	devD := callBearerLogin("mobileuser", "password-12345", "android", "")
	proofs.SetCode(mobEnv.Data.AccountID, "update-password", "456789")
	pwChangeReq := httptest.NewRequest(http.MethodPatch, "/api/v1/me/password", strings.NewReader(`{"oldPassword":"password-12345","newPassword":"password-67890","verificationCode":"456789"}`))
	pwChangeReq.Header.Set("Content-Type", "application/json")
	pwChangeReq.Header.Set("Authorization", "Bearer "+devA.Data.AccessToken)
	pwChangeRec := httptest.NewRecorder()
	routes["PATCH /api/v1/me/password"].ServeHTTP(pwChangeRec, pwChangeReq)
	if pwChangeRec.Code != http.StatusOK {
		t.Fatalf("password change failed: %d %s", pwChangeRec.Code, pwChangeRec.Body.String())
	}
	expectRefreshRejected(devD.Data.RefreshToken, http.StatusUnauthorized)

	proofs.SetCode("mobile@dokidoki.example", "forgot-password", "987654")
	pwResetReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/password-reset", strings.NewReader(`{"email":"mobile@dokidoki.example","newPassword":"password-12345","verificationCode":"987654"}`))
	pwResetReq.Header.Set("Content-Type", "application/json")
	pwResetRec := httptest.NewRecorder()
	routes["POST /api/v1/auth/password-reset"].ServeHTTP(pwResetRec, pwResetReq)
	if pwResetRec.Code != http.StatusOK {
		t.Fatalf("password reset failed: %d %s", pwResetRec.Code, pwResetRec.Body.String())
	}
	expectRefreshRejected(devA.Data.RefreshToken, http.StatusUnauthorized)

	// 6d. Deactivation revokes refresh tokens; CancelDeactivation in Bearer mode restores account & issues bearer tokens!
	devE := callBearerLogin("mobileuser", "password-12345", "android", "")
	deactReq := httptest.NewRequest(http.MethodPost, "/api/v1/me/deactivation", strings.NewReader(`{"password":"password-12345","coolingOffDays":14}`))
	deactReq.Header.Set("Content-Type", "application/json")
	deactReq.Header.Set("Authorization", "Bearer "+devE.Data.AccessToken)
	deactRec := httptest.NewRecorder()
	routes["POST /api/v1/me/deactivation"].ServeHTTP(deactRec, deactReq)
	if deactRec.Code != http.StatusOK {
		t.Fatalf("deactivation failed: %d %s", deactRec.Code, deactRec.Body.String())
	}
	expectRefreshRejected(devE.Data.RefreshToken, http.StatusUnauthorized)

	cancelDeactReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/deactivation/cancel", strings.NewReader(`{"identifier":"mobileuser","password":"password-12345","tokenDelivery":"bearer"}`))
	cancelDeactReq.Header.Set("Content-Type", "application/json")
	cancelDeactRec := httptest.NewRecorder()
	routes["POST /api/v1/auth/deactivation/cancel"].ServeHTTP(cancelDeactRec, cancelDeactReq)
	if cancelDeactRec.Code != http.StatusOK || len(cancelDeactRec.Result().Cookies()) != 0 {
		t.Fatalf("cancel deactivation bearer failed: %d %s", cancelDeactRec.Code, cancelDeactRec.Body.String())
	}
	var restoredEnv authSessionEnvelope
	_ = json.Unmarshal(cancelDeactRec.Body.Bytes(), &restoredEnv)
	if restoredEnv.Data.AccessToken == "" || restoredEnv.Data.RefreshToken == "" {
		t.Fatalf("expected bearer tokens on cancelDeactivation, got %+v", restoredEnv.Data)
	}

	// 6e. Admin Account Ban and Memorialization revoke refresh tokens and reject refresh!
	uidStr := fmt.Sprintf("%d", mobEnv.Data.UID)
	banReq := httptest.NewRequest(http.MethodPut, "/api/v1/admin/users/"+uidStr+"/restriction", strings.NewReader(`{"state":"banned","reason":"compromised"}`))
	banReq.SetPathValue("uid", uidStr)
	banReq.Header.Set("Content-Type", "application/json")
	banReq.Header.Set("X-Test-Admin", "1")
	banRec := httptest.NewRecorder()
	routes["PUT /api/v1/admin/users/{uid}/restriction"].ServeHTTP(banRec, banReq)
	if banRec.Code != http.StatusOK {
		t.Fatalf("admin ban failed: %d %s", banRec.Code, banRec.Body.String())
	}
	expectRefreshRejected(restoredEnv.Data.RefreshToken, http.StatusUnauthorized)

	unbanReq := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/users/"+uidStr+"/restriction", nil)
	unbanReq.SetPathValue("uid", uidStr)
	unbanReq.Header.Set("X-Test-Admin", "1")
	unbanRec := httptest.NewRecorder()
	routes["DELETE /api/v1/admin/users/{uid}/restriction"].ServeHTTP(unbanRec, unbanReq)
	if unbanRec.Code != http.StatusOK {
		t.Fatalf("admin unban failed: %d %s", unbanRec.Code, unbanRec.Body.String())
	}

	devF := callBearerLogin("mobileuser", "password-12345", "desktop", "")
	memReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/users/"+uidStr+"/memorialize", strings.NewReader(`{"reason":"verified memorial","commentPolicy":"closed"}`))
	memReq.SetPathValue("uid", uidStr)
	memReq.Header.Set("Content-Type", "application/json")
	memReq.Header.Set("X-Test-Admin", "1")
	memRec := httptest.NewRecorder()
	routes["POST /api/v1/admin/users/{uid}/memorialize"].ServeHTTP(memRec, memReq)
	if memRec.Code != http.StatusOK {
		t.Fatalf("admin memorialize failed: %d %s", memRec.Code, memRec.Body.String())
	}
	expectRefreshRejected(devF.Data.RefreshToken, http.StatusUnauthorized)
}
