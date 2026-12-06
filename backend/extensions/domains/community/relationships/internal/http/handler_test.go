package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
)

type fakeRoutes map[string]http.Handler

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r.Handle; return nil }

type fakeGuard struct{ p access.Principal }

func (g *fakeGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if g.p.AccountID == "" {
			next(w, r, nil)
			return
		}
		cp := g.p
		next(w, r, &cp)
	}
}
func (g *fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}
func (g *fakeGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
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
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}
func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}
func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Language", spec.Locale)
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message}})
}
func (stubResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type memEdge struct {
	relationType string
	followedAt   int64
}

type memUser struct {
	accountID string
	uid       int64
	username  string
	nickname  string
}

type memRelStore struct {
	users            map[int64]memUser
	byAcct           map[string]memUser
	edges            map[[2]string]memEdge
	aliases          map[[2]string]api.AliasEntry
	blocked          map[[2]string]bool
	privateFollowers bool
	maxSpecial       int
	maxWhisper       int
	lastFollowRes    api.FollowResult
}

func newMemRelStore() *memRelStore {
	users := []memUser{
		{accountID: "acct-1", uid: 10, username: "alice", nickname: "Alice"},
		{accountID: "acct-2", uid: 20, username: "bob", nickname: "Bob"},
		{accountID: "acct-3", uid: 30, username: "carol", nickname: "Carol"},
		{accountID: "acct-4", uid: 40, username: "dave", nickname: "Dave"},
		{accountID: "acct-5", uid: 50, username: "erin", nickname: "Erin"},
		{accountID: "acct-6", uid: 60, username: "frank", nickname: "Frank"},
	}
	s := &memRelStore{
		users:   map[int64]memUser{},
		byAcct:  map[string]memUser{},
		edges:   map[[2]string]memEdge{},
		aliases: map[[2]string]api.AliasEntry{},
		blocked: map[[2]string]bool{},
	}
	for _, u := range users {
		s.users[u.uid] = u
		s.byAcct[u.accountID] = u
	}
	return s
}

func (f *memRelStore) Follow(ctx context.Context, actor string, targetUID int64, now int64) error {
	_, err := f.FollowRelation(ctx, actor, targetUID, "", now)
	return err
}

func (f *memRelStore) FollowRelation(_ context.Context, actor string, targetUID int64, relType string, now int64) (api.FollowResult, error) {
	u, ok := f.users[targetUID]
	if !ok {
		return api.FollowResult{}, api.ErrTargetNotFound
	}
	if u.accountID == actor {
		return api.FollowResult{}, api.ErrCannotFollowSelf
	}
	if f.blocked[[2]string{actor, u.accountID}] || f.blocked[[2]string{u.accountID, actor}] {
		return api.FollowResult{}, api.ErrBlocked
	}
	explicit := relType != ""
	desired := api.RelationNormal
	if explicit {
		if !validRelationType(relType) {
			return api.FollowResult{}, api.ErrInvalidRelationType
		}
		desired = relType
	}
	key := [2]string{actor, u.accountID}
	if cur, exists := f.edges[key]; exists {
		if !explicit || cur.relationType == desired {
			res := api.FollowResult{TargetAccountID: u.accountID, TargetUID: u.uid, RelationType: cur.relationType}
			f.lastFollowRes = res
			return res, nil
		}
		return f.SwitchRelationType(context.Background(), actor, targetUID, desired, now)
	}
	if err := f.checkTier(actor, desired); err != nil {
		return api.FollowResult{}, err
	}
	f.edges[key] = memEdge{relationType: desired, followedAt: now}
	res := api.FollowResult{
		TargetAccountID: u.accountID,
		TargetUID:       u.uid,
		RelationType:    desired,
		Created:         true,
		NotifyTarget:    desired != api.RelationWhisper,
	}
	f.lastFollowRes = res
	return res, nil
}

func (f *memRelStore) checkTier(actor, desired string) error {
	count := 0
	for k, e := range f.edges {
		if k[0] == actor && e.relationType == desired {
			count++
		}
	}
	if desired == api.RelationSpecial && f.maxSpecial > 0 && count >= f.maxSpecial {
		return api.ErrSpecialLimitExceeded
	}
	if desired == api.RelationWhisper && f.maxWhisper > 0 && count >= f.maxWhisper {
		return api.ErrWhisperLimitExceeded
	}
	return nil
}

func (f *memRelStore) SwitchRelationType(_ context.Context, actor string, targetUID int64, relType string, _ int64) (api.FollowResult, error) {
	u, ok := f.users[targetUID]
	if !ok {
		return api.FollowResult{}, api.ErrTargetNotFound
	}
	if !validRelationType(relType) {
		return api.FollowResult{}, api.ErrInvalidRelationType
	}
	key := [2]string{actor, u.accountID}
	cur, exists := f.edges[key]
	if !exists {
		return api.FollowResult{}, api.ErrNotFollowing
	}
	if cur.relationType != relType {
		if err := f.checkTier(actor, relType); err != nil {
			return api.FollowResult{}, err
		}
		cur.relationType = relType
		f.edges[key] = cur
	}
	res := api.FollowResult{TargetAccountID: u.accountID, TargetUID: u.uid, RelationType: relType}
	f.lastFollowRes = res
	return res, nil
}

func (f *memRelStore) Unfollow(_ context.Context, actor string, targetUID int64) error {
	u, ok := f.users[targetUID]
	if !ok {
		return api.ErrTargetNotFound
	}
	delete(f.edges, [2]string{actor, u.accountID})
	delete(f.aliases, [2]string{actor, u.accountID})
	return nil
}

func (f *memRelStore) RemoveFollower(_ context.Context, actor string, followerUID int64) error {
	u, ok := f.users[followerUID]
	if !ok {
		return api.ErrTargetNotFound
	}
	key := [2]string{u.accountID, actor}
	if e, exists := f.edges[key]; exists && e.relationType != api.RelationWhisper {
		delete(f.edges, key)
		delete(f.aliases, key)
	}
	return nil
}

func (f *memRelStore) Stats(_ context.Context, targetUID int64, viewer string) (api.Stats, error) {
	u, ok := f.users[targetUID]
	if !ok {
		return api.Stats{}, api.ErrTargetNotFound
	}
	var following, followers int64
	for k, e := range f.edges {
		if e.relationType == api.RelationWhisper {
			continue
		}
		if k[0] == u.accountID {
			following++
		}
		if k[1] == u.accountID {
			followers++
		}
	}
	st := api.Stats{UID: targetUID, FollowingCount: following, FollowersCount: followers}
	if viewer != "" && viewer != u.accountID {
		if e, ok := f.edges[[2]string{viewer, u.accountID}]; ok {
			st.IsFollowing = true
			st.RelationType = e.relationType
		}
		if e, ok := f.edges[[2]string{u.accountID, viewer}]; ok && e.relationType != api.RelationWhisper {
			st.IsFollowedBy = true
		}
		st.IsMutual = st.IsFollowing && st.RelationType != api.RelationWhisper && st.IsFollowedBy
	}
	return st, nil
}

func (f *memRelStore) ListFollowing(_ context.Context, q api.PageQuery) ([]api.RelationUser, int64, error) {
	u, ok := f.users[q.TargetUID]
	if !ok {
		return nil, 0, api.ErrTargetNotFound
	}
	isSelf := q.ViewerAccountID == u.accountID
	if !isSelf && q.RelationType == api.RelationWhisper {
		return []api.RelationUser{}, 0, nil
	}
	var rows []api.RelationUser
	for k, e := range f.edges {
		if k[0] != u.accountID {
			continue
		}
		if !isSelf && e.relationType == api.RelationWhisper {
			continue
		}
		if isSelf {
			if q.RelationType != "" && e.relationType != q.RelationType {
				continue
			}
			if q.RelationType == "" && !q.IncludeWhisper && e.relationType == api.RelationWhisper {
				continue
			}
		}
		peer := f.byAcct[k[1]]
		ru := api.RelationUser{AccountID: peer.accountID, UID: peer.uid, Username: peer.username, Nickname: peer.nickname, FollowedAt: e.followedAt}
		if isSelf {
			ru.RelationType = e.relationType
		}
		if a, ok := f.aliases[[2]string{q.ViewerAccountID, peer.accountID}]; ok {
			ru.Alias = a.Alias
		}
		rows = append(rows, ru)
	}
	slices.SortFunc(rows, func(a, b api.RelationUser) int { return int(a.UID - b.UID) })
	return rows, int64(len(rows)), nil
}

func (f *memRelStore) ListFollowers(_ context.Context, q api.PageQuery) ([]api.RelationUser, int64, error) {
	if f.privateFollowers {
		return nil, 0, api.ErrPrivacyRestricted
	}
	u, ok := f.users[q.TargetUID]
	if !ok {
		return nil, 0, api.ErrTargetNotFound
	}
	var rows []api.RelationUser
	for k, e := range f.edges {
		if k[1] != u.accountID || e.relationType == api.RelationWhisper {
			continue
		}
		peer := f.byAcct[k[0]]
		ru := api.RelationUser{AccountID: peer.accountID, UID: peer.uid, Username: peer.username, Nickname: peer.nickname, FollowedAt: e.followedAt}
		if a, ok := f.aliases[[2]string{q.ViewerAccountID, peer.accountID}]; ok {
			ru.Alias = a.Alias
		}
		rows = append(rows, ru)
	}
	slices.SortFunc(rows, func(a, b api.RelationUser) int { return int(a.UID - b.UID) })
	return rows, int64(len(rows)), nil
}

func (f *memRelStore) ListFriends(_ context.Context, q api.FriendsQuery) ([]api.RelationUser, int64, error) {
	var rows []api.RelationUser
	for k, e := range f.edges {
		if k[0] != q.ViewerAccountID || e.relationType == api.RelationWhisper {
			continue
		}
		rev, ok := f.edges[[2]string{k[1], q.ViewerAccountID}]
		if !ok || rev.relationType == api.RelationWhisper {
			continue
		}
		peer := f.byAcct[k[1]]
		ru := api.RelationUser{
			AccountID: peer.accountID, UID: peer.uid, Username: peer.username, Nickname: peer.nickname,
			FollowedAt: e.followedAt, RelationType: e.relationType, IsMutual: true,
		}
		if a, ok := f.aliases[[2]string{q.ViewerAccountID, peer.accountID}]; ok {
			ru.Alias = a.Alias
		}
		rows = append(rows, ru)
	}
	slices.SortFunc(rows, func(a, b api.RelationUser) int { return int(a.UID - b.UID) })
	return rows, int64(len(rows)), nil
}

func (f *memRelStore) SetAlias(_ context.Context, actor string, targetUID int64, raw string, now int64) (api.AliasEntry, error) {
	trimmed := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(trimmed); n == 0 || n > api.MaxAliasRunes {
		return api.AliasEntry{}, api.ErrInvalidAlias
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return api.AliasEntry{}, api.ErrInvalidAlias
		}
	}
	u, ok := f.users[targetUID]
	if !ok {
		return api.AliasEntry{}, api.ErrTargetNotFound
	}
	if _, ok := f.edges[[2]string{actor, u.accountID}]; !ok {
		return api.AliasEntry{}, api.ErrNotFollowing
	}
	entry := api.AliasEntry{
		TargetAccountID: u.accountID, TargetUID: u.uid, Username: u.username, Nickname: u.nickname,
		Alias: trimmed, UpdatedAt: now,
	}
	f.aliases[[2]string{actor, u.accountID}] = entry
	return entry, nil
}

