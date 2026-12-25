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
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/internal/contributions"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/internal/raffle"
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
func (c *testClock) Set(t time.Time) {
	c.mu.Lock()
	c.now = t
	c.mu.Unlock()
}

type headerPrincipalGuard struct {
	mu      sync.RWMutex
	defaultP access.Principal
}

func (g *headerPrincipalGuard) principalFor(r *http.Request) (access.Principal, bool) {
	if acc := r.Header.Get("X-Test-Account"); acc != "" {
		var uid int64 = 100
		_, _ = fmt.Sscanf(r.Header.Get("X-Test-UID"), "%d", &uid)
		return access.Principal{AccountID: acc, UID: uid}, true
	}
	g.mu.RLock()
	p := g.defaultP
	g.mu.RUnlock()
	if p.AccountID == "" {
		return access.Principal{}, false
	}
	return p, true
}
func (g *headerPrincipalGuard) Set(p access.Principal) {
	g.mu.Lock()
	g.defaultP = p
	g.mu.Unlock()
}
func (g *headerPrincipalGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := g.principalFor(r)
		if !ok {
			next(w, r, nil)
			return
		}
		next(w, r, &p)
	}
}
func (g *headerPrincipalGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := g.principalFor(r)
		next(w, r, p)
	}
}
func (g *headerPrincipalGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := g.principalFor(r)
		next(w, r, p)
	}
}
func (g *headerPrincipalGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := g.principalFor(r)
		next(w, r, p)
	}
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

type testMux struct{ mux *http.ServeMux }

