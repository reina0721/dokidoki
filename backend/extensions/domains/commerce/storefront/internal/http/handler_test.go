package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/internal/store"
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

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

type fakeGuard struct {
	mu         sync.Mutex
	principal  *access.Principal
	allowAdmin bool
}

func (g *fakeGuard) set(p *access.Principal, admin bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.principal = p
	g.allowAdmin = admin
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
func (g *fakeGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		p := g.principal
		admin := g.allowAdmin
		g.mu.Unlock()
		if p == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !admin {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next(w, r, *p)
	}
}

func (g *fakeGuard) RequireBearerOnly(perm string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequirePermission(perm, next)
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
	if spec.RetryAfter > 0 {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", spec.RetryAfter))
	}
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{
		Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message, Params: spec.Params, Details: spec.Details},
	})
}
func (stubResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type fakeSettlement struct {
	mu       sync.Mutex
	balances map[string]int64
	seq      int64
}

func (f *fakeSettlement) ChargeBuyer(_ context.Context, in api.ChargeBuyerInput) (api.SettlementResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.balances[in.BuyerAccountID] < in.AmountCents {
		return api.SettlementResult{}, errors.New("insufficient wallet balance")
	}
	f.balances[in.BuyerAccountID] -= in.AmountCents
	f.seq++
	return api.SettlementResult{TxID: fmt.Sprintf("tx-%d", f.seq), OrderID: in.OrderID, Status: "settled", GrossCents: in.AmountCents, Currency: in.Currency}, nil
}
func (f *fakeSettlement) FreezeEscrow(_ context.Context, _ api.EscrowFreezeInput) (api.SettlementResult, error) {
	return api.SettlementResult{}, nil
}
func (f *fakeSettlement) ReleaseEscrow(_ context.Context, _ api.EscrowReleaseInput) (api.SettlementResult, error) {
	return api.SettlementResult{}, nil
}
func (f *fakeSettlement) RefundEscrow(_ context.Context, _ api.EscrowRefundInput) (api.SettlementResult, error) {
	return api.SettlementResult{}, nil
}
func (f *fakeSettlement) GetWalletBalance(_ context.Context, accountID, _ string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.balances[accountID], nil
}

type fakeDecorations struct{}

func (fakeDecorations) BatchCatalogItems(_ context.Context, itemIDs []string) (map[string]api.DecorationCatalogSummary, error) {
	out := map[string]api.DecorationCatalogSummary{}
	for _, id := range itemIDs {
		out[id] = api.DecorationCatalogSummary{ItemID: id, Slot: "avatar_frame", Name: id, Active: true}
	}
	return out, nil
}
func (fakeDecorations) GrantItems(_ context.Context, in api.GrantItemsInput) ([]api.DecorationGrantResult, error) {
	out := make([]api.DecorationGrantResult, 0, len(in.ItemIDs))
	for _, id := range in.ItemIDs {
		out = append(out, api.DecorationGrantResult{ItemID: id, Slot: "avatar_frame", GrantedAt: in.Now})
	}
	return out, nil
}
func (fakeDecorations) RevokeItems(_ context.Context, _ string, _ []string) (int, error) { return 0, nil }

type fakeAccounts struct{}

func (fakeAccounts) ByAccountID(_ context.Context, id string) (api.AccountSummary, bool, error) {
	if id == "creator-1" {
		return api.AccountSummary{AccountID: "creator-1", UID: 1001}, true, nil
	}
	return api.AccountSummary{}, false, nil
}
func (fakeAccounts) ByUID(_ context.Context, uid int64) (api.AccountSummary, bool, error) {
	if uid == 1001 {
		return api.AccountSummary{AccountID: "creator-1", UID: 1001}, true, nil
	}
	return api.AccountSummary{}, false, nil
}
func (fakeAccounts) BatchByAccountIDs(_ context.Context, _ []string) (map[string]api.AccountSummary, error) {
	return map[string]api.AccountSummary{}, nil
}
func (fakeAccounts) BatchByUIDs(_ context.Context, _ []int64) (map[int64]api.AccountSummary, error) {
	return map[int64]api.AccountSummary{}, nil
}

type fakeProfiles struct{}

func (fakeProfiles) BatchByAccountIDs(_ context.Context, _ []string) (map[string]api.ProfileCard, error) {
	return map[string]api.ProfileCard{
		"creator-1": {AccountID: "creator-1", UID: 1001, Username: "alice", Nickname: "Alice Studio", Avatar: "avatar/alice.png"},
	}, nil
}
func (fakeProfiles) BatchByUIDs(_ context.Context, _ []int64) (map[int64]api.ProfileCard, error) {
	return map[int64]api.ProfileCard{}, nil
}

type fakeUploadSigner struct{}

func (fakeUploadSigner) SignDirectUpload(_ context.Context, owner, purpose, _ string, _ int64) (api.DirectUploadGrant, error) {
	return api.DirectUploadGrant{
		AssetKey:  purpose + "/" + owner + "/file-1.bin",
		UploadURL: "https://upload.example/put",
		Method:    "PUT",
		Headers:   map[string]string{"Content-Type": "application/octet-stream"},
		ExpiresAt: time.Date(2026, 12, 8, 13, 0, 0, 0, time.UTC).UnixMilli(),
	}, nil
}

type fakeObjects struct{}

func (fakeObjects) DriverName() string { return "fake" }
func (fakeObjects) PutObject(_ context.Context, _ objectstore.PutInput) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, nil
}
func (fakeObjects) GetObject(_ context.Context, _ objectstore.GetInput) (objectstore.GetOutput, error) {
	return objectstore.GetOutput{}, nil
}
func (fakeObjects) HeadObject(_ context.Context, _ string) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, nil
}
func (fakeObjects) DeleteObject(_ context.Context, _ string) error { return nil }
func (fakeObjects) ListPrefix(_ context.Context, _ string, _ int, _ string) (objectstore.ListOutput, error) {
	return objectstore.ListOutput{}, nil
}
func (fakeObjects) PresignPut(_ context.Context, _ objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, nil
}
func (fakeObjects) PresignGet(_ context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{
		URL:       "https://download.example/" + in.Key,
		Method:    "GET",
		Headers:   map[string]string{"Cache-Control": "no-store"},
		ExpiresAt: time.Date(2026, 12, 8, 12, 5, 0, 0, time.UTC),
	}, nil
}
func (fakeObjects) InitMultipart(_ context.Context, _, _ string) (objectstore.MultipartInit, error) {
	return objectstore.MultipartInit{}, nil
}
func (fakeObjects) PresignUploadPart(_ context.Context, _, _ string, _ int32, _ time.Duration) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, nil
}
func (fakeObjects) CompleteMultipart(_ context.Context, _, _ string, _ []objectstore.CompletedPart) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, nil
}
func (fakeObjects) AbortMultipart(_ context.Context, _, _ string) error { return nil }

