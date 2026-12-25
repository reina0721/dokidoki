package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/checkout"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type muxRoutes struct {
	mux    *http.ServeMux
	routes map[string]transport.Route
}

func newMuxRoutes() *muxRoutes {
	return &muxRoutes{mux: http.NewServeMux(), routes: map[string]transport.Route{}}
}

func (m *muxRoutes) AddRoute(rt transport.Route) error {
	m.routes[rt.ID] = rt
	m.mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	return nil
}

type fakeClock struct{ t time.Time }

func (c fakeClock) Now() time.Time { return c.t }

type fakeGuard struct {
	mu          sync.Mutex
	principal   *access.Principal
	bearerOnly  bool
	permissions map[string]bool
}

func (g *fakeGuard) setUser(p *access.Principal, bearerOnly bool, perms ...string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.principal = p
	g.bearerOnly = bearerOnly
	g.permissions = map[string]bool{}
	for _, perm := range perms {
		g.permissions[perm] = true
	}
}

func (g *fakeGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		p := g.principal
		g.mu.Unlock()
		next(w, r, p)
	}
}

func (g *fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		p := g.principal
		g.mu.Unlock()
		if p == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r, *p)
	}
}

func (g *fakeGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(next)
}

func (g *fakeGuard) RequirePermission(perm string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		p := g.principal
		okPerm := g.permissions[perm]
		g.mu.Unlock()
		if p == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !okPerm {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next(w, r, *p)
	}
}

func (g *fakeGuard) RequireBearerOnly(perm string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		p := g.principal
		bearer := g.bearerOnly
		okPerm := g.permissions[perm]
		g.mu.Unlock()
		if p == nil || !bearer {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !okPerm {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next(w, r, *p)
	}
}

type stubResponder struct{}

func (stubResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}

func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}

func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{
		Error: transport.ErrorBody{
			Code:    spec.Code,
			Message: spec.Message,
			Details: spec.Details,
		},
	})
}