func (m *testMux) AddRoute(rt transport.Route) error {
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

type memRuntimeCfg struct {
	mu  sync.RWMutex
	raw []byte
}

func (m *memRuntimeCfg) SetJSON(raw string) {
	m.mu.Lock()
	m.raw = []byte(raw)
	m.mu.Unlock()
}
func (m *memRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != "playgrounds" {
		return nil, 0, false, nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if len(m.raw) == 0 {
		return nil, 0, false, nil
	}
	return slices.Clone(m.raw), 1, true, nil
}

type memAccounts struct {
	byID        map[string]AccountSummary
	byUID       map[int64]AccountSummary
	originalUID map[string]int64
}

func newMemAccounts(rows ...AccountSummary) *memAccounts {
	m := &memAccounts{
		byID:        map[string]AccountSummary{},
		byUID:       map[int64]AccountSummary{},
		originalUID: map[string]int64{},
	}
	for _, r := range rows {
		m.byID[r.AccountID] = r
		m.byUID[r.UID] = r
	}
	return m
}
func (m *memAccounts) SwapUID(accountID string, newUID int64) {
	cur, ok := m.byID[accountID]
	if !ok {
		return
	}
	if _, recorded := m.originalUID[accountID]; !recorded {
		m.originalUID[accountID] = cur.UID
	}
	delete(m.byUID, cur.UID)
	cur.UID = newUID
	m.byID[accountID] = cur
	m.byUID[newUID] = cur
}
func (m *memAccounts) FoundingUID(_ context.Context, accountID string) (int64, bool, bool, error) {
	cur, ok := m.byID[accountID]
	if !ok {
		return 0, false, false, nil
	}
	if orig, swapped := m.originalUID[accountID]; swapped {
		return orig, true, true, nil
	}
	return cur.UID, false, true, nil
}
func (m *memAccounts) ByAccountID(_ context.Context, id string) (AccountSummary, bool, error) {
	v, ok := m.byID[id]
	return v, ok, nil
}
func (m *memAccounts) ByUID(_ context.Context, uid int64) (AccountSummary, bool, error) {
	v, ok := m.byUID[uid]
	return v, ok, nil
}
func (m *memAccounts) BatchByAccountIDs(_ context.Context, ids []string) (map[string]AccountSummary, error) {
	out := map[string]AccountSummary{}
	for _, id := range ids {
		if v, ok := m.byID[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}
func (m *memAccounts) BatchByUIDs(_ context.Context, uids []int64) (map[int64]AccountSummary, error) {
	out := map[int64]AccountSummary{}
	for _, u := range uids {
		if v, ok := m.byUID[u]; ok {
			out[u] = v
		}
	}
	return out, nil
}

type memAudit struct {
	mu     sync.Mutex
	events []audit.Event
}

func (a *memAudit) Record(_ context.Context, ev audit.Event) error {
	a.mu.Lock()
	a.events = append(a.events, ev)
	a.mu.Unlock()
	return nil
}

// Thread-safe in-memory store faithfully enforcing all unique indexes, atomic cert sequences,
// immutable raffle results, and conditional atomic airdrop quota decrements.
type memPlaygroundsStore struct {
	mu            sync.Mutex
	idSeq         int
	certSeq       map[string]int64
	achievements  map[string]api.AchievementDefinition
	unlocks       map[string]api.AchievementUnlock // achID+"|"+accID -> unlock
	raffles       map[string]api.FloorRaffle
	raffleResults map[string]api.FloorRaffleOutcome
	themes        map[string]api.FestivalTheme
	airdrops      map[string]api.PassphraseAirdrop
	airdropClaims map[string]api.AirdropClaim // airdropID+"|"+accID -> claim
	capsules      map[string]api.TimeCapsule
}

func newMemPlaygroundsStore() *memPlaygroundsStore {
	return &memPlaygroundsStore{
		certSeq:       map[string]int64{},
		achievements:  map[string]api.AchievementDefinition{},
		unlocks:       map[string]api.AchievementUnlock{},
		raffles:       map[string]api.FloorRaffle{},
		raffleResults: map[string]api.FloorRaffleOutcome{},
		themes:        map[string]api.FestivalTheme{},
		airdrops:      map[string]api.PassphraseAirdrop{},
		airdropClaims: map[string]api.AirdropClaim{},
		capsules:      map[string]api.TimeCapsule{},
	}
}

func (s *memPlaygroundsStore) nextID(prefix string) string {
	s.idSeq++
	return fmt.Sprintf("%s-%d", prefix, s.idSeq)
}

func (s *memPlaygroundsStore) ListAchievements(_ context.Context, includeDisabled bool) ([]api.AchievementDefinition, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.AchievementDefinition
	for _, d := range s.achievements {
		if !includeDisabled && !d.Enabled {
			continue
		}
		out = append(out, d)
	}
	return out, nil
}
func (s *memPlaygroundsStore) GetAchievement(_ context.Context, id string) (api.AchievementDefinition, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.achievements[id]
	return v, ok, nil
}
func (s *memPlaygroundsStore) CreateAchievement(_ context.Context, in api.CreateAchievementInput) (api.AchievementDefinition, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if in.AchievementID == "" || in.Title == "" || !api.ValidCriteriaType(in.CriteriaType) {
		return api.AchievementDefinition{}, api.ErrInvalidInput
	}
	if _, exists := s.achievements[in.AchievementID]; exists {
		return api.AchievementDefinition{}, api.ErrConflict
	}
	def := api.AchievementDefinition{
		AchievementID:     in.AchievementID,
		Title:             in.Title,
		Description:       in.Description,
		ClueText:          in.ClueText,
		IconKey:           in.IconKey,
		Category:          in.Category,
		CertPrefix:        in.CertPrefix,
		CriteriaType:      in.CriteriaType,
		MinAccountAgeDays: in.MinAccountAgeDays,
		MaxUID:            in.MaxUID,
		ClaimCodeHash:     api.HashPassphrase(in.ClaimCode),
		MaxSupply:         in.MaxSupply,
		Hidden:            in.Hidden,
		Enabled:           in.Enabled,
		SortOrder:         in.SortOrder,
		CreatedBy:         in.ActorAccountID,
		CreatedAt:         in.Now,
		UpdatedAt:         in.Now,
	}
	s.achievements[def.AchievementID] = def
	return def, nil
}
func (s *memPlaygroundsStore) PatchAchievement(_ context.Context, id string, in api.PatchAchievementInput) (api.AchievementDefinition, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	def, ok := s.achievements[id]
	if !ok {
		return api.AchievementDefinition{}, api.ErrNotFound
	}
	if in.Title != nil {
		def.Title = *in.Title
	}
	if in.Enabled != nil {
		def.Enabled = *in.Enabled
	}
	def.UpdatedAt = in.Now
	s.achievements[id] = def
	return def, nil
}
func (s *memPlaygroundsStore) DeleteAchievement(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.achievements[id]; !ok {
		return api.ErrNotFound
	}
	delete(s.achievements, id)
	return nil
}
func (s *memPlaygroundsStore) ListUserAchievements(_ context.Context, accID string) ([]api.AchievementUnlock, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.AchievementUnlock
	for _, u := range s.unlocks {
		if u.AccountID == accID {
			out = append(out, u)
		}
	}
	return out, nil
}
func (s *memPlaygroundsStore) ListUserAchievementsByUID(_ context.Context, uid int64) ([]api.AchievementUnlock, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.AchievementUnlock
	for _, u := range s.unlocks {
		if u.UID == uid {
			out = append(out, u)
		}
	}
	return out, nil
}
func (s *memPlaygroundsStore) UnlockAchievement(_ context.Context, achID, accID string, uid int64, grantedBy, reason string, now int64) (api.AchievementUnlock, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	def, ok := s.achievements[achID]
	if !ok {
		return api.AchievementUnlock{}, api.ErrNotFound
	}
	if !def.Enabled && grantedBy == "" {
		return api.AchievementUnlock{}, api.ErrDisabled
	}
	key := achID + "|" + accID
	if _, exists := s.unlocks[key]; exists {
		return api.AchievementUnlock{}, api.ErrAlreadyUnlocked
	}
	if def.MaxSupply > 0 && def.UnlockCount >= def.MaxSupply {
		return api.AchievementUnlock{}, api.ErrSupplyExhausted
	}
	s.certSeq[achID]++
	num := s.certSeq[achID]
	def.UnlockCount++
	s.achievements[achID] = def
	u := api.AchievementUnlock{
		UnlockID:      s.nextID("ulk"),
		AchievementID: achID,
		AccountID:     accID,
		UID:           uid,
		CertNumber:    num,
		CertLabel:     api.FormatCertNumber(num),
		CertCode:      api.FormatCertCode(def.CertPrefix, num),
		GrantedBy:     grantedBy,
		Reason:        reason,
		UnlockedAt:    now,
	}
	s.unlocks[key] = u
	return u, nil
}

func (s *memPlaygroundsStore) CreateRaffle(_ context.Context, in api.CreateRaffleInput) (api.FloorRaffle, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := api.FloorRaffle{
		RaffleID:          s.nextID("raf"),
		CreatorAccountID:  in.CreatorAccountID,
		CreatorUID:        in.CreatorUID,
		TargetType:        in.TargetType,
		TargetRef:         in.TargetRef,
		Title:             in.Title,
		Description:       in.Description,
		DrawMode:          in.DrawMode,
		TailNumbers:       slices.Clone(in.TailNumbers),
		WinnerCount:       in.WinnerCount,
		DrawAt:            in.DrawAt,
		MinAccountAgeDays: in.MinAccountAgeDays,
		MinLevel:          in.MinLevel,
		DedupeByAccount:   in.DedupeByAccount,
		PublicSeed:        in.PublicSeed,
		Status:            api.RaffleStatusOpen,
		CreatedAt:         in.Now,
		UpdatedAt:         in.Now,
	}
	s.raffles[r.RaffleID] = r
	return r, nil
}
func (s *memPlaygroundsStore) GetRaffle(_ context.Context, id string) (api.FloorRaffle, *api.FloorRaffleOutcome, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.raffles[id]
	if !ok {
		return api.FloorRaffle{}, nil, false, nil
	}
	if out, hasOut := s.raffleResults[id]; hasOut {
		cp := out
		return r, &cp, true, nil
	}
	return r, nil, true, nil
}
func (s *memPlaygroundsStore) ListRaffles(_ context.Context, status string, page, pageSize int) ([]api.FloorRaffle, map[string]api.FloorRaffleOutcome, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.FloorRaffle
	outcomes := map[string]api.FloorRaffleOutcome{}
	for _, r := range s.raffles {
		if status != "" && status != "all" && r.Status != status {
			continue
		}
		out = append(out, r)
		if oc, ok := s.raffleResults[r.RaffleID]; ok {
			outcomes[r.RaffleID] = oc
		}
	}
	total := int64(len(out))
	start := (page - 1) * pageSize
	if start > len(out) {
		start = len(out)
	}
	return out[start:min(start+pageSize, len(out))], outcomes, total, nil
}
func (s *memPlaygroundsStore) SaveRaffleOutcome(_ context.Context, outcome api.FloorRaffleOutcome) (api.FloorRaffleOutcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.raffleResults[outcome.RaffleID]; exists {
		return api.FloorRaffleOutcome{}, api.ErrAlreadyDrawn
	}
	s.raffleResults[outcome.RaffleID] = outcome
	if r, ok := s.raffles[outcome.RaffleID]; ok {
		r.Status = api.RaffleStatusDrawn
		t := outcome.DrawnAt
		r.DrawnAt = &t
		s.raffles[outcome.RaffleID] = r
	}
	return outcome, nil
}

func (s *memPlaygroundsStore) ListFestivalThemes(_ context.Context) ([]api.FestivalTheme, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.FestivalTheme
	for _, t := range s.themes {
		out = append(out, t)
	}
	return out, nil
}
func (s *memPlaygroundsStore) GetFestivalTheme(_ context.Context, id string) (api.FestivalTheme, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.themes[id]
	return t, ok, nil
}
func (s *memPlaygroundsStore) CreateFestivalTheme(_ context.Context, in api.CreateFestivalThemeInput) (api.FestivalTheme, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if in.ThemeID == "" || in.Name == "" || in.EndAt <= in.StartAt {
		return api.FestivalTheme{}, api.ErrInvalidInput
	}
	if _, exists := s.themes[in.ThemeID]; exists {
		return api.FestivalTheme{}, api.ErrConflict
	}
	t := api.FestivalTheme{
		ThemeID:          in.ThemeID,
		Name:             in.Name,
		Description:      in.Description,
		LogoURL:          in.LogoURL,
		ParticlePreset:   in.ParticlePreset,
		ProgressIconURL:  in.ProgressIconURL,
		SkinKey:          in.SkinKey,
		AccentColor:      in.AccentColor,
		BannerText:       in.BannerText,
		Priority:         in.Priority,
		StartAt:          in.StartAt,
		EndAt:            in.EndAt,
		Enabled:          in.Enabled,
		KillSwitch:       in.KillSwitch,
		PreviewOnly:      in.PreviewOnly,
		PreviewAllowUIDs: slices.Clone(in.PreviewAllowUIDs),
		Version:          1,
		UpdatedBy:        in.ActorAccountID,
		CreatedAt:        in.Now,
		UpdatedAt:        in.Now,
	}
	s.themes[t.ThemeID] = t
	return t, nil
}
func (s *memPlaygroundsStore) PatchFestivalTheme(_ context.Context, id string, in api.PatchFestivalThemeInput) (api.FestivalTheme, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.themes[id]
	if !ok {
		return api.FestivalTheme{}, api.ErrNotFound
	}
	if in.Name != nil {
		t.Name = *in.Name
	}
	if in.KillSwitch != nil {
		t.KillSwitch = *in.KillSwitch
	}
	if in.Enabled != nil {
		t.Enabled = *in.Enabled
	}
	if in.PreviewOnly != nil {
		t.PreviewOnly = *in.PreviewOnly
	}
	t.Version++
	t.UpdatedAt = in.Now
	s.themes[id] = t
	return t, nil
}
func (s *memPlaygroundsStore) DeleteFestivalTheme(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.themes[id]; !ok {
		return api.ErrNotFound
	}
	delete(s.themes, id)
	return nil
}
func (s *memPlaygroundsStore) FindActiveFestivalThemes(_ context.Context, now int64) ([]api.FestivalTheme, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.FestivalTheme
	for _, t := range s.themes {
		if t.Enabled && !t.KillSwitch && t.StartAt <= now && now < t.EndAt {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b api.FestivalTheme) int {
		if a.Priority != b.Priority {
			if a.Priority > b.Priority {
				return -1
			}
			return 1
		}
		if a.UpdatedAt > b.UpdatedAt {
			return -1
		}
		return 1
	})
	return out, nil
}

func (s *memPlaygroundsStore) ListAirdrops(_ context.Context) ([]api.PassphraseAirdrop, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.PassphraseAirdrop
	for _, a := range s.airdrops {
		out = append(out, a)
	}
	return out, nil
}
func (s *memPlaygroundsStore) GetAirdrop(_ context.Context, id string) (api.PassphraseAirdrop, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.airdrops[id]
	return a, ok, nil
}
func (s *memPlaygroundsStore) GetAirdropByPassphraseHash(_ context.Context, hash string) (api.PassphraseAirdrop, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.airdrops {
		if a.PassphraseHash == hash {
			return a, true, nil
		}
	}
	return api.PassphraseAirdrop{}, false, nil
}
func (s *memPlaygroundsStore) CreateAirdrop(_ context.Context, in api.CreateAirdropInput) (api.PassphraseAirdrop, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	hash := api.HashPassphrase(in.Passphrase)
	for _, existing := range s.airdrops {
		if existing.PassphraseHash == hash {
			return api.PassphraseAirdrop{}, api.ErrConflict
		}
	}
	id := in.AirdropID
	if id == "" {
		id = s.nextID("drop")
	}
	a := api.PassphraseAirdrop{
		AirdropID:         id,
		Title:             in.Title,
		Description:       in.Description,
		PassphraseHash:    hash,
		PassphraseHint:    in.PassphraseHint,
		RewardType:        in.RewardType,
		RewardRef:         in.RewardRef,
		TotalQuota:        in.TotalQuota,
		RemainingQuota:    in.TotalQuota,
		MinAccountAgeDays: in.MinAccountAgeDays,
		Enabled:           in.Enabled,
		StartAt:           in.StartAt,
		EndAt:             in.EndAt,
		CreatedBy:         in.ActorAccountID,
		CreatedAt:         in.Now,
		UpdatedAt:         in.Now,
	}
	s.airdrops[id] = a
	return a, nil
}
func (s *memPlaygroundsStore) PatchAirdrop(_ context.Context, id string, in api.PatchAirdropInput) (api.PassphraseAirdrop, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.airdrops[id]
	if !ok {
		return api.PassphraseAirdrop{}, api.ErrNotFound
	}
	if in.Enabled != nil {
		a.Enabled = *in.Enabled
	}
	if in.RemainingQuota != nil {
		a.RemainingQuota = *in.RemainingQuota
	}
	a.UpdatedAt = in.Now
	s.airdrops[id] = a
	return a, nil
}
func (s *memPlaygroundsStore) DeleteAirdrop(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.airdrops[id]; !ok {
		return api.ErrNotFound
	}
	delete(s.airdrops, id)
	return nil
}
func (s *memPlaygroundsStore) ClaimAirdropAtomic(_ context.Context, airdrop api.PassphraseAirdrop, accID string, uid int64, now int64) (api.AirdropClaim, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := airdrop.AirdropID + "|" + accID
	if _, dup := s.airdropClaims[key]; dup {
		return api.AirdropClaim{}, 0, api.ErrAlreadyClaimed
	}
	cur, ok := s.airdrops[airdrop.AirdropID]
	if !ok || !cur.Enabled || now < cur.StartAt || now >= cur.EndAt || cur.RemainingQuota <= 0 {
		return api.AirdropClaim{}, 0, api.ErrQuotaExhausted
	}
	cur.RemainingQuota--
	cur.UpdatedAt = now
	s.airdrops[cur.AirdropID] = cur
	c := api.AirdropClaim{
		ClaimID:    s.nextID("clm"),
		AirdropID:  cur.AirdropID,
		AccountID:  accID,
		UID:        uid,
		RewardType: cur.RewardType,
		RewardRef:  cur.RewardRef,
		ClaimedAt:  now,
	}
	s.airdropClaims[key] = c
	return c, cur.RemainingQuota, nil
}

func (s *memPlaygroundsStore) CreateTimeCapsule(_ context.Context, in api.CreateTimeCapsuleInput) (api.TimeCapsule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tc := api.TimeCapsule{
		CapsuleID:     s.nextID("cap"),
		AccountID:     in.AccountID,
		UID:           in.UID,
		Title:         in.Title,
		Visibility:    in.Visibility,
		UnlockAt:      in.UnlockAt,
		SealedPayload: in.SealedPayload,
		SealedSummary: in.SealedSummary,
		CreatedAt:     in.Now,
		UpdatedAt:     in.Now,
	}
	s.capsules[tc.CapsuleID] = tc
	return tc, nil
}
func (s *memPlaygroundsStore) ListMyTimeCapsules(_ context.Context, accID string) ([]api.TimeCapsule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.TimeCapsule
	for _, tc := range s.capsules {
		if tc.AccountID == accID {
			out = append(out, tc)
		}
	}
	return out, nil
}
func (s *memPlaygroundsStore) GetTimeCapsule(_ context.Context, id string) (api.TimeCapsule, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tc, ok := s.capsules[id]
	return tc, ok, nil
}
func (s *memPlaygroundsStore) ListAdminTimeCapsules(_ context.Context, visibility, query string, page, pageSize int) ([]api.TimeCapsule, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.TimeCapsule
	q := strings.ToLower(strings.TrimSpace(query))
	for _, tc := range s.capsules {
		if visibility != "" && visibility != "all" && tc.Visibility != visibility {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(tc.Title+" "+tc.SealedSummary), q) {
			continue
		}
		out = append(out, tc)
	}
	total := int64(len(out))
	start := (page - 1) * pageSize
	if start > len(out) {
		start = len(out)
	}
	return out[start:min(start+pageSize, len(out))], total, nil
}
func (s *memPlaygroundsStore) AdminDeleteTimeCapsule(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.capsules[id]; !ok {
		return api.ErrNotFound
	}
	delete(s.capsules, id)
	return nil
}
func (s *memPlaygroundsStore) ExportAccountData(ctx context.Context, accID string) (api.ExportBundle, error) {
	unlocks, _ := s.ListUserAchievements(ctx, accID)
	capsules, _ := s.ListMyTimeCapsules(ctx, accID)
	return api.ExportBundle{Unlocks: unlocks, Capsules: capsules}, nil
}
func (s *memPlaygroundsStore) CleanupAccountData(_ context.Context, accID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, tc := range s.capsules {
		if tc.AccountID == accID {
			delete(s.capsules, id)
		}
	}
	return nil
}

func doReqWithHeaders(t *testing.T, h http.Handler, method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestPlaygroundsAchievementsRafflesFestivalAirdropsAndTimeCapsules(t *testing.T) {
	baseTime := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	clk := &testClock{now: baseTime}
	now := baseTime.UnixMilli()
	oldAcctTime := now - 30*millisPerDay
	newAltTime := now - 1*millisPerDay

	st := newMemPlaygroundsStore()
	cacheNS := &memCacheNS{items: map[string]hotcache.Entry{}}
	rcfg := &memRuntimeCfg{}
	aud := &memAudit{}
	accts := newMemAccounts(
		AccountSummary{AccountID: "acc-admin", UID: 1, Roles: []string{"admin"}, CreatedAt: oldAcctTime},
		AccountSummary{AccountID: "acc-alice", UID: 101, Roles: []string{"user"}, CreatedAt: oldAcctTime},
		AccountSummary{AccountID: "acc-bob", UID: 102, Roles: []string{"user"}, CreatedAt: oldAcctTime},
		AccountSummary{AccountID: "acc-alt", UID: 999, Roles: []string{"user"}, CreatedAt: newAltTime},
	)
	guard := &headerPrincipalGuard{defaultP: access.Principal{AccountID: "acc-admin", UID: 1}}
	mux := http.NewServeMux()
	if err := (Handlers{
		Store:      st,
		Accounts:   accts,
		RuntimeCfg: rcfg,
		HotCache:   memCacheFactory{ns: cacheNS},
		Guard:      guard,
		Responder:  testResponder{},
		Audit:      aud,
		Clock:      clk,
	}).Register(&testMux{mux: mux}); err != nil {
		t.Fatal(err)
	}

	// =========================================================================
	// 1. ACHIEVEMENTS: #0001, #0002 global monotonic certificates + no dupes!
	// =========================================================================
	rr := doReqWithHeaders(t, mux, http.MethodPost, "/api/v1/admin/achievements", map[string]any{
		"achievementId": "s1-egg",
		"title":         "Season 1 Secret Hunter",
		"certPrefix":    "S1-EGG",
		"criteriaType":  "claim_code",
		"claimCode":     "Doki Secret 2026",
		"maxSupply":     2,
	}, nil)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create achievement: %d %s", rr.Code, rr.Body.String())
	}

	// Wrong claim code rejected.
	rr = doReqWithHeaders(t, mux, http.MethodPost, "/api/v1/me/achievements/s1-egg/claim",
		map[string]any{"claimCode": "wrong"},
		map[string]string{"X-Test-Account": "acc-alice", "X-Test-UID": "101"},
	)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("wrong claimCode status=%d, want 403", rr.Code)
	}

	// Alice claims -> gets #0001.
	rr = doReqWithHeaders(t, mux, http.MethodPost, "/api/v1/me/achievements/s1-egg/claim",
		map[string]any{"claimCode": "  doki   secret 2026 "},
		map[string]string{"X-Test-Account": "acc-alice", "X-Test-UID": "101"},
	)
	if rr.Code != http.StatusCreated {
		t.Fatalf("alice claim: %d %s", rr.Code, rr.Body.String())
	}
	var aliceAch struct {
		Data achievementUnlockDTO `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &aliceAch); err != nil {
		t.Fatal(err)
	}
	if aliceAch.Data.CertNumber != 1 || aliceAch.Data.CertLabel != "#0001" || aliceAch.Data.CertCode != "S1-EGG-#0001" {
		t.Fatalf("unexpected alice cert: %+v", aliceAch.Data)
	}

	// Alice double-claim rejected with 409 and does NOT burn #0002!
	rr = doReqWithHeaders(t, mux, http.MethodPost, "/api/v1/me/achievements/s1-egg/claim",
		map[string]any{"claimCode": "doki secret 2026"},
		map[string]string{"X-Test-Account": "acc-alice", "X-Test-UID": "101"},
	)
	if rr.Code != http.StatusConflict {
		t.Fatalf("alice duplicate claim status=%d, want 409", rr.Code)
	}

	// Admin grants Bob -> gets #0002!
	rr = doReqWithHeaders(t, mux, http.MethodPost, "/api/v1/admin/users/102/achievements/s1-egg/grant",
		map[string]any{"reason": "community spotlight"}, nil,
	)
	if rr.Code != http.StatusCreated {
		t.Fatalf("grant bob: %d %s", rr.Code, rr.Body.String())
	}
	var bobAch struct {
		Data achievementUnlockDTO `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &bobAch); err != nil {
		t.Fatal(err)
	}
	if bobAch.Data.CertNumber != 2 || bobAch.Data.CertLabel != "#0002" {
		t.Fatalf("expected #0002 for bob, got %+v", bobAch.Data)
	}

	// Supply is now exhausted (maxSupply=2) -> 3rd user gets 409!
	rr = doReqWithHeaders(t, mux, http.MethodPost, "/api/v1/me/achievements/s1-egg/claim",
		map[string]any{"claimCode": "doki secret 2026"},
		map[string]string{"X-Test-Account": "acc-alt", "X-Test-UID": "999"},
	)
	if rr.Code != http.StatusConflict {
		t.Fatalf("exhausted supply status=%d, want 409", rr.Code)
	}

	// User badge wall shows Alice's #0001 cert.
	rr = doReqWithHeaders(t, mux, http.MethodGet, "/api/v1/users/101/achievements", nil, nil)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "#0001") {
		t.Fatalf("badge wall: %d %s", rr.Code, rr.Body.String())
	}

	// =========================================================================
	// 2. COMMENT FLOOR RAFFLE: verifiable SHA-256 seed + anti-alt hydration
	// =========================================================================
	rr = doReqWithHeaders(t, mux, http.MethodPost, "/api/v1/raffles", map[string]any{
		"targetType":        "video",
		"targetRef":         "DK10086",
		"title":             "10K Milestone Giveaway",
		"drawMode":          "verifiable_random",
		"winnerCount":       1,
		"drawAt":            now - 1000,
		"minAccountAgeDays": 7,
		"minLevel":          2,
		"publicSeed":        "doki-seed-2026",
	}, map[string]string{"X-Test-Account": "acc-alice", "X-Test-UID": "101"})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create raffle: %d %s", rr.Code, rr.Body.String())
	}
	var rafEnv struct {
		Data floorRaffleDTO `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &rafEnv); err != nil {
		t.Fatal(err)
	}
	raffleID := rafEnv.Data.RaffleID

	// Attempt draw with spoofed old accountCreatedAt on acc-alt -> server hydrates REAL age from accounts.directory@1 and filters acc-alt!
	rr = doReqWithHeaders(t, mux, http.MethodPost, "/api/v1/raffles/"+raffleID+"/draw", map[string]any{
		"entries": []map[string]any{
			{"floor": 1, "commentId": "cm-alt", "accountId": "acc-alt", "uid": 999, "accountCreatedAt": 1, "userLevel": 9},
			{"floor": 2, "commentId": "cm-bob", "accountId": "acc-bob", "uid": 102, "userLevel": 3},
		},
	}, map[string]string{"X-Test-Account": "acc-alice", "X-Test-UID": "101"})
	if rr.Code != http.StatusOK {
		t.Fatalf("draw raffle: %d %s", rr.Code, rr.Body.String())
	}
	var drawnEnv struct {
		Data floorRaffleDTO `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &drawnEnv); err != nil {
		t.Fatal(err)
	}
	if drawnEnv.Data.Result == nil || drawnEnv.Data.Result.FilteredAltCount != 1 || len(drawnEnv.Data.Result.Winners) != 1 || drawnEnv.Data.Result.Winners[0].AccountID != "acc-bob" {
		t.Fatalf("unexpected raffle draw outcome: %+v", drawnEnv.Data.Result)
	}
	wantProof := raffle.ProofHash("doki-seed-2026", raffleID, 2)
	if drawnEnv.Data.Result.Winners[0].ProofHash != wantProof {
		t.Fatalf("proofHash=%s, want %s", drawnEnv.Data.Result.Winners[0].ProofHash, wantProof)
	}

	// Re-drawing frozen raffle must fail with 409.
	rr = doReqWithHeaders(t, mux, http.MethodPost, "/api/v1/raffles/"+raffleID+"/draw", nil,
		map[string]string{"X-Test-Account": "acc-alice", "X-Test-UID": "101"},
	)
	if rr.Code != http.StatusConflict {
		t.Fatalf("re-draw status=%d, want 409", rr.Code)
	}

	// =========================================================================
	// 3. FESTIVAL THEME: hotcache + ETag / 304 + Kill-Switch
	// =========================================================================
	rr = doReqWithHeaders(t, mux, http.MethodPost, "/api/v1/admin/site/festival-themes", map[string]any{
		"themeId":        "summer-2026",
		"name":           "Summer Fireworks",
		"logoUrl":        "https://cdn.example/summer-logo.svg",
		"particlePreset": "fireworks",
		"skinKey":        "matsuri",
		"priority":       10,
		"startAt":        now - 3600_000,
		"endAt":          now + 3600_000,
	}, nil)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create festival theme: %d %s", rr.Code, rr.Body.String())
	}

	rr = doReqWithHeaders(t, mux, http.MethodGet, "/api/v1/site/festival-theme", nil, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET festival-theme: %d %s", rr.Code, rr.Body.String())
	}
	etag := rr.Header().Get("ETag")
	if etag == "" || !strings.Contains(rr.Body.String(), "summer-2026") {
		t.Fatalf("missing ETag or theme: etag=%q body=%s", etag, rr.Body.String())
	}

	// Second request with matching If-None-Match returns 304 Not Modified and hits hotcache!
	rr = doReqWithHeaders(t, mux, http.MethodGet, "/api/v1/site/festival-theme", nil, map[string]string{"If-None-Match": etag})
	if rr.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified on matching ETag, got %d", rr.Code)
	}
	if cacheNS.loads != 1 {
		t.Fatalf("expected hotcache 1 load, got %d", cacheNS.loads)
	}

	// Global kill-switch disables theme immediately!
	rcfg.SetJSON(`{"festivalKillSwitch": true}`)
	rr = doReqWithHeaders(t, mux, http.MethodGet, "/api/v1/site/festival-theme", nil, nil)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"killSwitched":true`) {
		t.Fatalf("expected killSwitched=true, got %d %s", rr.Code, rr.Body.String())
	}
	rcfg.SetJSON(`{"festivalKillSwitch": false}`)

	// =========================================================================
	// 4. PASSPHRASE AIRDROP: CONCURRENT 50-GOROUTINE ZERO-OVERSELL STRESS TEST
	// =========================================================================
	rr = doReqWithHeaders(t, mux, http.MethodPost, "/api/v1/admin/airdrops", map[string]any{
		"airdropId":  "drop-summer-5",
		"title":      "Limited 5-Slot Summer Frame",
		"passphrase": "HANABI 2026",
		"rewardType": "decoration",
		"rewardRef":  "frame-hanabi",
		"totalQuota": 5,
		"startAt":    now - 3600_000,
		"endAt":      now + 3600_000,
	}, nil)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create airdrop: %d %s", rr.Code, rr.Body.String())
	}

	var succeeded atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			res := doReqWithHeaders(t, mux, http.MethodPost, "/api/v1/airdrops/claim",
				map[string]any{"passphrase": "  hanabi   2026 "},
				map[string]string{
					"X-Test-Account": fmt.Sprintf("acc-racer-%d", idx),
					"X-Test-UID":     fmt.Sprintf("%d", 2000+idx),
				},
			)
			if res.Code == http.StatusCreated {
				succeeded.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if got := succeeded.Load(); got != 5 {
		t.Fatalf("ZERO-OVERSELL VIOLATION: %d claims succeeded for totalQuota=5", got)
	}
	drop, _, _ := st.GetAirdrop(context.Background(), "drop-summer-5")
	if drop.RemainingQuota != 0 {
		t.Fatalf("remainingQuota = %d, want 0", drop.RemainingQuota)
	}

	// =========================================================================
	// 5. TIME CAPSULE: STRICT REDACTION UNTIL unlockAt, AUTO-UNLOCK AT BOUNDARY
	// =========================================================================
	unlockTime := baseTime.Add(24 * time.Hour)
	rr = doReqWithHeaders(t, mux, http.MethodPost, "/api/v1/time-capsules", map[string]any{
		"title":         "Letter to Future Me",
		"visibility":    "public",
		"unlockAt":      unlockTime.UnixMilli(),
		"content":       "SUPER_SECRET_CAPSULE_MESSAGE_2027",
		"sealedSummary": "Open next summer!",
	}, map[string]string{"X-Test-Account": "acc-alice", "X-Test-UID": "101"})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create capsule: %d %s", rr.Code, rr.Body.String())
	}
	if strings.Contains(rr.Body.String(), "SUPER_SECRET_CAPSULE_MESSAGE_2027") {
		t.Fatal("capsule content leaked on creation before unlockAt!")
	}
	var capEnv struct {
		Data timeCapsuleDTO `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &capEnv); err != nil {
		t.Fatal(err)
	}
	capsuleID := capEnv.Data.CapsuleID

	// Create a private capsule to verify 403 for non-owners.
	rrPriv := doReqWithHeaders(t, mux, http.MethodPost, "/api/v1/time-capsules", map[string]any{
		"title":      "Private Diary",
		"visibility": "private",
		"unlockAt":   unlockTime.UnixMilli(),
		"content":    "PRIVATE_ONLY_SECRET",
	}, map[string]string{"X-Test-Account": "acc-alice", "X-Test-UID": "101"})
	var privEnv struct {
		Data timeCapsuleDTO `json:"data"`
	}
	_ = json.Unmarshal(rrPriv.Body.Bytes(), &privEnv)

	// At unlockAt - 1ms: MUST STILL BE REDACTED even for owner and in data export!
	clk.Set(unlockTime.Add(-1 * time.Millisecond))
	rr = doReqWithHeaders(t, mux, http.MethodGet, "/api/v1/time-capsules/"+capsuleID, nil,
		map[string]string{"X-Test-Account": "acc-alice", "X-Test-UID": "101"},
	)
	if rr.Code != http.StatusOK || strings.Contains(rr.Body.String(), "SUPER_SECRET_CAPSULE_MESSAGE_2027") {
		t.Fatalf("capsule leaked 1ms before unlockAt: %d %s", rr.Code, rr.Body.String())
	}
	rr = doReqWithHeaders(t, mux, http.MethodGet, "/api/v1/me/time-capsules", nil,
		map[string]string{"X-Test-Account": "acc-alice", "X-Test-UID": "101"},
	)
	if rr.Code != http.StatusOK || strings.Contains(rr.Body.String(), "SUPER_SECRET_CAPSULE_MESSAGE_2027") {
		t.Fatalf("me/time-capsules leaked before unlockAt: %d %s", rr.Code, rr.Body.String())
	}
	expBefore, err := contributions.NewExportSource(st, clk).Export(context.Background(), "acc-alice")
	if err != nil || strings.Contains(string(expBefore), "SUPER_SECRET_CAPSULE_MESSAGE_2027") {
		t.Fatalf("data export leaked sealed capsule before unlockAt: err=%v body=%s", err, string(expBefore))
	}

	// At exact boundary now == unlockAt: automatically unlocks for owner AND public viewers!
	clk.Set(unlockTime)
	rr = doReqWithHeaders(t, mux, http.MethodGet, "/api/v1/time-capsules/"+capsuleID, nil,
		map[string]string{"X-Test-Account": "acc-bob", "X-Test-UID": "102"},
	)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "SUPER_SECRET_CAPSULE_MESSAGE_2027") {
		t.Fatalf("public capsule failed to unlock at boundary: %d %s", rr.Code, rr.Body.String())
	}

	// Private capsule stays 403 Forbidden for non-owner even after unlockAt!
	rr = doReqWithHeaders(t, mux, http.MethodGet, "/api/v1/time-capsules/"+privEnv.Data.CapsuleID, nil,
		map[string]string{"X-Test-Account": "acc-bob", "X-Test-UID": "102"},
	)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("private capsule non-owner status=%d, want 403", rr.Code)
	}

	// Private capsule unlocks for owner!
	rr = doReqWithHeaders(t, mux, http.MethodGet, "/api/v1/time-capsules/"+privEnv.Data.CapsuleID, nil,
		map[string]string{"X-Test-Account": "acc-alice", "X-Test-UID": "101"},
	)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "PRIVATE_ONLY_SECRET") {
		t.Fatalf("private capsule owner unlock failed: %d %s", rr.Code, rr.Body.String())
	}

	// Cleanup hook clears user capsules cleanly.
	if err := contributions.NewCleanupHook(st).AnonymizeAccount(context.Background(), "acc-alice"); err != nil {
		t.Fatalf("cleanup hook: %v", err)
	}
	if left, _ := st.ListMyTimeCapsules(context.Background(), "acc-alice"); len(left) != 0 {
		t.Fatalf("expected 0 capsules after cleanup, got %d", len(left))
	}
}

