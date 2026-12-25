package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/internal/contributions"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/internal/jumppolicy"
)

type testClock struct{ now time.Time }

func (c *testClock) Now() time.Time { return c.now }

type testGuard struct{ principal access.Principal }

func (g *testGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if g.principal.AccountID == "" {
			next(w, r, nil)
			return
		}
		p := g.principal
		next(w, r, &p)
	}
}
func (g *testGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.principal) }
}
func (g *testGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.principal) }
}
func (g *testGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.principal) }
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

type muxRoutes struct{ mux *http.ServeMux }

func (m *muxRoutes) AddRoute(rt transport.Route) error {
	if rt.Path == "/@{handle}" {
		m.mux.HandleFunc(rt.Method+" /{atHandle}", func(w http.ResponseWriter, r *http.Request) {
			raw := r.PathValue("atHandle")
			if !strings.HasPrefix(raw, "@") {
				http.NotFound(w, r)
				return
			}
			r.SetPathValue("handle", strings.TrimPrefix(raw, "@"))
			rt.Handle.ServeHTTP(w, r)
		})
		return nil
	}
	m.mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	return nil
}

type memCacheNS struct {
	mu    sync.Mutex
	items map[string]hotcache.Entry
	loads int
}

func (m *memCacheNS) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	m.mu.Lock()
	if e, ok := m.items[key]; ok {
		m.mu.Unlock()
		return e.Value, nil
	}
	m.mu.Unlock()
	e, err := load(ctx)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.loads++
	if e.TTL >= 0 {
		m.items[key] = e
	}
	m.mu.Unlock()
	return e.Value, nil
}
func (m *memCacheNS) Get(_ context.Context, key string) (any, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.items[key]
	return e.Value, ok
}
func (m *memCacheNS) Set(_ context.Context, key string, e hotcache.Entry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[key] = e
}
func (m *memCacheNS) Delete(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.items, key)
}
func (m *memCacheNS) Purge() {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.items)
}

type memCacheFactory struct{ ns *memCacheNS }

func (f memCacheFactory) Namespace(hotcache.Spec) (hotcache.Namespace, error) { return f.ns, nil }

type memAudit struct {
	mu     sync.Mutex
	events []audit.Event
}

func (a *memAudit) Record(_ context.Context, ev audit.Event) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, ev)
	return nil
}

type fakeConflictErr struct{}

func (fakeConflictErr) Error() string     { return "uid taken" }
func (fakeConflictErr) UIDConflict() bool { return true }

type memAccounts struct {
	mu    sync.Mutex
	byID  map[string]AccountSummary
	byUID map[int64]string
}

func newMemAccounts(rows ...AccountSummary) *memAccounts {
	m := &memAccounts{byID: map[string]AccountSummary{}, byUID: map[int64]string{}}
	for _, r := range rows {
		m.byID[r.AccountID] = r
		m.byUID[r.UID] = r.AccountID
	}
	return m
}
func (m *memAccounts) ByAccountID(_ context.Context, id string) (AccountSummary, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.byID[id]
	return v, ok, nil
}
func (m *memAccounts) ByUID(_ context.Context, uid int64) (AccountSummary, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.byUID[uid]
	if !ok {
		return AccountSummary{}, false, nil
	}
	return m.byID[id], true, nil
}
func (m *memAccounts) BatchByAccountIDs(_ context.Context, ids []string) (map[string]AccountSummary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]AccountSummary{}
	for _, id := range ids {
		if v, ok := m.byID[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}
func (m *memAccounts) BatchByUIDs(_ context.Context, uids []int64) (map[int64]AccountSummary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[int64]AccountSummary{}
	for _, u := range uids {
		if id, ok := m.byUID[u]; ok {
			out[u] = m.byID[id]
		}
	}
	return out, nil
}
func (m *memAccounts) SwapUID(_ context.Context, accountID string, newUID int64) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	acct, ok := m.byID[accountID]
	if !ok {
		return 0, api.ErrNotFound
	}
	if holder, taken := m.byUID[newUID]; taken && holder != accountID {
		return 0, fakeConflictErr{}
	}
	old := acct.UID
	delete(m.byUID, old)
	acct.UID = newUID
	m.byID[accountID] = acct
	m.byUID[newUID] = accountID
	return old, nil
}