func (stubResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type stubAccounts struct {
	byUID  map[int64]AccountSummary
	byAcct map[string]AccountSummary
}

func (a stubAccounts) ByAccountID(_ context.Context, id string) (AccountSummary, bool, error) {
	v, ok := a.byAcct[id]
	return v, ok, nil
}
func (a stubAccounts) ByUID(_ context.Context, uid int64) (AccountSummary, bool, error) {
	v, ok := a.byUID[uid]
	return v, ok, nil
}
func (a stubAccounts) BatchByAccountIDs(_ context.Context, ids []string) (map[string]AccountSummary, error) {
	out := map[string]AccountSummary{}
	for _, id := range ids {
		if v, ok := a.byAcct[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}
func (a stubAccounts) BatchByUIDs(_ context.Context, uids []int64) (map[int64]AccountSummary, error) {
	out := map[int64]AccountSummary{}
	for _, id := range uids {
		if v, ok := a.byUID[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}

type stubProfiles struct {
	cards map[string]ProfileCard
}

func (p stubProfiles) BatchByAccountIDs(_ context.Context, ids []string) (map[string]ProfileCard, error) {
	out := map[string]ProfileCard{}
	for _, id := range ids {
		if c, ok := p.cards[id]; ok {
			out[id] = c
		}
	}
	return out, nil
}
func (p stubProfiles) BatchByUIDs(_ context.Context, _ []int64) (map[int64]ProfileCard, error) {
	return nil, nil
}

type captureAudit struct {
	mu     sync.Mutex
	events []audit.Event
}

func (a *captureAudit) Record(_ context.Context, ev audit.Event) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, ev)
	return nil
}

type stubCfg struct{ raw []byte }

func (r stubCfg) GetRaw(_ context.Context, _ string) ([]byte, int64, bool, error) {
	return r.raw, 1, len(r.raw) > 0, nil
}

func doJSON(t *testing.T, mux *http.ServeMux, method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		switch b := body.(type) {
		case []byte:
			buf.Write(b)
		case string:
			buf.WriteString(b)
		default:
			if err := json.NewEncoder(&buf).Encode(body); err != nil {
				t.Fatal(err)
			}
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestHTTPEndToEndAllTwentySixRoutes(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.monetization", store.Schema())
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	secret := "whsec_http_integration_test"
	rtCfg := stubCfg{raw: []byte(`{"callbackSignatureRequired":true,"callbackSecretKey":"` + secret + `","incentivePoolCentsPerPeriod":10000}`)}

	st := store.New(ds, store.Dependencies{
		RuntimeCfg: rtCfg,
		Clock:      fakeClock{t: now},
	})
	adapter := &checkout.Adapter{RuntimeCfg: rtCfg, Clock: fakeClock{t: now}}
	accts := stubAccounts{
		byUID: map[int64]AccountSummary{
			1001: {AccountID: "acct-buyer", UID: 1001},
			2001: {AccountID: "acct-creator", UID: 2001},
			2002: {AccountID: "acct-co", UID: 2002},
		},
		byAcct: map[string]AccountSummary{
			"acct-buyer":   {AccountID: "acct-buyer", UID: 1001},
			"acct-creator": {AccountID: "acct-creator", UID: 2001},
			"acct-co":      {AccountID: "acct-co", UID: 2002},
		},
	}
	profiles := stubProfiles{cards: map[string]ProfileCard{
		"acct-buyer":   {AccountID: "acct-buyer", UID: 1001, Username: "alice", Nickname: "Alice", Avatar: "/a.png"},
		"acct-creator": {AccountID: "acct-creator", UID: 2001, Username: "bob", Nickname: "Bob", Avatar: "/b.png"},
	}}
	guard := &fakeGuard{}
	aud := &captureAudit{}
	routes := newMuxRoutes()

	if err := (Handlers{
		Store:      st,
		Checkout:   adapter,
		Accounts:   accts,
		Profiles:   profiles,
		RuntimeCfg: rtCfg,
		Guard:      guard,
		Responder:  stubResponder{},
		Audit:      aud,
		Clock:      fakeClock{t: now},
	}).Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes.routes) != 33 {
		t.Fatalf("expected 33 HTTP routes registered, got %d", len(routes.routes))
	}

	admin := &access.Principal{AccountID: "acct-admin", UID: 1}
	buyer := &access.Principal{AccountID: "acct-buyer", UID: 1001}
	creator := &access.Principal{AccountID: "acct-creator", UID: 2001}
	coCreator := &access.Principal{AccountID: "acct-co", UID: 2002}

	// 1. Admin wallet credit requires RequireBearerOnly + permission.
	guard.setUser(admin, false, PermWalletWrite)
	rec := doJSON(t, routes.mux, http.MethodPost, "/api/v1/admin/commerce/wallets/1001/credit", map[string]any{
		"amountCents": 10000, "currency": "CNY", "idempotencyKey": "http-topup-1",
	}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when non-bearer hits RequireBearerOnly credit, got %d", rec.Code)
	}
	guard.setUser(admin, true, PermWalletWrite)
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/admin/commerce/wallets/1001/credit", map[string]any{
		"amountCents": 10000, "currency": "CNY", "idempotencyKey": "http-topup-1",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin credit failed: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Buyer checks wallet.
	guard.setUser(buyer, false)
	rec = doJSON(t, routes.mux, http.MethodGet, "/api/v1/me/commerce/wallet", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get wallet failed: %d %s", rec.Code, rec.Body.String())
	}
	var walletEnv struct {
		Data WalletPageData `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &walletEnv); err != nil || walletEnv.Data.Wallet.BalanceCents != 10000 || len(walletEnv.Data.Entries) != 1 {
		t.Fatalf("unexpected wallet payload: %+v err=%v", walletEnv, err)
	}

	// 3. Co-creator split agreement handshake (7000 / 3000) on video "vid-http".
	guard.setUser(creator, false)
	rec = doJSON(t, routes.mux, http.MethodPut, "/api/v1/creator/works/video/vid-http/split-agreement", map[string]any{
		"rules": []map[string]any{
			{"uid": 2001, "role": "host", "shareBps": 7000},
			{"uid": 2002, "role": "editor", "shareBps": 3000},
		},
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("propose split failed: %d %s", rec.Code, rec.Body.String())
	}
	var agEnv struct {
		Data SplitAgreementData `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &agEnv)
	if agEnv.Data.Status != api.SplitStatusPendingAcceptance {
		t.Fatalf("expected pending_acceptance, got %+v", agEnv.Data)
	}

	// Co-creator accepts via respond endpoint.
	guard.setUser(coCreator, false)
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/me/split-agreements/"+agEnv.Data.AgreementID+"/respond", map[string]any{
		"action": "accept",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("respond split failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, routes.mux, http.MethodGet, "/api/v1/creator/works/video/vid-http/split-agreement", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get work split failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, routes.mux, http.MethodGet, "/api/v1/me/split-agreements", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list my split agreements failed: %d %s", rec.Code, rec.Body.String())
	}

	// 4. Charging (wallet mode + callback mode with HMAC signature verification) & thank-you boards.
	guard.setUser(buyer, false)
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/monetization/charges", map[string]any{
		"recipientUid": 2001, "workKind": "video", "workId": "vid-http", "amountCents": 1000,
		"payMode": "wallet", "message": "Awesome!", "idempotencyKey": "http-chg-1",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("wallet charge failed: %d %s", rec.Code, rec.Body.String())
	}
	var chgEnv struct {
		Data CreateChargeData `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &chgEnv)
	if !chgEnv.Data.Charge.SplitApplied || chgEnv.Data.BuyerBalanceAfter != 9000 {
		t.Fatalf("unexpected wallet charge response: %+v", chgEnv.Data)
	}
	rec = doJSON(t, routes.mux, http.MethodGet, "/api/v1/monetization/charges/"+chgEnv.Data.Charge.OrderID, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get charge failed: %d %s", rec.Code, rec.Body.String())
	}

	// Callback mode charge -> unsigned callback rejected (401) -> signed callback settles (200).
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/monetization/charges", map[string]any{
		"recipientUid": 2001, "amountCents": 2000, "payMode": "callback", "anonymous": true, "idempotencyKey": "http-chg-cb",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("callback charge creation failed: %d %s", rec.Code, rec.Body.String())
	}
	var cbChgEnv struct {
		Data CreateChargeData `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &cbChgEnv)
	cbBody, _ := json.Marshal(map[string]any{
		"orderId":     cbChgEnv.Data.Charge.OrderID,
		"eventId":     "evt-http-1",
		"status":      "paid",
		"amountCents": 2000,
		"currency":    "CNY",
	})
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/commerce/payments/callback", cbBody, map[string]string{
		checkout.HeaderPaymentSignature: "bad-sig",
		checkout.HeaderPaymentTimestamp: strconv.FormatInt(now.Unix(), 10),
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on bad callback sig, got %d %s", rec.Code, rec.Body.String())
	}
	tsStr := strconv.FormatInt(now.Unix(), 10)
	goodSig := checkout.SignCallbackPayload(secret, tsStr, cbBody)
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/commerce/payments/callback", cbBody, map[string]string{
		checkout.HeaderPaymentSignature: goodSig,
		checkout.HeaderPaymentTimestamp: tsStr,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("signed callback failed: %d %s", rec.Code, rec.Body.String())
	}

	// Creator & work thank-you boards hydrate Alice and redact anonymous supporter.
	guard.setUser(nil, false)
	rec = doJSON(t, routes.mux, http.MethodGet, "/api/v1/monetization/creators/2001/thank-you-board?period=all_time", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("creator board failed: %d %s", rec.Code, rec.Body.String())
	}
	var boardEnv struct {
		Data ThankYouBoardData `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &boardEnv)
	if len(boardEnv.Data.Items) != 2 || !boardEnv.Data.Items[0].Anonymous || boardEnv.Data.Items[1].Nickname != "Alice" {
		t.Fatalf("unexpected creator thank-you board: %+v", boardEnv.Data)
	}
	rec = doJSON(t, routes.mux, http.MethodGet, "/api/v1/monetization/works/video/vid-http/thank-you-board?period=monthly&month=2026-12", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("work board failed: %d %s", rec.Code, rec.Body.String())
	}

	// 5. Sponsorship tiers CRUD + subscribe + cancel + renew + listings.
	guard.setUser(creator, false)
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/creator/sponsorship-tiers", map[string]any{
		"name": "Supporter", "priceCents": 1500, "rank": 1, "allowOriginalDownload": true, "perks": []string{"Original downloads"},
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create tier failed: %d %s", rec.Code, rec.Body.String())
	}
	var tierEnv struct {
		Data SponsorshipTierData `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tierEnv)
	tierID := tierEnv.Data.TierID

	rec = doJSON(t, routes.mux, http.MethodGet, "/api/v1/creator/sponsorship-tiers", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list my tiers failed: %d", rec.Code)
	}
	rec = doJSON(t, routes.mux, http.MethodPatch, "/api/v1/creator/sponsorship-tiers/"+tierID, map[string]any{"description": "Updated perk"}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch tier failed: %d %s", rec.Code, rec.Body.String())
	}
	// Create a second unused tier and delete it.
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/creator/sponsorship-tiers", map[string]any{
		"name": "Temp", "priceCents": 500, "rank": 2,
	}, nil)
	var tempTierEnv struct {
		Data SponsorshipTierData `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tempTierEnv)
	rec = doJSON(t, routes.mux, http.MethodDelete, "/api/v1/creator/sponsorship-tiers/"+tempTierEnv.Data.TierID, nil, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete tier failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, routes.mux, http.MethodGet, "/api/v1/creators/2001/sponsorship-tiers", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("public tiers failed: %d", rec.Code)
	}

	guard.setUser(buyer, false)
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/creators/2001/sponsorships", map[string]any{
		"tierId": tierID, "idempotencyKey": "http-sub-1",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("subscribe failed: %d %s", rec.Code, rec.Body.String())
	}
	var subEnv struct {
		Data SponsorshipMutationData `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &subEnv)
	subID := subEnv.Data.Sponsorship.SponsorshipID

	rec = doJSON(t, routes.mux, http.MethodGet, "/api/v1/me/sponsorships", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list my sponsorships failed: %d", rec.Code)
	}
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/me/sponsorships/"+subID+"/cancel", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("cancel sponsorship failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/me/sponsorships/"+subID+"/renew", map[string]any{"idempotencyKey": "http-renew-1"}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("renew sponsorship failed: %d %s", rec.Code, rec.Body.String())
	}

	guard.setUser(creator, false)
	rec = doJSON(t, routes.mux, http.MethodGet, "/api/v1/creator/sponsorships/subscribers", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list creator subscribers failed: %d", rec.Code)
	}

	// 6. Admin incentives telemetry, run trigger, list runs, creator statements, and split ledger.
	guard.setUser(admin, true, PermIncentivesWrite, PermIncentivesRead)
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/admin/monetization/incentives/telemetry", map[string]any{
		"periodKey": "2026-11",
		"items": []map[string]any{
			{"workKind": "video", "workId": "vid-http", "creatorUid": 2001, "effectiveCompletionSeconds": 500, "weightedInteractions": 10},
		},
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("ingest telemetry failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/admin/monetization/incentives/runs", map[string]any{"periodKey": "2026-11"}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("trigger incentive run failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, routes.mux, http.MethodGet, "/api/v1/admin/monetization/incentives/runs", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list incentive runs failed: %d %s", rec.Code, rec.Body.String())
	}

	guard.setUser(coCreator, false)
	rec = doJSON(t, routes.mux, http.MethodGet, "/api/v1/creator/incentives/statements", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("creator statements failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, routes.mux, http.MethodGet, "/api/v1/creator/split-ledger", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("creator split ledger failed: %d %s", rec.Code, rec.Body.String())
	}
	var slEnv struct {
		Data []SplitLedgerEntryData `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &slEnv)
	if len(slEnv.Data) != 2 {
		t.Fatalf("expected 2 split ledger entries (charge + incentive) for co-creator, got %+v", slEnv.Data)
	}
	if len(aud.events) != 3 {
		t.Fatalf("expected 3 admin audit events (credit, telemetry, incentive run), got %d", len(aud.events))
	}
}

func TestHTTPRefundDisputeAdminRoutes(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.monetization", store.Schema())
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	rtCfg := stubCfg{raw: []byte(`{"callbackSignatureRequired":false,"refundInsufficientEarningsPolicy":"manual_review"}`)}

	st := store.New(ds, store.Dependencies{RuntimeCfg: rtCfg, Clock: fakeClock{t: now}})
	adapter := &checkout.Adapter{RuntimeCfg: rtCfg, Clock: fakeClock{t: now}}
	accts := stubAccounts{
		byUID:  map[int64]AccountSummary{1001: {AccountID: "acct-buyer", UID: 1001}, 2001: {AccountID: "acct-creator", UID: 2001}},
		byAcct: map[string]AccountSummary{"acct-buyer": {AccountID: "acct-buyer", UID: 1001}, "acct-creator": {AccountID: "acct-creator", UID: 2001}},
	}
	guard := &fakeGuard{}
	aud := &captureAudit{}
	routes := newMuxRoutes()
	if err := (Handlers{
		Store: st, Checkout: adapter, Accounts: accts, RuntimeCfg: rtCfg,
		Guard: guard, Responder: stubResponder{}, Audit: aud, Clock: fakeClock{t: now},
	}).Register(routes); err != nil {
		t.Fatal(err)
	}

	buyer := &access.Principal{AccountID: "acct-buyer", UID: 1001}
	creator := &access.Principal{AccountID: "acct-creator", UID: 2001}
	admin := &access.Principal{AccountID: "acct-admin", UID: 1}

	guard.setUser(buyer, false)
	rec := doJSON(t, routes.mux, http.MethodPost, "/api/v1/monetization/charges", map[string]any{
		"recipientUid": 2001, "amountCents": 1000, "currency": "CNY", "payMode": "callback", "idempotencyKey": "disp-http-1",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create charge failed: %d %s", rec.Code, rec.Body.String())
	}
	var chEnv struct {
		Data struct {
			Charge struct {
				OrderID string `json:"orderId"`
			} `json:"charge"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &chEnv); err != nil {
		t.Fatal(err)
	}
	orderID := chEnv.Data.Charge.OrderID

	// Settle via callback, zero out earnings to simulate withdrawal, then send refund callback.
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/commerce/payments/callback", map[string]any{
		"orderId": orderID, "eventId": "cb-paid-1", "status": "paid", "amountCents": 1000, "currency": "CNY", "provider": "internal_prepaid", "providerTxId": "ptx-1",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("paid callback failed: %d %s", rec.Code, rec.Body.String())
	}
	wCol := ds.Collection("commerce-wallets")
	if _, err := wCol.UpdateOne(t.Context(), datastore.Eq("_id", "acct-creator:CNY"), datastore.NewMutation().Set("earningsAvailableCents", int64(0)), false); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/commerce/payments/callback", map[string]any{
		"orderId": orderID, "eventId": "cb-ref-1", "status": "refunded", "amountCents": 1000, "currency": "CNY", "provider": "internal_prepaid", "providerTxId": "ptx-1",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("refund callback failed: %d %s", rec.Code, rec.Body.String())
	}

	// Creator wallet endpoint exposes earningsWithdrawalFrozen == true.
	guard.setUser(creator, false)
	rec = doJSON(t, routes.mux, http.MethodGet, "/api/v1/me/commerce/wallet?currency=CNY", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get wallet failed: %d %s", rec.Code, rec.Body.String())
	}
	var wEnv struct {
		Data struct {
			Wallet WalletData `json:"wallet"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &wEnv); err != nil {
		t.Fatal(err)
	}
	if !wEnv.Data.Wallet.EarningsWithdrawalFrozen || wEnv.Data.Wallet.DisputedRefundCount != 1 {
		t.Fatalf("expected frozen wallet in DTO, got %+v", wEnv.Data.Wallet)
	}

	// Admin lists and resolves dispute with BearerOnly PermWalletWrite.
	guard.setUser(admin, true, PermWalletWrite)
	rec = doJSON(t, routes.mux, http.MethodGet, "/api/v1/admin/commerce/refund-disputes", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list refund disputes failed: %d %s", rec.Code, rec.Body.String())
	}
	var listEnv struct {
		Data RefundDisputeListData `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listEnv); err != nil {
		t.Fatal(err)
	}
	if len(listEnv.Data.Items) != 1 || listEnv.Data.Items[0].OrderID != orderID {
		t.Fatalf("unexpected disputes list: %+v", listEnv.Data)
	}

	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/admin/commerce/orders/"+orderID+"/resolve-refund-dispute", map[string]any{
		"action": "complete_refund",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("resolve refund dispute failed: %d %s", rec.Code, rec.Body.String())
	}
	if len(aud.events) != 1 || aud.events[0].Action != auditRefundDisputeResolve {
		t.Fatalf("expected audit event for dispute resolution, got %+v", aud.events)
	}
}