type plainDirectoryOnly struct {
	*memAccounts
}

func TestFoundingUIDBadgeRejectsVanitySwappedAccountAndAllowsGenuineFounder(t *testing.T) {
	baseTime := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	clk := &testClock{now: baseTime}
	now := baseTime.UnixMilli()
	founderTime := now - 90*millisPerDay
	boundary101Time := now - 60*millisPerDay
	lateJoinerTime := now - 2*millisPerDay

	st := newMemPlaygroundsStore()
	accts := newMemAccounts(
		AccountSummary{AccountID: "acc-founder", UID: 42, Roles: []string{"admin"}, CreatedAt: founderTime},
		AccountSummary{AccountID: "acc-101", UID: 101, Roles: []string{"user"}, CreatedAt: boundary101Time},
		AccountSummary{AccountID: "acc-vanity-late", UID: 50420, Roles: []string{"user"}, CreatedAt: lateJoinerTime},
	)
	guard := &headerPrincipalGuard{defaultP: access.Principal{AccountID: "acc-founder", UID: 42}}
	mux := http.NewServeMux()
	if err := (Handlers{
		Store:     st,
		Accounts:  accts,
		Guard:     guard,
		Responder: testResponder{},
		Clock:     clk,
	}).Register(&testMux{mux: mux}); err != nil {
		t.Fatal(err)
	}

	rr := doReqWithHeaders(t, mux, http.MethodPost, "/api/v1/admin/achievements", map[string]any{
		"achievementId": "founder-100",
		"title":         "Founding Top 100",
		"certPrefix":    "FOUNDER",
		"criteriaType":  "uid_range",
		"maxUid":        100,
	}, nil)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create founder achievement: %d %s", rr.Code, rr.Body.String())
	}

	// Positive control: genuine early user (birth UID=42 <= 100) unlocks FOUNDER-#0001.
	rr = doReqWithHeaders(t, mux, http.MethodPost, "/api/v1/me/achievements/founder-100/claim", nil,
		map[string]string{"X-Test-Account": "acc-founder", "X-Test-UID": "42"},
	)
	if rr.Code != http.StatusCreated || !strings.Contains(rr.Body.String(), "FOUNDER-#0001") {
		t.Fatalf("genuine founder claim failed: %d %s", rr.Code, rr.Body.String())
	}

	// Negative control 1 (FoundingUID metadata): late joiner (birth UID=50420) swaps to pretty UID=88 -> REJECTED 403!
	accts.SwapUID("acc-vanity-late", 88)
	rr = doReqWithHeaders(t, mux, http.MethodPost, "/api/v1/me/achievements/founder-100/claim", nil,
		map[string]string{"X-Test-Account": "acc-vanity-late", "X-Test-UID": "88"},
	)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when vanity-swapped late account claims founder badge, got %d %s", rr.Code, rr.Body.String())
	}

	// Negative control 2 (4-method AccountDirectory fallback without FoundingUID): monotonic boundary 101 rejects late-created UID=88!
	plainMux := http.NewServeMux()
	if err := (Handlers{
		Store:     st,
		Accounts:  plainDirectoryOnly{accts},
		Guard:     guard,
		Responder: testResponder{},
		Clock:     clk,
	}).Register(&testMux{mux: plainMux}); err != nil {
		t.Fatal(err)
	}
	rr = doReqWithHeaders(t, plainMux, http.MethodPost, "/api/v1/me/achievements/founder-100/claim", nil,
		map[string]string{"X-Test-Account": "acc-vanity-late", "X-Test-UID": "88"},
	)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 via monotonic creation boundary fallback, got %d %s", rr.Code, rr.Body.String())
	}
}