type memProfiles struct {
	cards map[string]ProfileCard
}

func (m memProfiles) BatchByAccountIDs(_ context.Context, ids []string) (map[string]ProfileCard, error) {
	out := map[string]ProfileCard{}
	for _, id := range ids {
		if c, ok := m.cards[id]; ok {
			out[id] = c
		}
	}
	return out, nil
}
func (m memProfiles) BatchByUIDs(_ context.Context, _ []int64) (map[int64]ProfileCard, error) {
	return map[int64]ProfileCard{}, nil
}

type memVanityStore struct {
	mu       sync.Mutex
	seq      int
	handles  map[string]api.HandleRecord // accountID -> record
	byNorm   map[string]string           // normalized -> accountID
	vault    map[string]api.VaultEntry   // entryID -> entry
	rules    map[string][]api.SkipRule   // kind -> rules
	vouchers map[string]api.Voucher      // code -> voucher
}

func newMemVanityStore() *memVanityStore {
	return &memVanityStore{
		handles:  map[string]api.HandleRecord{},
		byNorm:   map[string]string{},
		vault:    map[string]api.VaultEntry{},
		rules:    map[string][]api.SkipRule{},
		vouchers: map[string]api.Voucher{},
	}
}

func (s *memVanityStore) nextID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%d", prefix, s.seq)
}