func (f *memRelStore) DeleteAlias(_ context.Context, actor string, targetUID int64) error {
	u, ok := f.users[targetUID]
	if !ok {
		return api.ErrTargetNotFound
	}
	delete(f.aliases, [2]string{actor, u.accountID})
	return nil
}

func (f *memRelStore) ListAliases(_ context.Context, q api.AliasListQuery) ([]api.AliasEntry, int64, error) {
	var rows []api.AliasEntry
	for k, v := range f.aliases {
		if k[0] == q.ViewerAccountID {
			rows = append(rows, v)
		}
	}
	slices.SortFunc(rows, func(a, b api.AliasEntry) int { return int(a.TargetUID - b.TargetUID) })
	return rows, int64(len(rows)), nil
}

func (f *memRelStore) ListMutualFollows(_ context.Context, q api.MutualFollowsQuery) (api.MutualFollowsResult, error) {
	target, ok := f.users[q.TargetUID]
	if !ok {
		return api.MutualFollowsResult{}, api.ErrTargetNotFound
	}
	var users []api.RelationUser
	for k, e := range f.edges {
		if k[0] != q.ViewerAccountID || e.relationType == api.RelationWhisper {
			continue
		}
		peerID := k[1]
		if peerID == target.accountID || f.blocked[[2]string{q.ViewerAccountID, peerID}] || f.blocked[[2]string{peerID, q.ViewerAccountID}] {
			continue
		}
		if e2, ok := f.edges[[2]string{peerID, target.accountID}]; ok && e2.relationType != api.RelationWhisper {
			peer := f.byAcct[peerID]
			ru := api.RelationUser{AccountID: peer.accountID, UID: peer.uid, Username: peer.username, Nickname: peer.nickname, RelationType: e.relationType}
			if a, ok := f.aliases[[2]string{q.ViewerAccountID, peer.accountID}]; ok {
				ru.Alias = a.Alias
			}
			users = append(users, ru)
		}
	}
	slices.SortFunc(users, func(a, b api.RelationUser) int { return int(a.UID - b.UID) })
	return api.MutualFollowsResult{TargetUID: target.uid, TotalCount: int64(len(users)), Users: users}, nil
}

