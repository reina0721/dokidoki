package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/registry"
)

type fakeRoutes map[string]http.Handler

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r.Handle; return nil }

type fakeGuard struct {
	p         access.Principal
	anonymous bool
	youthOnly bool
}

func (g fakeGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if g.anonymous {
			next(w, r, nil)
			return
		}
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
func (g fakeGuard) CheckCompliance(_ http.ResponseWriter, _ *http.Request, _ *access.Principal, _ string, _ bool) (access.ComplianceDecision, bool) {
	return access.ComplianceDecision{Allowed: true, YouthOnly: g.youthOnly}, true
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
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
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
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type fakeRuntimeCfg struct {
	raw []byte
}

func (f fakeRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != "tags" || len(f.raw) == 0 {
		return nil, 0, false, nil
	}
	return f.raw, 1, true, nil
}

type fakePermissions struct {
	moderators map[string]bool
}

func (f fakePermissions) AllowedPermission(_ context.Context, p access.Principal, perm string) (bool, error) {
	return perm == permTagsModerate && f.moderators[p.AccountID], nil
}

type fakeAudit struct {
	events []audit.Event
}

func (f *fakeAudit) Record(_ context.Context, e audit.Event) error {
	f.events = append(f.events, e)
	return nil
}

type fakeClock struct{ now time.Time }

func (f fakeClock) Now() time.Time { return f.now }

type fakeWorkLookup struct {
	works map[string]content.WorkSummary
}

func (f fakeWorkLookup) ResolveWork(_ context.Context, _ string, kind, id string) (content.WorkSummary, bool, error) {
	w, ok := f.works[kind+":"+id]
	return w, ok, nil
}

type fakeContentPolicy struct {
	rules      BlockRuleSet
	textFilter func(string) bool
}

func (f fakeContentPolicy) ForAccount(_ context.Context, _ string) (BlockRuleSet, error) {
	return f.rules, nil
}
func (f fakeContentPolicy) TextFilter(_ context.Context, _ string) (func(string) bool, error) {
	return f.textFilter, nil
}

type memTagRepo struct {
	nextID    int64
	tags      map[int64]api.Tag
	subs      map[string]map[int64]int64 // accountID -> tagID -> createdAt
	revisions map[int64][]api.WikiRevision
}

func newMemTagRepo() *memTagRepo {
	return &memTagRepo{
		tags:      map[int64]api.Tag{},
		subs:      map[string]map[int64]int64{},
		revisions: map[int64][]api.WikiRevision{},
	}
}

func (m *memTagRepo) seed(t api.Tag) {
	if t.TagID > m.nextID {
		m.nextID = t.TagID
	}
	if t.DisplayName == "" && len(t.Names) > 0 {
		t.DisplayName = t.Names[0].PrimaryName
		t.DisplayLocale = t.Names[0].Locale
	}
	m.tags[t.TagID] = t
}

func (m *memTagRepo) Create(_ context.Context, in api.CreateInput) (api.Tag, error) {
	m.nextID++
	t := api.Tag{
		TagID:         m.nextID,
		DefaultLocale: in.DefaultLocale,
		Names:         in.Names,
		DisplayName:   in.Names[0].PrimaryName,
		DisplayLocale: in.Names[0].Locale,
		CreatedAt:     in.Now,
		UpdatedAt:     in.Now,
	}
	m.tags[t.TagID] = t
	return t, nil
}

func (m *memTagRepo) Update(_ context.Context, in api.UpdateInput) (api.Tag, error) {
	t, ok := m.tags[in.TagID]
	if !ok {
		return api.Tag{}, api.ErrNotFound
	}
	if in.DefaultLocale != nil {
		t.DefaultLocale = *in.DefaultLocale
	}
	if len(in.Names) > 0 {
		t.Names = in.Names
		t.DisplayName = in.Names[0].PrimaryName
		t.DisplayLocale = in.Names[0].Locale
	}
	t.UpdatedAt = in.Now
	m.tags[t.TagID] = t
	return t, nil
}

func (m *memTagRepo) Delete(_ context.Context, id int64) error {
	if _, ok := m.tags[id]; !ok {
		return api.ErrNotFound
	}
	delete(m.tags, id)
	return nil
}

func (m *memTagRepo) Search(_ context.Context, q api.SearchQuery) ([]api.Tag, int64, error) {
	name, loc := "Anime", "en"
	if len(q.AcceptedLocales) > 0 && q.AcceptedLocales[0] == "zh-Hans" {
		name, loc = "动画", "zh-Hans"
	}
	return []api.Tag{{TagID: 1, DefaultLocale: "en", DisplayName: name, DisplayLocale: loc}}, 1, nil
}

func (m *memTagRepo) GetByID(_ context.Context, id int64, accepted []string) (api.Tag, error) {
	t, ok := m.tags[id]
	if !ok {
		return api.Tag{}, api.ErrNotFound
	}
	if len(accepted) > 0 {
		for _, n := range t.Names {
			if strings.EqualFold(n.Locale, accepted[0]) {
				t.DisplayName = n.PrimaryName
				t.DisplayLocale = n.Locale
				break
			}
		}
	}
	return t, nil
}

func (m *memTagRepo) CanonicalizeIDs(_ context.Context, ids []int64) ([]int64, error) {
	out := make([]int64, 0, len(ids))
	seen := map[int64]bool{}
	for _, id := range ids {
		cur := id
		for hop := 0; hop < 8; hop++ {
			t, ok := m.tags[cur]
			if !ok || t.MergedIntoTagID <= 0 {
				break
			}
			cur = t.MergedIntoTagID
		}
		if !seen[cur] {
			seen[cur] = true
			out = append(out, cur)
		}
	}
	return out, nil
}

func (m *memTagRepo) ExpandQueryIDs(ctx context.Context, ids []int64, includeChildren bool) ([]int64, error) {
	canon, _ := m.CanonicalizeIDs(ctx, ids)
	set := map[int64]bool{}
	for _, id := range canon {
		set[id] = true
	}
	if includeChildren {
		changed := true
		for changed {
			changed = false
			for _, t := range m.tags {
				if t.MergedIntoTagID > 0 || set[t.TagID] {
					continue
				}
				for _, pid := range t.ParentTagIDs {
					if set[pid] {
						set[t.TagID] = true
						changed = true
						break
					}
				}
			}
		}
	}
	for _, t := range m.tags {
		if t.MergedIntoTagID > 0 && set[t.MergedIntoTagID] {
			set[t.TagID] = true
		}
	}
	out := make([]int64, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	slices.Sort(out)
	return out, nil
}

func (m *memTagRepo) BatchCardsLocalized(_ context.Context, _ []int64, _ []string) (map[int64]api.ResolvedTagCard, error) {
	return map[int64]api.ResolvedTagCard{}, nil
}

func (m *memTagRepo) UpdateWiki(_ context.Context, in api.UpdateWikiInput) (api.Tag, api.WikiRevision, error) {
	t, ok := m.tags[in.TagID]
	if !ok {
		return api.Tag{}, api.WikiRevision{}, api.ErrNotFound
	}
	if t.MergedIntoTagID > 0 {
		return api.Tag{}, api.WikiRevision{}, api.ErrMerged
	}
	if in.WikiSummarySet {
		t.WikiSummary = in.WikiSummary
	}
	if in.WikiDescriptionSet {
		t.WikiDescription = in.WikiDescription
	}
	if in.CoverKey != nil {
		t.CoverKey = *in.CoverKey
	}
	t.UpdatedAt = in.Now
	m.tags[t.TagID] = t
	revNum := int64(len(m.revisions[in.TagID]) + 1)
	rev := api.WikiRevision{
		TagID:           in.TagID,
		RevisionNumber:  revNum,
		EditorAccountID: in.EditorAccountID,
		WikiSummary:     t.WikiSummary,
		WikiDescription: t.WikiDescription,
		CoverKey:        t.CoverKey,
		EditComment:     in.EditComment,
		CreatedAt:       in.Now,
	}
	m.revisions[in.TagID] = append(m.revisions[in.TagID], rev)
	return t, rev, nil
}

func (m *memTagRepo) ListWikiRevisions(_ context.Context, tagID int64, _, _ int) ([]api.WikiRevision, int64, error) {
	revs := m.revisions[tagID]
	return revs, int64(len(revs)), nil
}

func (m *memTagRepo) GetHierarchyAndSynonyms(_ context.Context, tagID int64, _ []string) ([]api.Tag, []api.Tag, []api.Tag, error) {
	t, ok := m.tags[tagID]
	if !ok {
		return nil, nil, nil, api.ErrNotFound
	}
	var parents, children, synonyms []api.Tag
	for _, pid := range t.ParentTagIDs {
		if p, ok := m.tags[pid]; ok {
			parents = append(parents, p)
		}
	}
	for _, cand := range m.tags {
		if cand.MergedIntoTagID == tagID {
			synonyms = append(synonyms, cand)
		}
		if cand.MergedIntoTagID == 0 && slices.Contains(cand.ParentTagIDs, tagID) {
			children = append(children, cand)
		}
	}
	return parents, children, synonyms, nil
}

func (m *memTagRepo) AddParent(_ context.Context, tagID, parentTagID int64, maxDepth, maxParents int, now int64) (api.Tag, error) {
	if tagID == parentTagID {
		return api.Tag{}, api.ErrCycle
	}
	child, ok1 := m.tags[tagID]
	parent, ok2 := m.tags[parentTagID]
	if !ok1 || !ok2 {
		return api.Tag{}, api.ErrNotFound
	}
	if child.MergedIntoTagID > 0 || parent.MergedIntoTagID > 0 {
		return api.Tag{}, api.ErrMerged
	}
	if len(child.ParentTagIDs) >= maxParents {
		return api.Tag{}, api.ErrParentLimitReached
	}
	// Simple cycle/depth check for unit test stub.
	depth := 1
	cur := parent.ParentTagIDs
	for len(cur) > 0 {
		depth++
		var next []int64
		for _, pid := range cur {
			if pid == tagID {
				return api.Tag{}, api.ErrCycle
			}
			if pt, ok := m.tags[pid]; ok {
				next = append(next, pt.ParentTagIDs...)
			}
		}
		cur = next
	}
	if depth > maxDepth {
		return api.Tag{}, api.ErrDepthExceeded
	}
	child.ParentTagIDs = append(child.ParentTagIDs, parentTagID)
	child.UpdatedAt = now
	m.tags[tagID] = child
	return child, nil
}

func (m *memTagRepo) RemoveParent(_ context.Context, tagID, parentTagID int64, now int64) (api.Tag, error) {
	child, ok := m.tags[tagID]
	if !ok {
		return api.Tag{}, api.ErrNotFound
	}
	child.ParentTagIDs = slices.DeleteFunc(child.ParentTagIDs, func(id int64) bool { return id == parentTagID })
	child.UpdatedAt = now
	m.tags[tagID] = child
	return child, nil
}

func (m *memTagRepo) MergeTag(ctx context.Context, sourceTagID, targetTagID int64, now int64) (api.MergeResult, error) {
	if sourceTagID == targetTagID {
		return api.MergeResult{}, api.ErrCycle
	}
	src, ok1 := m.tags[sourceTagID]
	if !ok1 {
		return api.MergeResult{}, api.ErrNotFound
	}
	if _, ok2 := m.tags[targetTagID]; !ok2 {
		return api.MergeResult{}, api.ErrNotFound
	}
	canon, _ := m.CanonicalizeIDs(ctx, []int64{targetTagID})
	cid := canon[0]
	if cid == sourceTagID {
		return api.MergeResult{}, api.ErrCycle
	}
	src.MergedIntoTagID = cid
	src.ParentTagIDs = nil
	src.UpdatedAt = now
	m.tags[sourceTagID] = src
	return api.MergeResult{SourceTagID: sourceTagID, CanonicalTagID: cid}, nil
}

func (m *memTagRepo) UnmergeTag(_ context.Context, tagID int64, now int64) (api.Tag, error) {
	t, ok := m.tags[tagID]
	if !ok {
		return api.Tag{}, api.ErrNotFound
	}
	t.MergedIntoTagID = 0
	t.UpdatedAt = now
	m.tags[tagID] = t
	return t, nil
}

func (m *memTagRepo) LockTag(_ context.Context, in api.LockInput) (api.Tag, error) {
	t, ok := m.tags[in.TagID]
	if !ok {
		return api.Tag{}, api.ErrNotFound
	}
	t.Locked = true
	t.AutoLockExempt = false
	t.LockReason = in.Reason
	t.LockedByAccount = in.ActorAccountID
	t.LockedAt = in.Now
	m.tags[in.TagID] = t
	return t, nil
}

func (m *memTagRepo) UnlockTag(_ context.Context, tagID int64, now int64) (api.Tag, error) {
	t, ok := m.tags[tagID]
	if !ok {
		return api.Tag{}, api.ErrNotFound
	}
	t.Locked = false
	t.AutoLockExempt = true
	t.LockReason = ""
	t.UpdatedAt = now
	m.tags[tagID] = t
	return t, nil
}

func (m *memTagRepo) Subscribe(ctx context.Context, accountID string, tagID int64, maxSubs int, now int64) (int64, bool, int64, error) {
	if _, ok := m.tags[tagID]; !ok {
		return 0, false, 0, api.ErrNotFound
	}
	canon, _ := m.CanonicalizeIDs(ctx, []int64{tagID})
	cid := canon[0]
	if m.subs[accountID] == nil {
		m.subs[accountID] = map[int64]int64{}
	}
	if _, exists := m.subs[accountID][cid]; exists {
		return cid, false, m.tags[cid].SubscriberCount, nil
	}
	if maxSubs > 0 && len(m.subs[accountID]) >= maxSubs {
		return 0, false, 0, api.ErrSubscriptionLimit
	}
	m.subs[accountID][cid] = now
	t := m.tags[cid]
	t.SubscriberCount++
	m.tags[cid] = t
	return cid, true, t.SubscriberCount, nil
}

func (m *memTagRepo) Unsubscribe(ctx context.Context, accountID string, tagID int64, _ int64) (int64, bool, int64, error) {
	if _, ok := m.tags[tagID]; !ok {
		return 0, false, 0, api.ErrNotFound
	}
	canon, _ := m.CanonicalizeIDs(ctx, []int64{tagID})
	cid := canon[0]
	if m.subs[accountID] != nil {
		if _, exists := m.subs[accountID][cid]; exists {
			delete(m.subs[accountID], cid)
			t := m.tags[cid]
			if t.SubscriberCount > 0 {
				t.SubscriberCount--
			}
			m.tags[cid] = t
			return cid, true, t.SubscriberCount, nil
		}
	}
	return cid, false, m.tags[cid].SubscriberCount, nil
}

func (m *memTagRepo) IsSubscribed(_ context.Context, accountID string, tagID int64) (bool, error) {
	_, ok := m.subs[accountID][tagID]
	return ok, nil
}

func (m *memTagRepo) ListSubscribedTags(_ context.Context, accountID string, accepted []string, _, _ int) ([]api.SubscribedTag, int64, error) {
	var out []api.SubscribedTag
	for tid, ts := range m.subs[accountID] {
		if t, err := m.GetByID(context.Background(), tid, accepted); err == nil {
			out = append(out, api.SubscribedTag{Tag: t, SubscribedAt: ts})
		}
	}
	return out, int64(len(out)), nil
}

func (m *memTagRepo) ExportSubscribedTags(ctx context.Context, accountID string) ([]api.SubscribedTag, error) {
	rows, _, err := m.ListSubscribedTags(ctx, accountID, nil, 1, 100)
	return rows, err
}

func (m *memTagRepo) CleanupAccountSubscriptions(_ context.Context, accountID string) error {
	delete(m.subs, accountID)
	return nil
}

func (m *memTagRepo) SetFeaturedWorks(_ context.Context, tagID int64, works []api.TagFeaturedWork, maxFeatured int, now int64) (api.Tag, error) {
	if maxFeatured > 0 && len(works) > maxFeatured {
		return api.Tag{}, api.ErrFeaturedLimit
	}
	t, ok := m.tags[tagID]
	if !ok {
		return api.Tag{}, api.ErrNotFound
	}
	if t.MergedIntoTagID > 0 {
		return api.Tag{}, api.ErrMerged
	}
	t.FeaturedWorks = works
	t.UpdatedAt = now
	m.tags[tagID] = t
	return t, nil
}

func (m *memTagRepo) RemoveFeaturedWork(_ context.Context, tagID int64, kind, workID string, now int64) (api.Tag, error) {
	t, ok := m.tags[tagID]
	if !ok {
		return api.Tag{}, api.ErrNotFound
	}
	t.FeaturedWorks = slices.DeleteFunc(t.FeaturedWorks, func(w api.TagFeaturedWork) bool {
		return w.Kind == kind && w.ID == workID
	})
	t.UpdatedAt = now
	m.tags[tagID] = t
	return t, nil
}

func (m *memTagRepo) SearchLocalTags(_ context.Context, _ content.SearchFallbackQuery) ([]content.SearchItem, error) {
	return nil, nil
}

func TestTagsMultilingualUGCAndI18n(t *testing.T) {
	routes := fakeRoutes{}
	h := Handlers{
		Store:     newMemTagRepo(),
		Guard:     fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	// 1. Create multilingual UGC tag -> 201 Created
	rec := httptest.NewRecorder()
	routes["POST /api/v1/tags"].ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/tags", strings.NewReader(`{"defaultLocale":"en","names":[{"locale":"en","primaryName":"Anime","aliases":["Animation"]},{"locale":"zh-Hans","primaryName":"动画"}]}`)))
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"tagId":1`) {
		t.Fatalf("unexpected tag create: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Search negotiates Accept-Language -> zh-Hans displayName
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tags?query=ani", nil)
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["GET /api/v1/tags"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"displayName":"动画"`) {
		t.Fatalf("unexpected localized tag search: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Invalid locale -> 422 localized zh-Hans
	req = httptest.NewRequest(http.MethodPost, "/api/v1/tags", strings.NewReader(`{"defaultLocale":"bad_locale","names":[{"locale":"bad_locale","primaryName":"X"}]}`))
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["POST /api/v1/tags"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Language") != "zh-Hans" || !strings.Contains(rec.Body.String(), `"tags.invalid_locale"`) {
		t.Fatalf("unexpected invalid locale: %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}
}

func TestTagsWikiHeatLockAndModeratorBypass(t *testing.T) {
	repo := newMemTagRepo()
	repo.seed(api.Tag{
		TagID:         10,
		DefaultLocale: "en",
		Names: []api.LocalizedName{
			{Locale: "en", PrimaryName: "Vocaloid"},
			{Locale: "zh-Hans", PrimaryName: "术力口"},
		},
	})

	liveCount := int64(50)
	cs := registry.NewContentSources()
	if err := cs.AddTagContentSource(content.TagContentSource{
		Kind:         "video",
		ListByTagIDs: func(context.Context, content.TagContentQuery) ([]content.TagWorkItem, bool, error) { return nil, false, nil },
		CountByTags:  func(context.Context, []int64) (int64, error) { return liveCount, nil },
	}); err != nil {
		t.Fatal(err)
	}

	auditRec := &fakeAudit{}
	routes := fakeRoutes{}
	h := Handlers{
		Store:          repo,
		ContentSources: cs.Seal(),
		Permissions:    fakePermissions{moderators: map[string]bool{"mod-1": true}},
		RuntimeCfg:     fakeRuntimeCfg{raw: []byte(`{"autoLockUsageThreshold":100}`)},
		Guard:          fakeGuard{p: access.Principal{AccountID: "user-1", UID: 100}},
		Responder:      stubResponder{},
		Audit:          auditRec,
		Clock:          fakeClock{now: time.UnixMilli(1700000000000)},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// Regular user edits wiki when live usage < threshold -> 200 OK, revision 1
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/tags/10/wiki", strings.NewReader(`{"wikiSummary":{"en":"Synthesized singing","zh-Hans":"歌声合成音乐"},"editComment":"initial"}`))
	req.SetPathValue("tagId", "10")
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec := httptest.NewRecorder()
	routes["PATCH /api/v1/tags/{tagId}/wiki"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"revisionNumber":1`) || !strings.Contains(rec.Body.String(), `"wikiSummary":"歌声合成音乐"`) {
		t.Fatalf("wiki update failed: %d %s", rec.Code, rec.Body.String())
	}

	// Raise live usage >= threshold (100) -> auto heat-lock activates!
	liveCount = 150

	// Regular user blocked on PATCH /api/v1/tags/10/wiki -> 403 tags.locked
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/tags/10/wiki", strings.NewReader(`{"coverKey":"cover-1"}`))
	req.SetPathValue("tagId", "10")
	rec = httptest.NewRecorder()
	routes["PATCH /api/v1/tags/{tagId}/wiki"].ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"tags.locked"`) {
		t.Fatalf("expected heat-lock 403 on wiki patch, got %d %s", rec.Code, rec.Body.String())
	}

	// Regular user also blocked on PATCH /api/v1/tags/10 -> 403 tags.locked
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/tags/10", strings.NewReader(`{"defaultLocale":"zh-Hans"}`))
	req.SetPathValue("tagId", "10")
	rec = httptest.NewRecorder()
	routes["PATCH /api/v1/tags/{tagId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"tags.locked"`) {
		t.Fatalf("expected heat-lock 403 on tag patch, got %d %s", rec.Code, rec.Body.String())
	}

	// GET /api/v1/tags/10/wiki reports heatLocked=true and usageCount=150
	req = httptest.NewRequest(http.MethodGet, "/api/v1/tags/10/wiki", nil)
	req.SetPathValue("tagId", "10")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/tags/{tagId}/wiki"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"heatLocked":true`) || !strings.Contains(rec.Body.String(), `"usageCount":150`) {
		t.Fatalf("unexpected wiki heat-lock detail: %d %s", rec.Code, rec.Body.String())
	}

	// Moderator bypasses heat-lock and can edit wiki -> revision 2
	modRoutes := fakeRoutes{}
	hMod := h
	hMod.Guard = fakeGuard{p: access.Principal{AccountID: "mod-1", UID: 1}}
	if err := hMod.Register(modRoutes); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/tags/10/wiki", strings.NewReader(`{"coverKey":"cover-mod"}`))
	req.SetPathValue("tagId", "10")
	rec = httptest.NewRecorder()
	modRoutes["PATCH /api/v1/tags/{tagId}/wiki"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"revisionNumber":2`) {
		t.Fatalf("expected moderator bypass on heat-locked tag, got %d %s", rec.Code, rec.Body.String())
	}

	// Admin explicitly unlocks high-heat tag -> regular user can edit again!
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/admin/tags/10/lock", nil)
	req.SetPathValue("tagId", "10")
	rec = httptest.NewRecorder()
	modRoutes["DELETE /api/v1/admin/tags/{tagId}/lock"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("unlock failed: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/tags/10/wiki", strings.NewReader(`{"coverKey":"cover-user"}`))
	req.SetPathValue("tagId", "10")
	rec = httptest.NewRecorder()
	routes["PATCH /api/v1/tags/{tagId}/wiki"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"revisionNumber":3`) {
		t.Fatalf("expected regular edit after explicit unlock, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestTagsSubscriptionsHierarchyMergeAndCreationToggle(t *testing.T) {
	repo := newMemTagRepo()
	repo.seed(api.Tag{TagID: 1, DefaultLocale: "en", Names: []api.LocalizedName{{Locale: "en", PrimaryName: "Music"}}})
	repo.seed(api.Tag{TagID: 2, DefaultLocale: "en", Names: []api.LocalizedName{{Locale: "en", PrimaryName: "Electronic"}}})
	repo.seed(api.Tag{TagID: 3, DefaultLocale: "en", Names: []api.LocalizedName{{Locale: "en", PrimaryName: "EDM"}}})

	auditRec := &fakeAudit{}
	routes := fakeRoutes{}
	h := Handlers{
		Store:      repo,
		RuntimeCfg: fakeRuntimeCfg{raw: []byte(`{"allowUserCreateTags":false,"maxParentDepth":2,"maxParentsPerTag":1,"maxSubscriptionsPerUser":1}`)},
		Guard:      fakeGuard{p: access.Principal{AccountID: "acct-u1", UID: 50}},
		Responder:  stubResponder{},
		Audit:      auditRec,
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// User creation disabled -> 403
	rec := httptest.NewRecorder()
	routes["POST /api/v1/tags"].ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/tags", strings.NewReader(`{"names":[{"locale":"en","primaryName":"NewTag"}]}`)))
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"tags.user_creation_disabled"`) {
		t.Fatalf("expected user creation disabled 403, got %d %s", rec.Code, rec.Body.String())
	}

	// Merge 3 -> 2
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/tags/3/merge", strings.NewReader(`{"targetTagId":2}`))
	req.SetPathValue("tagId", "3")
	rec = httptest.NewRecorder()
	routes["POST /api/v1/admin/tags/{tagId}/merge"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"canonicalTagId":2`) {
		t.Fatalf("merge failed: %d %s", rec.Code, rec.Body.String())
	}

	// Cannot add parent to merged tag 3 -> 409 tags.tag_merged
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/tags/3/parents/1", nil)
	req.SetPathValue("tagId", "3")
	req.SetPathValue("parentTagId", "1")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/admin/tags/{tagId}/parents/{parentTagId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"tags.tag_merged"`) {
		t.Fatalf("expected tag_merged 409, got %d %s", rec.Code, rec.Body.String())
	}

	// Add parent 1 -> 2 succeeds; adding 2 -> 1 rejects cycle -> 409 tags.hierarchy_cycle
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/tags/2/parents/1", nil)
	req.SetPathValue("tagId", "2")
	req.SetPathValue("parentTagId", "1")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/admin/tags/{tagId}/parents/{parentTagId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("add parent failed: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/tags/1/parents/2", nil)
	req.SetPathValue("tagId", "1")
	req.SetPathValue("parentTagId", "2")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/admin/tags/{tagId}/parents/{parentTagId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"tags.hierarchy_cycle"`) {
		t.Fatalf("expected hierarchy cycle 409, got %d %s", rec.Code, rec.Body.String())
	}

	// Subscribe to merged tag 3 canonicalizes to tag 2!
	req = httptest.NewRequest(http.MethodPut, "/api/v1/tags/3/subscription", nil)
	req.SetPathValue("tagId", "3")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/tags/{tagId}/subscription"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"tagId":2`) || !strings.Contains(rec.Body.String(), `"subscriberCount":1`) {
		t.Fatalf("subscribe canonicalization failed: %d %s", rec.Code, rec.Body.String())
	}

	// Second distinct subscription hits maxSubscriptionsPerUser=1 -> 409 tags.subscription_limit_reached
	req = httptest.NewRequest(http.MethodPut, "/api/v1/tags/1/subscription", nil)
	req.SetPathValue("tagId", "1")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/tags/{tagId}/subscription"].ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"tags.subscription_limit_reached"`) {
		t.Fatalf("expected subscription limit 409, got %d %s", rec.Code, rec.Body.String())
	}

	// List subscribed tags returns tag 2
	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/subscribed-tags"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me/subscribed-tags", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"tagId":2`) {
		t.Fatalf("list subscribed tags failed: %d %s", rec.Code, rec.Body.String())
	}
}

func TestTagsCrossGenreWorksFeedsBlockingAndFeatured(t *testing.T) {
	repo := newMemTagRepo()
	repo.seed(api.Tag{TagID: 10, DefaultLocale: "en", Names: []api.LocalizedName{{Locale: "en", PrimaryName: "Anime"}}})
	repo.seed(api.Tag{TagID: 11, DefaultLocale: "en", Names: []api.LocalizedName{{Locale: "en", PrimaryName: "Mecha"}}, ParentTagIDs: []int64{10}})
	repo.seed(api.Tag{TagID: 12, DefaultLocale: "en", Names: []api.LocalizedName{{Locale: "en", PrimaryName: "Cartoon"}}, MergedIntoTagID: 10})
	repo.seed(api.Tag{TagID: 99, DefaultLocale: "en", Names: []api.LocalizedName{{Locale: "en", PrimaryName: "Spoiler"}}})

	cs := registry.NewContentSources()
	_ = cs.AddTagContentSource(content.TagContentSource{
		Kind: "video",
		ListByTagIDs: func(_ context.Context, q content.TagContentQuery) ([]content.TagWorkItem, bool, error) {
			items := []content.TagWorkItem{
				{Kind: "video", ID: "v-1", Title: "Latest Video", AuthorAccountID: "author-ok", TagIDs: []int64{10}, Popularity: 20, PublishedAt: 3000},
				{Kind: "video", ID: "v-blocked-author", Title: "Hidden Author", AuthorAccountID: "author-bad", TagIDs: []int64{10}, Popularity: 999, PublishedAt: 4000},
				{Kind: "video", ID: "v-blocked-tag", Title: "Spoiler Video", AuthorAccountID: "author-ok", TagIDs: []int64{10, 99}, Popularity: 888, PublishedAt: 3500},
			}
			if slices.Contains(q.TagIDs, 11) {
				items = append(items, content.TagWorkItem{Kind: "video", ID: "v-child", Title: "Mecha Child Video", AuthorAccountID: "author-ok", TagIDs: []int64{11}, Popularity: 500, PublishedAt: 2500})
			}
			return items, false, nil
		},
	})
	_ = cs.AddTagContentSource(content.TagContentSource{
		Kind: "article",
		ListByTagIDs: func(_ context.Context, _ content.TagContentQuery) ([]content.TagWorkItem, bool, error) {
			return []content.TagWorkItem{
				{Kind: "article", ID: "a-1", Title: "Hot Article", AuthorAccountID: "author-ok", TagIDs: []int64{12}, Popularity: 900, PublishedAt: 2000},
				{Kind: "article", ID: "a-2", Title: "Old Article", AuthorAccountID: "author-ok", TagIDs: []int64{10}, Popularity: 10, PublishedAt: 1000},
			}, false, nil
		},
	})

	blockedAuthor := "author-bad"
	works := fakeWorkLookup{
		works: map[string]content.WorkSummary{
			"video:v-1":   {Kind: "video", ID: "v-1", Title: "Youth Approved Video", AuthorAccountID: "author-ok", YouthApproved: true, AgeRating: access.RatingAll, CreatedAt: 3000},
			"article:a-1": {Kind: "article", ID: "a-1", Title: "Non Youth Article", AuthorAccountID: "author-ok", YouthApproved: false, AgeRating: access.RatingTeen, CreatedAt: 2000},
		},
	}

	routes := fakeRoutes{}
	h := Handlers{
		Store:          repo,
		ContentSources: cs.Seal(),
		Works:          works,
		ContentPolicy: fakeContentPolicy{
			rules: BlockRuleSet{
				Authors: []*string{&blockedAuthor},
				Tags:    []float64{99},
			},
		},
		Guard:     fakeGuard{p: access.Principal{AccountID: "viewer-1", UID: 77}, youthOnly: true},
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// 1. tab=latest with includeChildren=true merges video + article, filters blocked author & blocked tag, supports cursor pagination!
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tags/10/works?tab=latest&includeChildren=true&limit=2", nil)
	req.SetPathValue("tagId", "10")
	rec := httptest.NewRecorder()
	routes["GET /api/v1/tags/{tagId}/works"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("latest works failed: %d %s", rec.Code, rec.Body.String())
	}
	var page1 struct {
		Data []TagWorkDTO    `json:"data"`
		Meta *transport.Meta `json:"meta"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page1); err != nil {
		t.Fatal(err)
	}
	if len(page1.Data) != 2 || page1.Data[0].ID != "v-1" || page1.Data[1].ID != "v-child" || !page1.Meta.Page.HasMore || page1.Meta.Page.NextCursor == "" {
		t.Fatalf("unexpected page1 latest feed: %+v meta=%+v", page1.Data, page1.Meta)
	}

	// Page 2 using nextCursor returns a-1 then a-2
	req = httptest.NewRequest(http.MethodGet, "/api/v1/tags/10/works?tab=latest&includeChildren=true&limit=2&cursor="+page1.Meta.Page.NextCursor, nil)
	req.SetPathValue("tagId", "10")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/tags/{tagId}/works"].ServeHTTP(rec, req)
	var page2 struct {
		Data []TagWorkDTO    `json:"data"`
		Meta *transport.Meta `json:"meta"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page2); err != nil {
		t.Fatal(err)
	}
	if len(page2.Data) != 2 || page2.Data[0].ID != "a-1" || page2.Data[1].ID != "a-2" || page2.Meta.Page.HasMore {
		t.Fatalf("unexpected page2 latest feed: %+v meta=%+v", page2.Data, page2.Meta)
	}

	// Cross-tab cursor reuse returns 422 tags.invalid_cursor
	req = httptest.NewRequest(http.MethodGet, "/api/v1/tags/10/works?tab=hot&cursor="+page1.Meta.Page.NextCursor, nil)
	req.SetPathValue("tagId", "10")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/tags/{tagId}/works"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"tags.invalid_cursor"`) {
		t.Fatalf("expected invalid_cursor 422, got %d %s", rec.Code, rec.Body.String())
	}

	// 2. tab=hot sorts by popularity DESC (a-1=900, v-1=20, a-2=10)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/tags/10/works?tab=hot&limit=10", nil)
	req.SetPathValue("tagId", "10")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/tags/{tagId}/works"].ServeHTTP(rec, req)
	var hotPage struct {
		Data []TagWorkDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &hotPage); err != nil {
		t.Fatal(err)
	}
	if len(hotPage.Data) != 3 || hotPage.Data[0].ID != "a-1" || hotPage.Data[1].ID != "v-1" || hotPage.Data[2].ID != "a-2" {
		t.Fatalf("unexpected hot order: %+v", hotPage.Data)
	}

	// 3. Admin sets featured works & youthMode filters out non-youth-approved article a-1!
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/tags/10/featured", strings.NewReader(`{"works":[{"kind":"video","id":"v-1","order":1},{"kind":"article","id":"a-1","order":2}]}`))
	req.SetPathValue("tagId", "10")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/admin/tags/{tagId}/featured"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("set featured failed: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/tags/10/works?tab=featured", nil)
	req.SetPathValue("tagId", "10")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/tags/{tagId}/works"].ServeHTTP(rec, req)
	var featPage struct {
		Data []TagWorkDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &featPage); err != nil {
		t.Fatal(err)
	}
	if len(featPage.Data) != 1 || featPage.Data[0].ID != "v-1" || !featPage.Data[0].Featured {
		t.Fatalf("expected youth-filtered featured [v-1], got %+v", featPage.Data)
	}
}