func (s *memVanityStore) GetHandleByNormalized(_ context.Context, norm string) (api.HandleRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	accID, ok := s.byNorm[norm]
	if !ok {
		return api.HandleRecord{}, false, nil
	}
	return s.handles[accID], true, nil
}
func (s *memVanityStore) GetHandleByAccountID(_ context.Context, accID string) (api.HandleRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.handles[accID]
	return rec, ok, nil
}
func (s *memVanityStore) UpsertHandle(_ context.Context, accID string, uid int64, handle, norm string, cooldownMillis, now int64) (api.HandleRecord, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if owner, exists := s.byNorm[norm]; exists && owner != accID {
		return api.HandleRecord{}, "", api.ErrHandleTaken
	}
	prev, hasPrev := s.handles[accID]
	if hasPrev && prev.NormalizedHandle != norm && cooldownMillis > 0 && now-prev.UpdatedAt < cooldownMillis {
		return api.HandleRecord{}, "", api.ErrHandleCooldown
	}
	prevNorm := ""
	createdAt := now
	if hasPrev {
		prevNorm = prev.NormalizedHandle
		createdAt = prev.CreatedAt
		delete(s.byNorm, prevNorm)
	}
	rec := api.HandleRecord{AccountID: accID, UID: uid, Handle: handle, NormalizedHandle: norm, CreatedAt: createdAt, UpdatedAt: now}
	s.handles[accID] = rec
	s.byNorm[norm] = accID
	return rec, prevNorm, nil
}
func (s *memVanityStore) DeleteHandle(_ context.Context, accID string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev, ok := s.handles[accID]
	if !ok {
		return "", false, nil
	}
	delete(s.handles, accID)
	delete(s.byNorm, prev.NormalizedHandle)
	return prev.NormalizedHandle, true, nil
}
func (s *memVanityStore) AdminReleaseHandle(_ context.Context, norm string) (api.HandleRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	accID, ok := s.byNorm[strings.ToLower(strings.TrimPrefix(strings.TrimSpace(norm), "@"))]
	if !ok {
		return api.HandleRecord{}, false, nil
	}
	rec := s.handles[accID]
	delete(s.handles, accID)
	delete(s.byNorm, rec.NormalizedHandle)
	return rec, true, nil
}
func (s *memVanityStore) UpdateHandleUID(_ context.Context, accID string, newUID int64, now int64) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.handles[accID]
	if !ok {
		return "", nil
	}
	rec.UID = newUID
	rec.UpdatedAt = now
	s.handles[accID] = rec
	return rec.NormalizedHandle, nil
}
func (s *memVanityStore) ListVault(_ context.Context, f api.VaultFilter) ([]api.VaultEntry, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.VaultEntry
	for _, v := range s.vault {
		if f.Kind != "" && v.Kind != f.Kind {
			continue
		}
		if f.Status != "" && v.Status != f.Status {
			continue
		}
		if f.Tier != "" && v.Tier != f.Tier {
			continue
		}
		out = append(out, v)
	}
	return out, int64(len(out)), nil
}
func (s *memVanityStore) CreateVaultEntry(_ context.Context, in api.CreateVaultEntryInput) (api.VaultEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !api.ValidKind(in.Kind) || in.Number < 1 {
		return api.VaultEntry{}, api.ErrInvalidInput
	}
	for _, v := range s.vault {
		if v.Kind == in.Kind && v.Number == in.Number {
			return api.VaultEntry{}, api.ErrConflict
		}
	}
	status := in.Status
	if status == "" {
		status = api.VaultStatusReserved
	}
	tier := in.Tier
	if tier == "" {
		tier = api.TierRare
	}
	e := api.VaultEntry{
		EntryID:   s.nextID("vault"),
		Kind:      in.Kind,
		Number:    in.Number,
		Status:    status,
		Tier:      tier,
		Note:      in.Note,
		CreatedBy: in.CreatedBy,
		CreatedAt: in.Now,
		UpdatedAt: in.Now,
	}
	s.vault[e.EntryID] = e
	return e, nil
}
func (s *memVanityStore) DeleteVaultEntry(_ context.Context, entryID string) (api.VaultEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.vault[entryID]
	if !ok {
		return api.VaultEntry{}, api.ErrNotFound
	}
	if e.Status == api.VaultStatusClaimed {
		return api.VaultEntry{}, api.ErrConflict
	}
	delete(s.vault, entryID)
	return e, nil
}
func (s *memVanityStore) ListSkipRules(_ context.Context, kind string) ([]api.SkipRule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if kind != "" {
		return slices.Clone(s.rules[kind]), nil
	}
	var all []api.SkipRule
	for _, list := range s.rules {
		all = append(all, list...)
	}
	return all, nil
}
func (s *memVanityStore) ReplaceSkipRules(_ context.Context, kind string, rules []api.SkipRule, actorID string, now int64) ([]api.SkipRule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	saved := make([]api.SkipRule, 0, len(rules))
	for _, r := range rules {
		if r.RuleID == "" {
			r.RuleID = s.nextID("rule")
		}
		r.Kind = kind
		r.UpdatedBy = actorID
		r.UpdatedAt = now
		saved = append(saved, r)
	}
	s.rules[kind] = saved
	return saved, nil
}
func (s *memVanityStore) ListUserVouchers(_ context.Context, accID string) ([]api.Voucher, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.Voucher
	for _, v := range s.vouchers {
		if v.OwnerAccountID == accID || v.RedeemedByAccountID == accID {
			out = append(out, v)
		}
	}
	return out, nil
}
func (s *memVanityStore) ListAdminVouchers(_ context.Context, filter api.VoucherFilter) ([]api.Voucher, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.Voucher
	q := strings.ToLower(strings.TrimSpace(filter.Query))
	for _, v := range s.vouchers {
		if filter.Status != "" && filter.Status != "all" && v.Status != filter.Status {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(v.VoucherCode+" "+v.Note+" "+v.OwnerAccountID), q) {
			continue
		}
		out = append(out, v)
	}
	return out, int64(len(out)), nil
}
func (s *memVanityStore) RevokeVoucher(_ context.Context, codeOrID string, _ int64) (api.Voucher, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	upper := strings.ToUpper(strings.TrimSpace(codeOrID))
	for code, v := range s.vouchers {
		if code == upper || v.VoucherID == codeOrID {
			if v.Status == api.VoucherStatusRedeemed {
				return api.Voucher{}, api.ErrVoucherAlreadyRedeemed
			}
			if v.Status == api.VoucherStatusRevoked {
				return api.Voucher{}, api.ErrVoucherRevoked
			}
			v.Status = api.VoucherStatusRevoked
			s.vouchers[code] = v
			return v, nil
		}
	}
	return api.Voucher{}, api.ErrVoucherNotFound
}
func (s *memVanityStore) IssueVoucher(_ context.Context, in api.IssueVoucherInput) (api.Voucher, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	code := strings.ToUpper(strings.TrimSpace(in.VoucherCode))
	if code == "" {
		code = strings.ToUpper(s.nextID("VN"))
	}
	if _, exists := s.vouchers[code]; exists {
		return api.Voucher{}, api.ErrConflict
	}
	v := api.Voucher{
		VoucherID:      s.nextID("vch"),
		VoucherCode:    code,
		TargetUID:      in.TargetUID,
		AllowedTiers:   slices.Clone(in.AllowedTiers),
		OwnerAccountID: in.OwnerAccountID,
		Status:         api.VoucherStatusActive,
		Note:           in.Note,
		IssuedBy:       in.IssuedBy,
		ExpiresAt:      in.ExpiresAt,
		CreatedAt:      in.Now,
	}
	s.vouchers[code] = v
	return v, nil
}
func (s *memVanityStore) ReserveVoucherForRedeem(_ context.Context, code, accID string, reqUID *int64, now int64) (api.RedeemReservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.vouchers[strings.ToUpper(code)]
	if !ok {
		return api.RedeemReservation{}, api.ErrVoucherNotFound
	}
	if v.Status != api.VoucherStatusActive {
		return api.RedeemReservation{}, api.ErrVoucherAlreadyRedeemed
	}
	if v.ExpiresAt != nil && *v.ExpiresAt <= now {
		return api.RedeemReservation{}, api.ErrVoucherExpired
	}
	if v.OwnerAccountID != "" && v.OwnerAccountID != accID {
		return api.RedeemReservation{}, api.ErrForbidden
	}
	var target int64
	isTargeted := v.TargetUID != nil && *v.TargetUID > 0
	if isTargeted {
		target = *v.TargetUID
	} else {
		if reqUID == nil || *reqUID < 1 {
			return api.RedeemReservation{}, api.ErrInvalidInput
		}
		target = *reqUID
	}

	res := api.RedeemReservation{Voucher: v, TargetUID: target}
	for id, ve := range s.vault {
		if ve.Kind == api.KindUID && ve.Number == target {
			if ve.Status == api.VaultStatusClaimed {
				return api.RedeemReservation{}, api.ErrVaultUnavailable
			}
			if !isTargeted && ve.Status != api.VaultStatusAvailable {
				return api.RedeemReservation{}, api.ErrVaultUnavailable
			}
			res.HadVaultEntry = true
			res.VaultEntryID = id
			res.PrevVaultStatus = ve.Status
			ve.Status = api.VaultStatusClaimed
			ve.AssignedAccountID = accID
			s.vault[id] = ve
			break
		}
	}
	if !isTargeted && !res.HadVaultEntry {
		return api.RedeemReservation{}, api.ErrVaultUnavailable
	}
	v.Status = "redeeming"
	s.vouchers[v.VoucherCode] = v
	return res, nil
}
func (s *memVanityStore) FinalizeVoucherRedeem(_ context.Context, res api.RedeemReservation, accID string, oldUID, newUID, now int64) (api.Voucher, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.vouchers[res.Voucher.VoucherCode]
	v.Status = api.VoucherStatusRedeemed
	v.RedeemedByAccountID = accID
	v.RedeemedUID = &newUID
	v.PreviousUID = &oldUID
	v.RedeemedAt = &now
	s.vouchers[v.VoucherCode] = v
	return v, nil
}
func (s *memVanityStore) RollbackVoucherRedeem(_ context.Context, res api.RedeemReservation, _ int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.vouchers[res.Voucher.VoucherCode]
	v.Status = api.VoucherStatusActive
	s.vouchers[v.VoucherCode] = v
	if res.HadVaultEntry {
		ve := s.vault[res.VaultEntryID]
		ve.Status = res.PrevVaultStatus
		ve.AssignedAccountID = ""
		s.vault[res.VaultEntryID] = ve
	}
	return nil
}
func (s *memVanityStore) ExportAccountData(ctx context.Context, accID string) (api.ExportBundle, error) {
	h, ok, _ := s.GetHandleByAccountID(ctx, accID)
	v, _ := s.ListUserVouchers(ctx, accID)
	b := api.ExportBundle{Vouchers: v}
	if ok {
		b.Handle = &h
	}
	return b, nil
}
func (s *memVanityStore) CleanupAccountData(ctx context.Context, accID string) error {
	_, _, err := s.DeleteHandle(ctx, accID)
	return err
}

