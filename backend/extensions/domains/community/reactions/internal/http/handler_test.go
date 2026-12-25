package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/reactions/api"
)

type muxRoutes struct {
	mux    *http.ServeMux
	routes map[string]transport.Route
}

func newMuxRoutes() *muxRoutes {
	return &muxRoutes{
		mux:    http.NewServeMux(),
		routes: map[string]transport.Route{},
	}
}

func (m *muxRoutes) AddRoute(rt transport.Route) error {
	m.routes[rt.ID] = rt
	m.mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	return nil
}

type fakeClock struct{ now time.Time }

func (c fakeClock) Now() time.Time { return c.now }

type fakeGuard struct {
	principal  *access.Principal
	allowAdmin bool
}

func (g *fakeGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.principal) }
}
func (g *fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if g.principal == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r, *g.principal)
	}
}
func (g *fakeGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(next)
}
func (g *fakeGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if g.principal == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !g.allowAdmin {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next(w, r, *g.principal)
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
	if spec.Locale != "" {
		w.Header().Set("Content-Language", spec.Locale)
	}
	if spec.RetryAfter > 0 {
		w.Header().Set("Retry-After", "5")
	}
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{
		Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message, Details: spec.Details},
	})
}
func (stubResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type denyAdmission struct{}

func (denyAdmission) Begin(context.Context, admission.Class, admission.Subject) (func(), bool) {
	return func() {}, false
}
func (denyAdmission) AllowOrigin(context.Context, admission.Class) bool { return true }

type captureAudit struct{ events []audit.Event }

func (c *captureAudit) Record(_ context.Context, ev audit.Event) error {
	c.events = append(c.events, ev)
	return nil
}

type fakeStore struct {
	getSummaryFn   func(context.Context, string, string, string) (api.ReactionSummary, error)
	addReactionFn  func(context.Context, api.ReactionMutationInput) (api.ReactionMutationResult, error)
	remReactionFn  func(context.Context, api.ReactionMutationInput) (api.ReactionMutationResult, error)
	tipCoinsFn     func(context.Context, api.TipCoinsInput) (api.TipCoinsResult, error)
	tripleFn       func(context.Context, api.TripleInput) (api.TripleResult, error)
	getWalletFn      func(context.Context, string, int64, int64) (api.CoinWallet, error)
	getWalletByUIDFn func(context.Context, int64, int64) (api.CoinWallet, error)
	dailyGrantFn     func(context.Context, string, int64, int64) (api.DailyGrantResult, error)
	adminGrantFn   func(context.Context, api.AdminGrantInput) (api.AdminGrantResult, error)
	listMyLikesFn  func(context.Context, api.SelfHistoryQuery) ([]api.LikedWorkItem, int64, error)
	listUserLikeFn func(context.Context, api.PublicHistoryQuery) ([]api.LikedWorkItem, int64, error)
	listMyCoinsFn  func(context.Context, api.SelfHistoryQuery) ([]api.CoinHistoryItem, int64, error)
	listUserCoinFn func(context.Context, api.PublicHistoryQuery) ([]api.CoinHistoryItem, int64, error)
}

func (f *fakeStore) GetSummary(ctx context.Context, t, ref, viewer string) (api.ReactionSummary, error) {
	return f.getSummaryFn(ctx, t, ref, viewer)
}
func (f *fakeStore) AddReaction(ctx context.Context, in api.ReactionMutationInput) (api.ReactionMutationResult, error) {
	return f.addReactionFn(ctx, in)
}
func (f *fakeStore) RemoveReaction(ctx context.Context, in api.ReactionMutationInput) (api.ReactionMutationResult, error) {
	return f.remReactionFn(ctx, in)
}
func (f *fakeStore) TipCoins(ctx context.Context, in api.TipCoinsInput) (api.TipCoinsResult, error) {
	return f.tipCoinsFn(ctx, in)
}
func (f *fakeStore) Triple(ctx context.Context, in api.TripleInput) (api.TripleResult, error) {
	return f.tripleFn(ctx, in)
}
func (f *fakeStore) GetWallet(ctx context.Context, acct string, uid, now int64) (api.CoinWallet, error) {
	return f.getWalletFn(ctx, acct, uid, now)
}
func (f *fakeStore) GetWalletByUID(ctx context.Context, uid, now int64) (api.CoinWallet, error) {
	if f.getWalletByUIDFn != nil {
		return f.getWalletByUIDFn(ctx, uid, now)
	}
	return f.getWalletFn(ctx, "acct-by-uid", uid, now)
}
func (f *fakeStore) ClaimDailyGrant(ctx context.Context, acct string, uid, now int64) (api.DailyGrantResult, error) {
	return f.dailyGrantFn(ctx, acct, uid, now)
}
func (f *fakeStore) AdminGrantCoins(ctx context.Context, in api.AdminGrantInput) (api.AdminGrantResult, error) {
	return f.adminGrantFn(ctx, in)
}
func (f *fakeStore) ListMyLikes(ctx context.Context, q api.SelfHistoryQuery) ([]api.LikedWorkItem, int64, error) {
	return f.listMyLikesFn(ctx, q)
}
func (f *fakeStore) ListUserLikes(ctx context.Context, q api.PublicHistoryQuery) ([]api.LikedWorkItem, int64, error) {
	return f.listUserLikeFn(ctx, q)
}
func (f *fakeStore) ListMyCoinHistory(ctx context.Context, q api.SelfHistoryQuery) ([]api.CoinHistoryItem, int64, error) {
	return f.listMyCoinsFn(ctx, q)
}
func (f *fakeStore) ListUserCoinHistory(ctx context.Context, q api.PublicHistoryQuery) ([]api.CoinHistoryItem, int64, error) {
	return f.listUserCoinFn(ctx, q)
}
func (f *fakeStore) ExportAccountData(context.Context, string) ([]byte, error) { return nil, nil }
func (f *fakeStore) AnonymizeAccount(context.Context, string) error            { return nil }

func decodeErrorCode(t *testing.T, body []byte) string {
	t.Helper()
	var env transport.ErrorEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("decode error envelope %q: %v", string(body), err)
	}
	if env.Error.Message == "" {
		t.Fatalf("expected localized message in error envelope: %+v", env)
	}
	return env.Error.Code
}