func (f *memRelStore) RecommendPeople(_ context.Context, viewer string, limit int) ([]api.RecommendedPerson, error) {
	if limit <= 0 {
		limit = 20
	}
	seeds := map[string]bool{}
	excluded := map[string]bool{viewer: true}
	for k, e := range f.edges {
		if k[0] == viewer {
			excluded[k[1]] = true
			if e.relationType != api.RelationWhisper {
				seeds[k[1]] = true
			}
		}
	}
	counts := map[string]int{}
	mutuals := map[string]int{}
	for k, e := range f.edges {
		if !seeds[k[0]] || e.relationType == api.RelationWhisper || excluded[k[1]] {
			continue
		}
		if f.blocked[[2]string{viewer, k[1]}] || f.blocked[[2]string{k[1], viewer}] {
			continue
		}
		counts[k[1]]++
		if rev, ok := f.edges[[2]string{k[0], viewer}]; ok && rev.relationType != api.RelationWhisper {
			mutuals[k[1]]++
		}
	}
	var out []api.RecommendedPerson
	for id, c := range counts {
		u := f.byAcct[id]
		out = append(out, api.RecommendedPerson{
			AccountID: id, UID: u.uid, Username: u.username, Nickname: u.nickname,
			CoFollowCount: c, MutualCount: mutuals[id],
			Score: float64(c) + 1.5*float64(mutuals[id]),
		})
	}
	slices.SortFunc(out, func(a, b api.RecommendedPerson) int {
		if a.Score != b.Score {
			if a.Score > b.Score {
				return -1
			}
			return 1
		}
		return int(a.UID - b.UID)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func TestRelationshipsModernIdempotentRoutesAndI18n(t *testing.T) {
	st := newMemRelStore()
	st.privateFollowers = true
	routes := fakeRoutes{}
	g := &fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}}
	h := Handlers{
		Store:     st,
		Guard:     g,
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 13 {
		t.Fatalf("expected 13 relationships routes, got %d", len(routes))
	}

	// 1. Idempotent follow with empty body -> 200 normal
	req := httptest.NewRequest(http.MethodPut, "/api/v1/me/following/20", nil)
	req.SetPathValue("uid", "20")
	rec := httptest.NewRecorder()
	routes["PUT /api/v1/me/following/{uid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"following":true`) || !strings.Contains(rec.Body.String(), `"relationType":"normal"`) {
		t.Fatalf("unexpected follow: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Self-follow -> 422 localized zh-Hans
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/following/10", nil)
	req.SetPathValue("uid", "10")
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/following/{uid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Language") != "zh-Hans" || !strings.Contains(rec.Body.String(), `"relationships.cannot_follow_self"`) {
		t.Fatalf("unexpected self-follow: %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}

	// 3. Idempotent unfollow -> 204
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/me/following/20", nil)
	req.SetPathValue("uid", "20")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/me/following/{uid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}

	// 4. Privacy restricted followers -> 403
	req = httptest.NewRequest(http.MethodGet, "/api/v1/users/20/followers", nil)
	req.SetPathValue("uid", "20")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/users/{uid}/followers"].ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"relationships.privacy_restricted"`) {
		t.Fatalf("expected 403 privacy restricted, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestRelationshipsM1AdvancedGraphWorkflow(t *testing.T) {
	st := newMemRelStore()
	routes := fakeRoutes{}
	g := &fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}}
	h := Handlers{Store: st, Guard: g, Responder: stubResponder{}}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// 1. Alice special-follows Bob (20) and whisper-follows Carol (30)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/me/following/20", strings.NewReader(`{"relationType":"special"}`))
	req.SetPathValue("uid", "20")
	rec := httptest.NewRecorder()
	routes["PUT /api/v1/me/following/{uid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"relationType":"special"`) || !st.lastFollowRes.NotifyTarget {
		t.Fatalf("unexpected special follow: %d %s notify=%v", rec.Code, rec.Body.String(), st.lastFollowRes.NotifyTarget)
	}

	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/following/30", strings.NewReader(`{"relationType":"whisper"}`))
	req.SetPathValue("uid", "30")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/following/{uid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"relationType":"whisper"`) || st.lastFollowRes.NotifyTarget {
		t.Fatalf("whisper follow must set NotifyTarget=false: %d %s notify=%v", rec.Code, rec.Body.String(), st.lastFollowRes.NotifyTarget)
	}

	// 2. Whisper invisibility: Carol's followers list and stats hide Alice completely!
	g.p = access.Principal{AccountID: "acct-3", UID: 30}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/users/30/relationship-stats", nil)
	req.SetPathValue("uid", "30")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/users/{uid}/relationship-stats"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"followersCount":0`) {
		t.Fatalf("whisper follower leaked into stats: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/users/30/followers", nil)
	req.SetPathValue("uid", "30")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/users/{uid}/followers"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"alice"`) {
		t.Fatalf("whisper follower leaked into target followers list: %d %s", rec.Code, rec.Body.String())
	}

	// Non-self querying Alice's following with ?includeWhisper=true or ?relationType=whisper MUST NOT see Carol!
	for _, qs := range []string{"", "?includeWhisper=true", "?relationType=whisper"} {
		req = httptest.NewRequest(http.MethodGet, "/api/v1/users/10/following"+qs, nil)
		req.SetPathValue("uid", "10")
		rec = httptest.NewRecorder()
		routes["GET /api/v1/users/{uid}/following"].ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"carol"`) {
			t.Fatalf("non-self query %q leaked whisper follow: %d %s", qs, rec.Code, rec.Body.String())
		}
	}

	// Self querying own following with ?includeWhisper=true and ?relationType=whisper DOES see Carol!
	g.p = access.Principal{AccountID: "acct-1", UID: 10}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/users/10/following?relationType=whisper", nil)
	req.SetPathValue("uid", "10")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/users/{uid}/following"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"carol"`) || strings.Contains(rec.Body.String(), `"bob"`) {
		t.Fatalf("self whisper query failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Carol follows Alice publicly, but Alice only whisper-follows Carol -> NOT mutual friends!
	// Bob follows Alice publicly -> Bob IS a mutual friend!
	g.p = access.Principal{AccountID: "acct-3", UID: 30}
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/following/10", nil)
	req.SetPathValue("uid", "10")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/following/{uid}"].ServeHTTP(rec, req)

	g.p = access.Principal{AccountID: "acct-2", UID: 20}
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/following/10", nil)
	req.SetPathValue("uid", "10")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/following/{uid}"].ServeHTTP(rec, req)

	// Alice sets private alias for Bob
	g.p = access.Principal{AccountID: "acct-1", UID: 10}
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/following/20/alias", strings.NewReader(`{"alias":"My Bestie"}`))
	req.SetPathValue("uid", "20")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/following/{uid}/alias"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"alias":"My Bestie"`) {
		t.Fatalf("set alias failed: %d %s", rec.Code, rec.Body.String())
	}

	// GET /api/v1/me/friends -> includes Bob with alias "My Bestie", excludes Carol (whisper)!
	req = httptest.NewRequest(http.MethodGet, "/api/v1/me/friends", nil)
	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/friends"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"bob"`) || !strings.Contains(rec.Body.String(), `"My Bestie"`) || strings.Contains(rec.Body.String(), `"carol"`) {
		t.Fatalf("unexpected friends list: %d %s", rec.Code, rec.Body.String())
	}

	// GET /api/v1/me/aliases -> lists Bob's alias
	req = httptest.NewRequest(http.MethodGet, "/api/v1/me/aliases", nil)
	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/aliases"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"My Bestie"`) {
		t.Fatalf("unexpected aliases list: %d %s", rec.Code, rec.Body.String())
	}

	// Alias > 30 runes rejected with 422 localized in ja
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/following/20/alias", strings.NewReader(`{"alias":"`+strings.Repeat("あ", 31)+`"}`))
	req.SetPathValue("uid", "20")
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"ja"}))
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/following/{uid}/alias"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Language") != "ja" || !strings.Contains(rec.Body.String(), `"relationships.invalid_alias"`) {
		t.Fatalf("expected 422 ja invalid_alias: %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}

	// DELETE /api/v1/me/following/20/alias -> 204
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/me/following/20/alias", nil)
	req.SetPathValue("uid", "20")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/me/following/{uid}/alias"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 delete alias, got %d", rec.Code)
	}

	// 4. PATCH /api/v1/me/following/30/type switches Carol from whisper -> normal, now Carol becomes mutual!
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/me/following/30/type", strings.NewReader(`{"relationType":"normal"}`))
	req.SetPathValue("uid", "30")
	rec = httptest.NewRecorder()
	routes["PATCH /api/v1/me/following/{uid}/type"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"relationType":"normal"`) {
		t.Fatalf("switch type failed: %d %s", rec.Code, rec.Body.String())
	}

	// PATCH on non-followed user (40) -> 404 localized in ko
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/me/following/40/type", strings.NewReader(`{"relationType":"special"}`))
	req.SetPathValue("uid", "40")
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"ko"}))
	rec = httptest.NewRecorder()
	routes["PATCH /api/v1/me/following/{uid}/type"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || rec.Header().Get("Content-Language") != "ko" || !strings.Contains(rec.Body.String(), `"relationships.not_following"`) {
		t.Fatalf("expected 404 ko not_following: %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}

	// 5. Mutual follows intersection + 2-hop peer recommendations:
	// Bob (20) & Carol (30) both follow Dave (40); Bob also follows Erin (50) and Frank (60, blocked by Alice).
	_, _ = st.FollowRelation(context.Background(), "acct-2", 40, api.RelationNormal, 100)
	_, _ = st.FollowRelation(context.Background(), "acct-3", 40, api.RelationNormal, 101)
	_, _ = st.FollowRelation(context.Background(), "acct-2", 50, api.RelationNormal, 102)
	_, _ = st.FollowRelation(context.Background(), "acct-2", 60, api.RelationNormal, 103)
	st.blocked[[2]string{"acct-1", "acct-6"}] = true

	// GET /api/v1/users/40/mutual-follows -> totalCount=2 (Bob and Carol)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/users/40/mutual-follows", nil)
	req.SetPathValue("uid", "40")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/users/{uid}/mutual-follows"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"totalCount":2`) || !strings.Contains(rec.Body.String(), `"bob"`) || !strings.Contains(rec.Body.String(), `"carol"`) {
		t.Fatalf("unexpected mutual-follows: %d %s", rec.Code, rec.Body.String())
	}

	// GET /api/v1/recommendations/people -> Dave (#1, coFollow=2) before Erin (#2, coFollow=1), Frank excluded (blocked)!
	req = httptest.NewRequest(http.MethodGet, "/api/v1/recommendations/people?limit=10", nil)
	rec = httptest.NewRecorder()
	routes["GET /api/v1/recommendations/people"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"frank"`) {
		t.Fatalf("unexpected recommendations: %d %s", rec.Code, rec.Body.String())
	}
	daveIdx := strings.Index(rec.Body.String(), `"dave"`)
	erinIdx := strings.Index(rec.Body.String(), `"erin"`)
	if daveIdx < 0 || erinIdx < 0 || daveIdx > erinIdx {
		t.Fatalf("expected dave ranked before erin: %s", rec.Body.String())
	}

	// Invalid limit=51 -> 422 localized in zh-Hant
	req = httptest.NewRequest(http.MethodGet, "/api/v1/recommendations/people?limit=51", nil)
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hant"}))
	rec = httptest.NewRecorder()
	routes["GET /api/v1/recommendations/people"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Language") != "zh-Hant" || !strings.Contains(rec.Body.String(), `"relationships.invalid_query"`) {
		t.Fatalf("expected 422 zh-Hant invalid_query: %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}

	// 6. Remove follower: Alice removes Carol (30) -> 204, Carol no longer follows Alice;
	// if Dave whisper-follows Alice, DELETE /api/v1/me/followers/40 returns 204 and keeps whisper edge intact!
	_, _ = st.FollowRelation(context.Background(), "acct-4", 10, api.RelationWhisper, 110)
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/me/followers/30", nil)
	req.SetPathValue("uid", "30")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/me/followers/{uid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 remove follower, got %d", rec.Code)
	}
	if _, exists := st.edges[[2]string{"acct-3", "acct-1"}]; exists {
		t.Fatal("expected public follower edge acct-3->acct-1 removed")
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/v1/me/followers/40", nil)
	req.SetPathValue("uid", "40")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/me/followers/{uid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected idempotent 204 for whisper follower, got %d", rec.Code)
	}
	if e, exists := st.edges[[2]string{"acct-4", "acct-1"}]; !exists || e.relationType != api.RelationWhisper {
		t.Fatal("whisper follower edge must remain completely untouched by RemoveFollower")
	}

	// 7. Invalid relationType, invalid includeWhisper bool, and tier quota errors -> 422
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/following/40", strings.NewReader(`{"relationType":"bogus"}`))
	req.SetPathValue("uid", "40")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/following/{uid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"relationships.invalid_relation_type"`) {
		t.Fatalf("expected 422 invalid_relation_type: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/users/10/following?includeWhisper=notabool", nil)
	req.SetPathValue("uid", "10")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/users/{uid}/following"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"relationships.invalid_query"`) {
		t.Fatalf("expected 422 invalid_query for bad includeWhisper: %d %s", rec.Code, rec.Body.String())
	}

	st.maxSpecial = 1
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/following/40", strings.NewReader(`{"relationType":"special"}`))
	req.SetPathValue("uid", "40")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/following/{uid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"relationships.special_following_limit_exceeded"`) {
		t.Fatalf("expected 422 special_following_limit_exceeded: %d %s", rec.Code, rec.Body.String())
	}

	st.maxWhisper = 1
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/following/40", strings.NewReader(`{"relationType":"whisper"}`))
	req.SetPathValue("uid", "40")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/following/{uid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 first whisper follow: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/following/50", strings.NewReader(`{"relationType":"whisper"}`))
	req.SetPathValue("uid", "50")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/following/{uid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"relationships.whisper_following_limit_exceeded"`) {
		t.Fatalf("expected 422 whisper_following_limit_exceeded: %d %s", rec.Code, rec.Body.String())
	}
}