type memReloader struct {
	st     *memVanityStore
	engine *jumppolicy.Engine
}

func (r *memReloader) Reload(_ context.Context) error {
	r.st.mu.Lock()
	rules := slices.Clone(r.st.rules[api.KindUID])
	var nums []int64
	for _, ve := range r.st.vault {
		if ve.Kind == api.KindUID {
			nums = append(nums, ve.Number)
		}
	}
	r.st.mu.Unlock()
	r.engine.ReplaceSnapshot(rules, nums)
	return nil
}
func (r *memReloader) UpdateRules(_ context.Context, kind string, rules []api.SkipRule) error {
	if kind != api.KindUID {
		return nil
	}
	r.st.mu.Lock()
	var nums []int64
	for _, ve := range r.st.vault {
		if ve.Kind == api.KindUID {
			nums = append(nums, ve.Number)
		}
	}
	r.st.mu.Unlock()
	r.engine.ReplaceSnapshot(rules, nums)
	return nil
}

func doReq(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestVanityHandlesShortLinksHotReloadAndVoucherUIDSwap(t *testing.T) {
	clk := &testClock{now: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)}
	st := newMemVanityStore()
	engine := jumppolicy.NewEngine(nil, nil)
	reloader := &memReloader{st: st, engine: engine}
	cacheNS := &memCacheNS{items: map[string]hotcache.Entry{}}
	aud := &memAudit{}
	accts := newMemAccounts(
		AccountSummary{AccountID: "acc-alice", UID: 10042, Roles: []string{"user"}},
		AccountSummary{AccountID: "acc-bob", UID: 10099, Roles: []string{"user"}},
		AccountSummary{AccountID: "acc-admin", UID: 1, Roles: []string{"admin"}},
	)
	profiles := memProfiles{cards: map[string]ProfileCard{
		"acc-alice": {AccountID: "acc-alice", UID: 10042, Username: "alice", Nickname: "AliceChan"},
	}}
	guard := &testGuard{principal: access.Principal{AccountID: "acc-alice", UID: 10042}}
	mux := http.NewServeMux()
	if err := (Handlers{
		Store:     st,
		Reloader:  reloader,
		Accounts:  accts,
		VanityUID: accts,
		Profiles:  profiles,
		HotCache:  memCacheFactory{ns: cacheNS},
		Guard:     guard,
		Responder: testResponder{},
		Audit:     aud,
		Clock:     clk,
	}).Register(&muxRoutes{mux: mux}); err != nil {
		t.Fatal(err)
	}

	// 1. Reserved handles like "admin", "api", "system", "support", "root" must be blocked!
	for _, reserved := range []string{"admin", "api", "system", "support", "root"} {
		rr := doReq(t, mux, http.MethodPut, "/api/v1/me/handle", map[string]any{"handle": reserved})
		if rr.Code != http.StatusUnprocessableEntity {
			t.Fatalf("reserved handle %q: status=%d body=%s", reserved, rr.Code, rr.Body.String())
		}
	}

	// 2. Claim valid personal handle & resolve via both /api/v1/handles/{handle} AND /@{handle} (hotcache verified!).
	rr := doReq(t, mux, http.MethodPut, "/api/v1/me/handle", map[string]any{"handle": "Reina_0721"})
	if rr.Code != http.StatusOK {
		t.Fatalf("put handle: status=%d body=%s", rr.Code, rr.Body.String())
	}
	for _, endpoint := range []string{"/@reina_0721", "/api/v1/handles/Reina_0721"} {
		rr = doReq(t, mux, http.MethodGet, endpoint, nil)
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s: status=%d body=%s", endpoint, rr.Code, rr.Body.String())
		}
		var env struct {
			Data handleProfileDTO `json:"data"`
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		if env.Data.UID != 10042 || env.Data.Nickname != "AliceChan" || env.Data.CanonicalPath != "/users/10042" {
			t.Fatalf("GET %s unexpected card: %+v", endpoint, env.Data)
		}
	}
	if cacheNS.loads != 1 {
		t.Fatalf("expected 1 hotcache load across 2 requests, got %d", cacheNS.loads)
	}

	// 3. Admin updates skip rules -> hot-reloads atomic.Pointer jump engine immediately!
	guard.principal = access.Principal{AccountID: "acc-admin", UID: 1}
	if got := engine.NextEligible(8888); got != 8888 {
		t.Fatalf("before PUT skip-rules: NextEligible(8888)=%d", got)
	}
	rr = doReq(t, mux, http.MethodPut, "/api/v1/admin/vanity/skip-rules", map[string]any{
		"kind": "uid",
		"rules": []map[string]any{
			{"ruleId": "r-rep", "patternType": "repeating", "minDigits": 4, "enabled": true},
			{"ruleId": "r-pal", "patternType": "palindrome", "minDigits": 5, "enabled": true},
		},
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("PUT skip-rules: status=%d body=%s", rr.Code, rr.Body.String())
	}
	if got := engine.NextEligible(8888); got != 8889 {
		t.Fatalf("after hot-reload: NextEligible(8888)=%d, want 8889", got)
	}
	if got := engine.NextEligible(12321); got != 12322 {
		t.Fatalf("after hot-reload: NextEligible(12321)=%d, want 12322", got)
	}

	// 4. Admin reserves vault UID 888 and issues targeted voucher to Alice.
	rr = doReq(t, mux, http.MethodPost, "/api/v1/admin/vanity/vault", map[string]any{
		"kind": "uid", "number": 888, "status": "available", "tier": "legendary",
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("POST vault: status=%d body=%s", rr.Code, rr.Body.String())
	}
	if got := engine.NextEligible(888); got != 889 {
		t.Fatalf("vault UID 888 must be skipped in jump engine: got %d", got)
	}

	rr = doReq(t, mux, http.MethodPost, "/api/v1/admin/vanity/vouchers", map[string]any{
		"voucherCode": "LUCKY-888",
		"targetUid":   888,
		"ownerUid":    10042,
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("POST vouchers: status=%d body=%s", rr.Code, rr.Body.String())
	}

	// 5. Alice redeems voucher -> atomic SwapUID (10042 -> 888) preserving accountId "acc-alice" AND updating /@reina_0721!
	guard.principal = access.Principal{AccountID: "acc-alice", UID: 10042}
	rr = doReq(t, mux, http.MethodPost, "/api/v1/me/vanity/vouchers/redeem", map[string]any{"voucherCode": "lucky-888"})
	if rr.Code != http.StatusOK {
		t.Fatalf("redeem voucher: status=%d body=%s", rr.Code, rr.Body.String())
	}
	var redeemEnv struct {
		Data redeemVoucherReply `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &redeemEnv); err != nil {
		t.Fatal(err)
	}
	if redeemEnv.Data.PreviousUID != 10042 || redeemEnv.Data.NewUID != 888 {
		t.Fatalf("unexpected swap result: %+v", redeemEnv.Data)
	}

	// Double-redeem must fail with 409 Conflict.
	rr = doReq(t, mux, http.MethodPost, "/api/v1/me/vanity/vouchers/redeem", map[string]any{"voucherCode": "LUCKY-888"})
	if rr.Code != http.StatusConflict {
		t.Fatalf("double redeem status=%d, want 409", rr.Code)
	}

	// /@reina_0721 must now resolve to new canonical UID 888 (cache was invalidated!).
	rr = doReq(t, mux, http.MethodGet, "/@reina_0721", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /@reina_0721 after swap: %d", rr.Code)
	}
	var afterEnv struct {
		Data handleProfileDTO `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &afterEnv); err != nil {
		t.Fatal(err)
	}
	if afterEnv.Data.UID != 888 || afterEnv.Data.CanonicalPath != "/users/888" {
		t.Fatalf("expected updated canonical UID 888, got %+v", afterEnv.Data)
	}

	// 6. Verify dataexport + cleanup hooks work cleanly.
	expBytes, err := contributions.NewExportSource(st).Export(context.Background(), "acc-alice")
	if err != nil || !strings.Contains(string(expBytes), "Reina_0721") || !strings.Contains(string(expBytes), "LUCKY-888") {
		t.Fatalf("unexpected export: err=%v body=%s", err, string(expBytes))
	}
	if err := contributions.NewCleanupHook(st).AnonymizeAccount(context.Background(), "acc-alice"); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if _, found, _ := st.GetHandleByAccountID(context.Background(), "acc-alice"); found {
		t.Fatal("expected handle removed on account cleanup")
	}
	if len(aud.events) < 4 {
		t.Fatalf("expected static audit events recorded, got %d", len(aud.events))
	}
}