func TestRouteRegistrationAndMuxDispatch(t *testing.T) {
	guard := &fakeGuard{principal: &access.Principal{AccountID: "acct-1", UID: 1001}, allowAdmin: true}
	aud := &captureAudit{}
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

	var capturedTripleCoins int64
	st := &fakeStore{
		getSummaryFn: func(_ context.Context, targetType, targetRef, viewer string) (api.ReactionSummary, error) {
			return api.ReactionSummary{
				TargetType:      targetType,
				TargetID:        targetRef,
				LikeCount:       3,
				TotalReactions:  5,
				Counts:          map[string]int64{"like": 3, "fire": 2},
				CoinCount:       4,
				ViewerReactions: []string{"like"},
				ViewerLiked:     viewer != "",
				ViewerCoins:     2,
			}, nil
		},
		addReactionFn: func(_ context.Context, in api.ReactionMutationInput) (api.ReactionMutationResult, error) {
			return api.ReactionMutationResult{
				Changed: true,
				Summary: api.ReactionSummary{TargetType: in.TargetType, TargetID: in.TargetRef, LikeCount: 1, TotalReactions: 1, Counts: map[string]int64{in.ReactionKey: 1}, ViewerReactions: []string{in.ReactionKey}, ViewerLiked: in.ReactionKey == "like"},
			}, nil
		},
		remReactionFn: func(_ context.Context, in api.ReactionMutationInput) (api.ReactionMutationResult, error) {
			return api.ReactionMutationResult{
				Changed: true,
				Summary: api.ReactionSummary{TargetType: in.TargetType, TargetID: in.TargetRef, Counts: map[string]int64{}, ViewerReactions: []string{}},
			}, nil
		},
		tipCoinsFn: func(_ context.Context, in api.TipCoinsInput) (api.TipCoinsResult, error) {
			if in.TargetRef == "own" {
				return api.TipCoinsResult{}, api.ErrCannotCoinOwnWork
			}
			if in.TargetRef == "capped" {
				return api.TipCoinsResult{}, api.ErrCoinLimitReached
			}
			if in.TargetRef == "broke" {
				return api.TipCoinsResult{}, api.ErrInsufficientCoins
			}
			return api.TipCoinsResult{
				TargetType:         in.TargetType,
				TargetID:           in.TargetRef,
				Amount:             in.Amount,
				TotalCoinsGiven:    in.Amount,
				Balance:            8,
				CreatorExpAdded:    in.Amount * 10,
				RevenueWeightAdded: in.Amount,
				LedgerEntryID:      "led-1",
				Summary:            api.ReactionSummary{TargetType: in.TargetType, TargetID: in.TargetRef, CoinCount: in.Amount},
			}, nil
		},
		tripleFn: func(_ context.Context, in api.TripleInput) (api.TripleResult, error) {
			capturedTripleCoins = in.Coins
			return api.TripleResult{
				Liked:           true,
				LikeAdded:       true,
				Coined:          true,
				CoinsAdded:      in.Coins,
				TotalCoinsGiven: in.Coins,
				Balance:         9,
				Favorited:       true,
				FavoriteID:      42,
				FavoriteAdded:   true,
				Summary:         api.ReactionSummary{TargetType: in.TargetType, TargetID: in.TargetRef, LikeCount: 1, CoinCount: in.Coins},
			}, nil
		},
		getWalletFn: func(_ context.Context, acct string, uid, _ int64) (api.CoinWallet, error) {
			return api.CoinWallet{AccountID: acct, UID: uid, Balance: 12, CreatorExp: 50, CreatorRevenueWeight: 5}, nil
		},
		dailyGrantFn: func(_ context.Context, _ string, _, _ int64) (api.DailyGrantResult, error) {
			return api.DailyGrantResult{Granted: true, Amount: 1, Balance: 13, GrantDate: "2026-12-06"}, nil
		},
		adminGrantFn: func(_ context.Context, in api.AdminGrantInput) (api.AdminGrantResult, error) {
			if in.TargetUID == 9999 {
				return api.AdminGrantResult{}, api.ErrUserNotFound
			}
			return api.AdminGrantResult{
				AccountID:     "target-acct",
				UID:           in.TargetUID,
				Amount:        in.Amount,
				Balance:       100,
				TotalEarned:   100,
				LedgerEntryID: "led-adm-1",
				Reason:        in.Reason,
				GrantedAt:     in.Now,
			}, nil
		},
		listMyLikesFn: func(_ context.Context, _ api.SelfHistoryQuery) ([]api.LikedWorkItem, int64, error) {
			return []api.LikedWorkItem{{TargetType: "video", TargetID: "v-1", LikedAt: 100, Work: &content.WorkSummary{Kind: "video", ID: "v-1", Title: "Hello"}}}, 1, nil
		},
		listUserLikeFn: func(_ context.Context, q api.PublicHistoryQuery) ([]api.LikedWorkItem, int64, error) {
			if q.TargetUID == 8888 {
				return nil, 0, api.ErrPrivacyRestricted
			}
			return []api.LikedWorkItem{}, 0, nil
		},
		listMyCoinsFn: func(_ context.Context, _ api.SelfHistoryQuery) ([]api.CoinHistoryItem, int64, error) {
			return []api.CoinHistoryItem{{TargetType: "video", TargetID: "v-1", Amount: 2, FirstCoinedAt: 100, LastCoinedAt: 200}}, 1, nil
		},
		listUserCoinFn: func(_ context.Context, q api.PublicHistoryQuery) ([]api.CoinHistoryItem, int64, error) {
			if q.TargetUID == 8888 {
				return nil, 0, api.ErrPrivacyRestricted
			}
			return []api.CoinHistoryItem{}, 0, nil
		},
	}

	routes := newMuxRoutes()
	h := Handlers{
		Store:     st,
		Guard:     guard,
		Responder: stubResponder{},
		Audit:     aud,
		Clock:     fakeClock{now: now},
	}
	if err := h.Register(routes); err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if len(routes.routes) != 13 {
		t.Fatalf("expected 13 registered routes, got %d", len(routes.routes))
	}
	adminRoute := routes.routes["POST /api/v1/admin/users/{uid}/coins/grant"]
	if adminRoute.Permission != "admin.users.write" || adminRoute.OperationOwner != "reactions" {
		t.Fatalf("unexpected admin route metadata: %+v", adminRoute)
	}

	// 1. GET summary
	rec := httptest.NewRecorder()
	routes.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/reactions/video/DK1", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"likeCount":3`) {
		t.Fatalf("GET summary failed: status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 2. PUT & DELETE reaction + invalid reaction key -> 422
	rec = httptest.NewRecorder()
	routes.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/reactions/video/DK1/fire", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"changed":true`) {
		t.Fatalf("PUT reaction failed: status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	routes.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/reactions/video/DK1/invalid_emoji", nil))
	if rec.Code != http.StatusUnprocessableEntity || decodeErrorCode(t, rec.Body.Bytes()) != "reactions.invalid_reaction_key" {
		t.Fatalf("expected 422 reactions.invalid_reaction_key, got %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	routes.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/reactions/video/DK1/fire", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE reaction failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Tip coins error status mappings (422 own work, 409 cap, 409 insufficient, 422 amount=3)
	for _, tc := range []struct {
		ref      string
		body     string
		wantCode int
		wantErr  string
	}{
		{"DK1", `{"amount":3}`, http.StatusUnprocessableEntity, "reactions.invalid_coin_amount"},
		{"own", `{"amount":1}`, http.StatusUnprocessableEntity, "reactions.cannot_coin_own_work"},
		{"capped", `{"amount":1}`, http.StatusConflict, "reactions.coin_limit_reached"},
		{"broke", `{"amount":1}`, http.StatusConflict, "reactions.insufficient_coins"},
	} {
		rec = httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/reactions/video/"+tc.ref+"/coins", strings.NewReader(tc.body))
		routes.mux.ServeHTTP(rec, req)
		if rec.Code != tc.wantCode || decodeErrorCode(t, rec.Body.Bytes()) != tc.wantErr {
			t.Fatalf("tip %s: got status=%d body=%s, want %d %s", tc.ref, rec.Code, rec.Body.String(), tc.wantCode, tc.wantErr)
		}
	}

	// 4. Triple combo: empty body defaults coins to 1, explicit body passes coins=2.
	rec = httptest.NewRecorder()
	routes.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/reactions/video/DK1/triple", nil))
	if rec.Code != http.StatusOK || capturedTripleCoins != 1 || !strings.Contains(rec.Body.String(), `"favoriteId":42`) {
		t.Fatalf("empty-body triple failed: status=%d coins=%d body=%s", rec.Code, capturedTripleCoins, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	routes.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/reactions/video/DK1/triple", strings.NewReader(`{"coins":2}`)))
	if rec.Code != http.StatusOK || capturedTripleCoins != 2 {
		t.Fatalf("explicit coins=2 triple failed: status=%d coins=%d body=%s", rec.Code, capturedTripleCoins, rec.Body.String())
	}

	// 5. Wallet, daily grant, personal likes & coin history, public privacy restricted (403).
	for _, path := range []string{"/api/v1/me/coins/wallet", "/api/v1/me/likes", "/api/v1/me/coins/history"} {
		rec = httptest.NewRecorder()
		routes.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s failed: %d %s", path, rec.Code, rec.Body.String())
		}
	}
	rec = httptest.NewRecorder()
	routes.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/me/coins/daily-grant", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"grantDate":"2026-12-06"`) {
		t.Fatalf("daily grant failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	routes.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/users/8888/likes", nil))
	if rec.Code != http.StatusForbidden || decodeErrorCode(t, rec.Body.Bytes()) != "reactions.privacy_restricted" {
		t.Fatalf("expected 403 privacy_restricted on user likes, got %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	routes.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/users/8888/coins", nil))
	if rec.Code != http.StatusForbidden || decodeErrorCode(t, rec.Body.Bytes()) != "reactions.privacy_restricted" {
		t.Fatalf("expected 403 privacy_restricted on user coins, got %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	routes.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/users/0/likes", nil))
	if rec.Code != http.StatusUnprocessableEntity || decodeErrorCode(t, rec.Body.Bytes()) != "reactions.invalid_uid" {
		t.Fatalf("expected 422 invalid_uid, got %d %s", rec.Code, rec.Body.String())
	}

	// 6. Admin coin grant emits audit event (success + denied 404).
	rec = httptest.NewRecorder()
	routes.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/users/2001/coins/grant", strings.NewReader(`{"amount":50,"reason":"event reward"}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"balance":100`) {
		t.Fatalf("admin grant failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	routes.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/users/9999/coins/grant", strings.NewReader(`{"amount":50,"reason":"missing"}`)))
	if rec.Code != http.StatusNotFound || decodeErrorCode(t, rec.Body.Bytes()) != "reactions.user_not_found" {
		t.Fatalf("expected 404 user_not_found on admin grant, got %d %s", rec.Code, rec.Body.String())
	}
	if len(aud.events) != 2 || aud.events[0].Action.String() != "reactions.admin.coin_grant" || aud.events[0].Outcome != audit.Succeeded || aud.events[1].Outcome != audit.Denied {
		t.Fatalf("unexpected audit events: %+v", aud.events)
	}

	// 7. Rate-limit denial returns 429 reactions.rate_limited with Retry-After header.
	rlRoutes := newMuxRoutes()
	hRL := Handlers{Store: st, Guard: guard, Responder: stubResponder{}, Admission: denyAdmission{}, Clock: fakeClock{now: now}}
	if err := hRL.Register(rlRoutes); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	rlRoutes.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/reactions/video/DK1/like", nil))
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || decodeErrorCode(t, rec.Body.Bytes()) != "reactions.rate_limited" {
		t.Fatalf("expected 429 rate_limited, got %d headers=%v body=%s", rec.Code, rec.Header(), rec.Body.String())
	}
}