func doJSON(t *testing.T, handler http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode request: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestHTTPEndToEndAllFourStorefrontPillars(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.storefront", store.Schema())
	clk := &fakeClock{now: time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)}
	settle := &fakeSettlement{balances: map[string]int64{"buyer-1": 50000}}
	st, err := store.New(ds, store.Dependencies{
		Settlement:  settle,
		Decorations: fakeDecorations{},
		Objects:     fakeObjects{},
		Clock:       clk,
	})
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}

	guard := &fakeGuard{}
	routes := newMuxRoutes()
	if err := (httpapi.Handlers{
		Store:         st,
		Accounts:      fakeAccounts{},
		Profiles:      fakeProfiles{},
		PurposeUpload: fakeUploadSigner{},
		Guard:         guard,
		Responder:     stubResponder{},
		Clock:         clk,
	}).Register(routes); err != nil {
		t.Fatalf("Register HTTP routes: %v", err)
	}
	if len(routes.routes) != 47 {
		t.Fatalf("expected 47 registered HTTP routes, got %d", len(routes.routes))
	}

	adminP := &access.Principal{AccountID: "admin-1", UID: 1}
	creatorP := &access.Principal{AccountID: "creator-1", UID: 1001}
	buyerP := &access.Principal{AccountID: "buyer-1", UID: 2002}

	// 1. VIP Plan CRUD + Subscribe + My VIP + Coupons + Cancel.
	guard.set(adminP, true)
	rec := doJSON(t, routes.mux, http.MethodPost, "/api/v1/admin/vip/plans", map[string]any{
		"planId": "vip-1m", "name": "Monthly VIP", "billingMonths": 1, "priceCents": 2000, "currency": "CNY", "monthlyCoins": 5, "monthlyCouponCents": 500,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create vip plan: %d %s", rec.Code, rec.Body.String())
	}
	guard.set(buyerP, false)
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/me/vip/subscribe", map[string]any{"planId": "vip-1m", "autoRenew": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("subscribe vip: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, routes.mux, http.MethodGet, "/api/v1/me/vip", nil)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"isEffectiveVip":true`)) || !bytes.Contains(rec.Body.Bytes(), []byte(`"maxHeight":4320`)) {
		t.Fatalf("unexpected /me/vip response: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, routes.mux, http.MethodGet, "/api/v1/me/coupons?status=available", nil)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"amountCents":500`)) {
		t.Fatalf("unexpected /me/coupons response: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Paid Offering + VIP Effective Price + Locked Chapter + Purchase + Progress.
	guard.set(creatorP, false)
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/creator/paid-offerings", map[string]any{
		"kind": "video_course", "title": "Rust & Go", "summary": "Systems course",
		"priceCents": 3000, "vipPriceCents": 2200, "currency": "CNY", "status": "published",
		"chapters": []map[string]any{
			{"chapterId": "c1", "title": "Trial", "targetKind": "video", "targetId": "v1", "isTrialPreview": true, "durationSeconds": 120},
			{"chapterId": "c2", "title": "Paid", "targetKind": "video", "targetId": "v2", "isTrialPreview": false, "durationSeconds": 600},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create paid offering: %d %s", rec.Code, rec.Body.String())
	}
	var offEnv struct {
		Data struct {
			OfferingID string `json:"offeringId"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &offEnv)
	offeringID := offEnv.Data.OfferingID

	// Buyer views offering: sees VIP effective price 2200, c1 locked=false, c2 locked=true.
	guard.set(buyerP, false)
	rec = doJSON(t, routes.mux, http.MethodGet, "/api/v1/paid-offerings/"+offeringID, nil)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"effectivePriceCents":2200`)) || !bytes.Contains(rec.Body.Bytes(), []byte(`"locked":true`)) {
		t.Fatalf("unexpected offering detail: %d %s", rec.Code, rec.Body.String())
	}
	// Progress on locked chapter denied with 403 storefront.offering_not_owned.
	rec = doJSON(t, routes.mux, http.MethodPut, "/api/v1/me/courses/"+offeringID+"/progress", map[string]any{"chapterId": "c2", "positionSeconds": 30})
	if rec.Code != http.StatusForbidden || !bytes.Contains(rec.Body.Bytes(), []byte(`"storefront.offering_not_owned"`)) {
		t.Fatalf("expected 403 storefront.offering_not_owned, got %d %s", rec.Code, rec.Body.String())
	}
	// Purchase offering -> 201 Created, then save progress on c2 -> 200 OK.
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/paid-offerings/"+offeringID+"/purchase", map[string]any{"idempotencyKey": "p-off-1"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("purchase offering failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, routes.mux, http.MethodPut, "/api/v1/me/courses/"+offeringID+"/progress", map[string]any{"chapterId": "c2", "positionSeconds": 600, "completed": true})
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"completionPercent":50`)) {
		t.Fatalf("progress update failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Decoration Mall SKU CRUD + Limited Purchase + Sold Out 409.
	guard.set(adminP, true)
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/admin/mall/decorations", map[string]any{
		"skuId": "sku-http-1", "title": "One-of-One Frame", "bundleType": "avatar_frame",
		"decorationItemIds": []string{"frame-1"}, "priceCents": 1000, "vipPriceCents": 800, "currency": "CNY", "stockLimit": 1,
		"coBrandCreatorAccountId": "creator-1", "coBrandSplitBps": 2500,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create mall sku: %d %s", rec.Code, rec.Body.String())
	}
	guard.set(buyerP, false)
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/mall/decorations/sku-http-1/purchase", map[string]any{"idempotencyKey": "mall-1"})
	if rec.Code != http.StatusCreated || !bytes.Contains(rec.Body.Bytes(), []byte(`"coBrandShareCents":200`)) {
		t.Fatalf("purchase mall sku: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/mall/decorations/sku-http-1/purchase", map[string]any{"idempotencyKey": "mall-2"})
	if rec.Code != http.StatusConflict || !bytes.Contains(rec.Body.Bytes(), []byte(`"storefront.out_of_stock"`)) {
		t.Fatalf("expected 409 storefront.out_of_stock, got %d %s", rec.Code, rec.Body.String())
	}

	// 4. Showcase Upload Session + Digital Good + Public Showcase + Order + Pay + No-Store Digital Download!
	guard.set(creatorP, false)
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/showcase/products/upload-sessions", map[string]any{"purpose": "invalid-purpose", "contentType": "image/png"})
	if rec.Code != http.StatusUnprocessableEntity || !bytes.Contains(rec.Body.Bytes(), []byte(`"storefront.invalid_upload_purpose"`)) {
		t.Fatalf("expected 422 invalid_upload_purpose, got %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/showcase/products/upload-sessions", map[string]any{"purpose": "commerce-asset", "contentType": "application/zip", "maxBytes": 1024})
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload session failed: %d %s", rec.Code, rec.Body.String())
	}
	var upEnv struct {
		Data struct {
			AssetKey string `json:"assetKey"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &upEnv)

	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/creator/showcase/products", map[string]any{
		"kind": "digital_good", "title": "BGM Stem Pack", "description": "Lossless WAV",
		"digitalAssetKey": upEnv.Data.AssetKey, "priceCents": 1200, "currency": "CNY", "totalStock": 10,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create digital showcase product: %d %s", rec.Code, rec.Body.String())
	}
	var prodEnv struct {
		Data struct {
			ProductID string `json:"productId"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &prodEnv)

	// Public showcase by UID hydrates creator profile card & omits private digitalAssetKey!
	guard.set(nil, false)
	rec = doJSON(t, routes.mux, http.MethodGet, "/api/v1/creators/1001/showcase", nil)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"nickname":"Alice Studio"`)) || bytes.Contains(rec.Body.Bytes(), []byte(upEnv.Data.AssetKey)) {
		t.Fatalf("unexpected public showcase response: %d %s", rec.Code, rec.Body.String())
	}

	// Buyer orders, pays (auto-delivered), and downloads with Cache-Control: no-store!
	guard.set(buyerP, false)
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/showcase/orders", map[string]any{"productId": prodEnv.Data.ProductID, "quantity": 1})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create showcase order: %d %s", rec.Code, rec.Body.String())
	}
	var ordEnv struct {
		Data struct {
			OrderID string `json:"orderId"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ordEnv)

	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/me/showcase/orders/"+ordEnv.Data.OrderID+"/pay", nil)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"status":"delivered"`)) {
		t.Fatalf("pay digital showcase order: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, routes.mux, http.MethodPost, "/api/v1/me/showcase/orders/"+ordEnv.Data.OrderID+"/digital-download", nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || !bytes.Contains(rec.Body.Bytes(), []byte(`"downloadUrl":"https://download.example/`)) {
		t.Fatalf("digital download failed: %d cache=%q body=%s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
	}
}
