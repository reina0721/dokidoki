package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/decorations/api"
)

type fakeRoutes map[string]transport.Route

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r; return nil }

type fakeGuard struct{ p access.Principal }

func (g fakeGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := g.p
		next(w, r, &p)
	}
}
func (g fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}
func (g fakeGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}
func (g fakeGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}

type stubResponder struct{}

func (stubResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m}) // Test recorder write never needs retry handling.
}
func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data}) // Test recorder write never needs retry handling.
}
func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Language", spec.Locale)
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message}}) // Test recorder write never needs retry handling.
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

type fakeAudit struct {
	events []audit.Event
}

func (a *fakeAudit) Record(_ context.Context, e audit.Event) error {
	a.events = append(a.events, e)
	return nil
}

type fakeAccounts struct {
	byUID map[int64]AccountSummary
}

func (a fakeAccounts) ByAccountID(context.Context, string) (AccountSummary, bool, error) {
	return AccountSummary{}, false, nil
}
func (a fakeAccounts) ByUID(_ context.Context, uid int64) (AccountSummary, bool, error) {
	v, ok := a.byUID[uid]
	return v, ok, nil
}
func (a fakeAccounts) BatchByAccountIDs(context.Context, []string) (map[string]AccountSummary, error) {
	return nil, nil
}
func (a fakeAccounts) BatchByUIDs(context.Context, []int64) (map[int64]AccountSummary, error) {
	return nil, nil
}

type memDecorationStore struct {
	catalog  map[string]api.CatalogItem
	owned    map[string]map[string]api.UserDecoration
	equipped map[string]api.EquippedState
}

func newMemDecorationStore() *memDecorationStore {
	return &memDecorationStore{
		catalog:  map[string]api.CatalogItem{},
		owned:    map[string]map[string]api.UserDecoration{},
		equipped: map[string]api.EquippedState{},
	}
}