func TestFestivalThemePreviewNeverPoisonsAnonymousOrAllowlistedCDNCache(t *testing.T) {
	baseTime := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	clk := &testClock{now: baseTime}
	now := baseTime.UnixMilli()

	st := newMemPlaygroundsStore()
	cacheNS := &memCacheNS{items: map[string]hotcache.Entry{}}
	guard := &headerPrincipalGuard{defaultP: access.Principal{AccountID: "acc-admin", UID: 1}}
	mux := http.NewServeMux()
	if err := (Handlers{
		Store:     st,
		HotCache:  memCacheFactory{ns: cacheNS},
		Guard:     guard,
		Responder: testResponder{},
		Clock:     clk,
	}).Register(&testMux{mux: mux}); err != nil {
		t.Fatal(err)
	}

	// Stage a previewOnly festival theme allowlisting UID 101.
	rr := doReqWithHeaders(t, mux, http.MethodPost, "/api/v1/admin/site/festival-themes", map[string]any{
		"themeId":          "preview-hanabi",
		"name":             "Preview Fireworks",
		"skinKey":          "hanabi",
		"priority":         50,
		"startAt":          now - 3600_000,
		"endAt":            now + 3600_000,
		"previewOnly":      true,
		"previewAllowUids": []int64{101},
	}, nil)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create preview theme: %d %s", rr.Code, rr.Body.String())
	}

	assertVaryAuth := func(t *testing.T, h http.Header) {
		t.Helper()
		vary := strings.ToLower(strings.Join(h.Values("Vary"), ", "))
		if !strings.Contains(vary, "cookie") || !strings.Contains(vary, "authorization") {
			t.Fatalf("expected Vary to include Cookie and Authorization, got %q", vary)
		}
	}

	// 1. Anonymous visitor while a PreviewOnly theme exists: {active:false} MUST emit private, no-store + Vary!
	guard.Set(access.Principal{})
	rrAnon := doReqWithHeaders(t, mux, http.MethodGet, "/api/v1/site/festival-theme", nil, nil)
	if rrAnon.Code != http.StatusOK || strings.Contains(rrAnon.Body.String(), `"active":true`) {
		t.Fatalf("expected inactive theme for anonymous user, got %d %s", rrAnon.Code, rrAnon.Body.String())
	}
	if got := rrAnon.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("anonymous response while preview theme exists must NOT be public-cached; Cache-Control=%q", got)
	}
	assertVaryAuth(t, rrAnon.Header())

	// 2. Allowlisted preview UID=101: receives {active:true} with private, no-store + Vary.
	rrAllow := doReqWithHeaders(t, mux, http.MethodGet, "/api/v1/site/festival-theme", nil,
		map[string]string{"X-Test-Account": "acc-alice", "X-Test-UID": "101"},
	)
	if rrAllow.Code != http.StatusOK || !strings.Contains(rrAllow.Body.String(), "preview-hanabi") {
		t.Fatalf("expected preview theme for allowlisted UID 101, got %d %s", rrAllow.Code, rrAllow.Body.String())
	}
	if got := rrAllow.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("allowlisted preview Cache-Control=%q, want private, no-store", got)
	}
	assertVaryAuth(t, rrAllow.Header())

	// 3. Promote theme to public (previewOnly=false): pure anonymous request now emits public, max-age=60 + Vary.
	guard.Set(access.Principal{AccountID: "acc-admin", UID: 1})
	rrPatch := doReqWithHeaders(t, mux, http.MethodPatch, "/api/v1/admin/site/festival-themes/preview-hanabi",
		map[string]any{"previewOnly": false}, nil,
	)
	if rrPatch.Code != http.StatusOK {
		t.Fatalf("patch previewOnly=false: %d %s", rrPatch.Code, rrPatch.Body.String())
	}
	guard.Set(access.Principal{})
	rrPub := doReqWithHeaders(t, mux, http.MethodGet, "/api/v1/site/festival-theme", nil, nil)
	if rrPub.Code != http.StatusOK || !strings.Contains(rrPub.Body.String(), "preview-hanabi") {
		t.Fatalf("expected public theme, got %d %s", rrPub.Code, rrPub.Body.String())
	}
	if got := rrPub.Header().Get("Cache-Control"); got != "public, max-age=30" {
		t.Fatalf("public anonymous Cache-Control=%q, want public, max-age=30", got)
	}
	assertVaryAuth(t, rrPub.Header())
}