func (m *memDecorationStore) BatchEquippedByAccountIDs(context.Context, []string) (map[string]api.EquippedDecorations, error) {
	return map[string]api.EquippedDecorations{}, nil
}
func (m *memDecorationStore) StickerAllowed(context.Context, string, string) (bool, error) {
	return false, nil
}
func (m *memDecorationStore) BatchCatalogItems(_ context.Context, itemIDs []string) (map[string]api.DecorationCatalogSummary, error) {
	out := make(map[string]api.DecorationCatalogSummary, len(itemIDs))
	for _, id := range itemIDs {
		if c, ok := m.catalog[id]; ok {
			out[id] = api.DecorationCatalogSummary{
				ItemID:     c.ItemID,
				Slot:       c.Slot,
				Name:       c.Name,
				AssetKey:   c.AssetKey,
				ColorHex:   c.ColorHex,
				FreeForAll: c.FreeForAll,
				Active:     c.Active,
			}
		}
	}
	return out, nil
}
func (m *memDecorationStore) GrantItems(_ context.Context, in api.GrantItemsInput) ([]api.DecorationGrantResult, error) {
	for _, id := range in.ItemIDs {
		cat, ok := m.catalog[id]
		if !ok || !cat.Active {
			return nil, api.ErrItemNotFound
		}
	}
	if m.owned[in.AccountID] == nil {
		m.owned[in.AccountID] = map[string]api.UserDecoration{}
	}
	now := in.Now
	if now <= 0 {
		now = 1700000001000
	}
	out := make([]api.DecorationGrantResult, 0, len(in.ItemIDs))
	for _, id := range in.ItemIDs {
		cat := m.catalog[id]
		existing, hasExisting := m.owned[in.AccountID][id]
		var exp int64
		if in.DurationDays > 0 && !(hasExisting && existing.ExpiresAt == 0) {
			base := now
			if hasExisting && existing.ExpiresAt > base {
				base = existing.ExpiresAt
			}
			exp = base + int64(in.DurationDays)*int64(24*time.Hour/time.Millisecond)
		}
		m.owned[in.AccountID][id] = api.UserDecoration{
			AccountID: in.AccountID,
			ItemID:    cat.ItemID,
			Slot:      cat.Slot,
			Name:      cat.Name,
			GrantedAt: now,
			ExpiresAt: exp,
			Source:    in.Source,
		}
		out = append(out, api.DecorationGrantResult{
			ItemID:    cat.ItemID,
			Slot:      cat.Slot,
			GrantedAt: now,
			ExpiresAt: exp,
		})
	}
	return out, nil
}
func (m *memDecorationStore) RevokeItems(_ context.Context, accountID string, itemIDs []string) (int, error) {
	deleted := 0
	for _, id := range itemIDs {
		if _, ok := m.owned[accountID][id]; ok {
			delete(m.owned[accountID], id)
			deleted++
		}
	}
	return deleted, nil
}
func (m *memDecorationStore) ListCatalog(_ context.Context, slot string) ([]api.CatalogItem, error) {
	var out []api.CatalogItem
	for _, c := range m.catalog {
		if c.Active && (slot == "" || c.Slot == slot) {
			out = append(out, c)
		}
	}
	return out, nil
}
func (m *memDecorationStore) UpsertCatalog(_ context.Context, in api.UpsertCatalogInput) (api.CatalogItem, error) {
	id := in.ItemID
	if id == "" {
		id = "generated-1"
	}
	item := api.CatalogItem{
		ItemID:      id,
		Slot:        in.Slot,
		Name:        in.Name,
		Description: in.Description,
		AssetKey:    in.AssetKey,
		ColorHex:    in.ColorHex,
		FreeForAll:  in.FreeForAll,
		Active:      in.Active,
		CreatedAt:   1700000000000,
		UpdatedAt:   1700000000000,
	}
	m.catalog[id] = item
	return item, nil
}
func (m *memDecorationStore) DeleteCatalog(_ context.Context, itemID string) (bool, error) {
	if _, ok := m.catalog[itemID]; !ok {
		return false, nil
	}
	delete(m.catalog, itemID)
	return true, nil
}
func (m *memDecorationStore) GetMyDecorations(_ context.Context, accountID string) ([]api.UserDecoration, api.EquippedState, error) {
	var items []api.UserDecoration
	for _, it := range m.owned[accountID] {
		items = append(items, it)
	}
	return items, m.equipped[accountID], nil
}
func (m *memDecorationStore) Equip(_ context.Context, accountID string, in api.EquipInput) (api.EquippedState, error) {
	if in.AvatarFrameItemID != "" {
		if _, ok := m.owned[accountID][in.AvatarFrameItemID]; !ok {
			return api.EquippedState{}, api.ErrNotOwned
		}
	}
	st := api.EquippedState{
		AvatarFrameItemID:   in.AvatarFrameItemID,
		SpaceBgItemID:       in.SpaceBgItemID,
		CommentBubbleItemID: in.CommentBubbleItemID,
		NicknameColorItemID: in.NicknameColorItemID,
		FanBadgeItemID:      in.FanBadgeItemID,
		UpdatedAt:           1700000005000,
	}
	m.equipped[accountID] = st
	return st, nil
}
func (m *memDecorationStore) Grant(_ context.Context, in api.GrantDecorationInput) (api.UserDecoration, error) {
	cat, ok := m.catalog[in.ItemID]
	if !ok {
		return api.UserDecoration{}, api.ErrItemNotFound
	}
	if m.owned[in.AccountID] == nil {
		m.owned[in.AccountID] = map[string]api.UserDecoration{}
	}
	u := api.UserDecoration{
		AccountID: in.AccountID,
		ItemID:    cat.ItemID,
		Slot:      cat.Slot,
		Name:      cat.Name,
		GrantedAt: 1700000001000,
		ExpiresAt: in.ExpiresAt,
		Source:    in.Source,
	}
	m.owned[in.AccountID][cat.ItemID] = u
	return u, nil
}
func (m *memDecorationStore) Revoke(_ context.Context, accountID, itemID string) (bool, error) {
	if _, ok := m.owned[accountID][itemID]; !ok {
		return false, nil
	}
	delete(m.owned[accountID], itemID)
	return true, nil
}
func (m *memDecorationStore) AnonymizeAccount(context.Context, string) error        { return nil }
func (m *memDecorationStore) ExportAccountData(context.Context, string) ([]byte, error) { return []byte("{}"), nil }

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func TestDecorationsHTTPWorkflowAuditAndI18n(t *testing.T) {
	routes := fakeRoutes{}
	store := newMemDecorationStore()
	aud := &fakeAudit{}
	h := Handlers{
		Store: store,
		Accounts: fakeAccounts{byUID: map[int64]AccountSummary{
			42: {AccountID: "acct-42", UID: 42},
		}},
		Guard:     fakeGuard{p: access.Principal{AccountID: "acct-42", UID: 42}},
		Responder: stubResponder{},
		Audit:     aud,
		Clock:     fixedClock{t: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 7 {
		t.Fatalf("expected 7 routes, got %d", len(routes))
	}

	// Admin upsert catalog item.
	upsertReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/decorations/catalog", bytes.NewBufferString(`{"itemId":"frame-1","slot":"avatar_frame","name":"Neon Frame","assetKey":"frames/neon.png"}`))
	rec := httptest.NewRecorder()
	routes["POST /api/v1/admin/decorations/catalog"].Handle.ServeHTTP(rec, upsertReq)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"itemId":"frame-1"`) {
		t.Fatalf("unexpected upsert response: %d %s", rec.Code, rec.Body.String())
	}

	// Public catalog list filtered by slot.
	rec = httptest.NewRecorder()
	routes["GET /api/v1/decorations/catalog"].Handle.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/decorations/catalog?slot=avatar_frame", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"frame-1"`) {
		t.Fatalf("unexpected catalog list: %d %s", rec.Code, rec.Body.String())
	}

	// Equipping unowned item returns localized zh-Hans 403.
	eqReq := httptest.NewRequest(http.MethodPut, "/api/v1/me/decorations/equipped", bytes.NewBufferString(`{"avatarFrameItemId":"frame-1"}`))
	eqReq = eqReq.WithContext(transport.WithAcceptedLocales(eqReq.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/decorations/equipped"].Handle.ServeHTTP(rec, eqReq)
	if rec.Code != http.StatusForbidden || rec.Header().Get("Content-Language") != "zh-Hans" || !strings.Contains(rec.Body.String(), `"decorations.not_owned"`) {
		t.Fatalf("unexpected unowned equip response: %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}

	// Admin grant + user equip + admin revoke + admin catalog delete.
	grantReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/users/42/decorations", bytes.NewBufferString(`{"itemId":"frame-1","expiresAt":"2027-01-01T00:00:00Z"}`))
	grantReq.SetPathValue("uid", "42")
	rec = httptest.NewRecorder()
	routes["POST /api/v1/admin/users/{uid}/decorations"].Handle.ServeHTTP(rec, grantReq)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"itemId":"frame-1"`) {
		t.Fatalf("unexpected grant response: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/decorations/equipped"].Handle.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/me/decorations/equipped", bytes.NewBufferString(`{"avatarFrameItemId":"frame-1"}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"avatarFrameItemId":"frame-1"`) {
		t.Fatalf("unexpected equip response: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/decorations"].Handle.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me/decorations", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"avatarFrameItemId":"frame-1"`) {
		t.Fatalf("unexpected get me decorations: %d %s", rec.Code, rec.Body.String())
	}

	revokeReq := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/users/42/decorations/frame-1", nil)
	revokeReq.SetPathValue("uid", "42")
	revokeReq.SetPathValue("itemId", "frame-1")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/admin/users/{uid}/decorations/{itemId}"].Handle.ServeHTTP(rec, revokeReq)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("unexpected revoke response: %d %s", rec.Code, rec.Body.String())
	}

	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/decorations/catalog/frame-1", nil)
	delReq.SetPathValue("itemId", "frame-1")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/admin/decorations/catalog/{itemId}"].Handle.ServeHTTP(rec, delReq)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("unexpected catalog delete response: %d %s", rec.Code, rec.Body.String())
	}

	if len(aud.events) != 4 ||
		aud.events[0].Action.String() != "decorations.catalog.upsert" ||
		aud.events[1].Action.String() != "decorations.grant" ||
		aud.events[2].Action.String() != "decorations.revoke" ||
		aud.events[3].Action.String() != "decorations.catalog.delete" {
		t.Fatalf("unexpected audit events: %+v", aud.events)
	}
}
