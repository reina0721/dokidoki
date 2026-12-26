package httpapi_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/hotboard"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/indexing"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/registry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/textnorm"
)

// --- Test Doubles ---

type testClock struct{ now time.Time }

func (c testClock) Now() time.Time { return c.now }

type testResponder struct{}

func (testResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}
func (testResponder) Created(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}
func (testResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (testResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{
		Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message, Details: spec.Details},
	})
}
func (testResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type testGuard struct {
	principal *access.Principal
}

func (g *testGuard) Optional(fn func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, g.principal) }
}
func (g *testGuard) RequireSession(fn func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if g.principal == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fn(w, r, *g.principal)
	}
}
func (g *testGuard) RequireActiveSession(fn func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(fn)
}
func (g *testGuard) RequirePermission(_ string, fn func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(fn)
}

type testRoutes struct{ mux *http.ServeMux }

func (tr *testRoutes) AddRoute(rt transport.Route) error {
	tr.mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	return nil
}

type testAudit struct {
	events []audit.Event
}

func (a *testAudit) Record(_ context.Context, ev audit.Event) error {
	a.events = append(a.events, ev)
	return nil
}

type testCfg struct{ raw []byte }

func (c *testCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != "search" || len(c.raw) == 0 {
		return nil, 0, false, nil
	}
	return c.raw, 1, true, nil
}

type testPrefs struct {
	noRecent map[string]bool
}

func (p testPrefs) PreferencesByAccountID(_ context.Context, _ string) (httpapi.UserPreferences, bool, error) {
	return httpapi.UserPreferences{}, true, nil
}
func (p testPrefs) NoRecentSearch(_ context.Context, accountID string) (bool, error) {
	return p.noRecent[accountID], nil
}

type testVideos struct {
	byRef map[string]httpapi.ResolvedVideo
}

func (v testVideos) Resolve(_ context.Context, ref string) (httpapi.ResolvedVideo, bool, error) {
	rv, ok := v.byRef[ref]
	return rv, ok, nil
}

type testArticles struct {
	byRef map[string]httpapi.ResolvedArticle
}

func (a testArticles) Resolve(_ context.Context, ref string) (httpapi.ResolvedArticle, bool, error) {
	ra, ok := a.byRef[ref]
	return ra, ok, nil
}

type testIndexClient struct {
	enabled      bool
	searchErr    error
	searchRes    search.SearchResult
	suggestRes   []string
	schemaCalls  int
	lastSynonyms []string
	lastQuery    search.Query
}

func (c *testIndexClient) Enabled() bool { return c.enabled }
func (c *testIndexClient) EnsureSchema(_ context.Context, synonyms []string) error {
	c.schemaCalls++
	c.lastSynonyms = slices.Clone(synonyms)
	return nil
}
func (c *testIndexClient) Upsert(context.Context, search.Document) error { return nil }
func (c *testIndexClient) Delete(context.Context, string, string) error  { return nil }
func (c *testIndexClient) Search(_ context.Context, q search.Query) (search.SearchResult, error) {
	c.lastQuery = q
	if c.searchErr != nil {
		return search.SearchResult{}, c.searchErr
	}
	return c.searchRes, nil
}
func (c *testIndexClient) Suggest(_ context.Context, _ string, _ int) ([]string, error) {
	return c.suggestRes, nil
}

type testEmbedder struct {
	byText map[string][]float32
}

func (e testEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, txt := range texts {
		if v, ok := e.byText[txt]; ok {
			out[i] = v
		} else {
			out[i] = []float32{0.1, 0.1, 0.1}
		}
	}
	return out, nil
}
func (e testEmbedder) Dimensions() int { return 3 }

type memCacheNS struct {
	mu   sync.Mutex
	data map[string]any
}

func (m *memCacheNS) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	m.mu.Lock()
	if v, ok := m.data[key]; ok {
		m.mu.Unlock()
		return v, nil
	}
	m.mu.Unlock()
	ent, err := load(ctx)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.data[key] = ent.Value
	m.mu.Unlock()
	return ent.Value, nil
}
func (m *memCacheNS) Get(_ context.Context, key string) (any, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.data[key]
	return v, ok
}
func (m *memCacheNS) Set(_ context.Context, key string, e hotcache.Entry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[key] = e.Value
}
func (m *memCacheNS) Delete(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, key)
}
func (m *memCacheNS) Purge() {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.data)
}

type testHotCache struct{}

func (testHotCache) Namespace(hotcache.Spec) (hotcache.Namespace, error) {
	return &memCacheNS{data: map[string]any{}}, nil
}

type testJobs struct {
	reqs []jobs.Request
}

func (j *testJobs) Enqueue(_ context.Context, req jobs.Request) (string, error) {
	j.reqs = append(j.reqs, req)
	return "job-" + strconv.Itoa(len(j.reqs)), nil
}
func (j *testJobs) CancelByDedupe(context.Context, string) error { return nil }
func (j *testJobs) GetStatus(context.Context, string) (jobs.Record, bool, error) {
	return jobs.Record{}, false, nil
}

// In-memory api.Store implementing all persistence contracts for full HTTP testing.
type memStore struct {
	mu       sync.Mutex
	docs     map[string]api.SearchDocument
	synonyms []api.SynonymGroup
	history  map[string][]api.HistoryEntry
	events   map[string]api.HotEvent
	board    map[string]api.HotTerm
	seq      int
}

func newMemStore() *memStore {
	return &memStore{
		docs:    map[string]api.SearchDocument{},
		history: map[string][]api.HistoryEntry{},
		events:  map[string]api.HotEvent{},
		board:   map[string]api.HotTerm{},
	}
}

func (s *memStore) UpsertDocument(_ context.Context, doc api.SearchDocument) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if doc.DocKey == "" {
		doc.DocKey = api.MakeDocKey(doc.Kind, doc.ID)
	}
	s.docs[doc.DocKey] = doc
	return nil
}

func (s *memStore) DeleteDocument(_ context.Context, kind, id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := api.MakeDocKey(kind, id)
	_, ok := s.docs[k]
	delete(s.docs, k)
	return ok, nil
}

func (s *memStore) GetDocument(_ context.Context, kind, id string) (api.SearchDocument, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.docs[api.MakeDocKey(kind, id)]
	return d, ok, nil
}

func (s *memStore) ScanDocuments(_ context.Context, kinds []string, afterDocKey string, limit int) ([]api.SearchDocument, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var keys []string
	for k, d := range s.docs {
		if k <= afterDocKey {
			continue
		}
		if len(kinds) > 0 && !slices.Contains(kinds, d.Kind) {
			continue
		}
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if limit > 0 && len(keys) > limit {
		keys = keys[:limit]
	}
	out := make([]api.SearchDocument, 0, len(keys))
	for _, k := range keys {
		out = append(out, s.docs[k])
	}
	return out, nil
}

func (s *memStore) ListDocuments(_ context.Context, f api.DocumentFilter) ([]api.SearchDocument, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.SearchDocument
	for _, d := range s.docs {
		if len(f.Kinds) > 0 && !slices.Contains(f.Kinds, d.Kind) {
			continue
		}
		if f.AuthorUID != nil && d.AuthorUID != *f.AuthorUID {
			continue
		}
		if f.Partition != "" && !strings.EqualFold(d.Partition, f.Partition) {
			continue
		}
		if f.SubPartition != "" && !strings.EqualFold(d.SubPartition, f.SubPartition) {
			continue
		}
		if f.HasSubtitles != nil && d.HasSubtitles != *f.HasSubtitles {
			continue
		}
		if f.MinDuration != nil && d.DurationSeconds < *f.MinDuration {
			continue
		}
		if f.MaxDuration != nil && d.DurationSeconds > *f.MaxDuration {
			continue
		}
		if f.PublishedFrom != nil && d.PublishedAt < *f.PublishedFrom {
			continue
		}
		if f.PublishedTo != nil && d.PublishedAt > *f.PublishedTo {
			continue
		}
		if f.RequireImage && !(d.HasPHash || d.HasDHash || d.ImageHash != "" || len(d.FeatureVector) > 0) {
			continue
		}
		out = append(out, d)
	}
	return out, nil
}

func (s *memStore) ListSynonyms(_ context.Context, onlyEnabled bool) ([]api.SynonymGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.SynonymGroup
	for _, g := range s.synonyms {
		if onlyEnabled && !g.Enabled {
			continue
		}
		out = append(out, g)
	}
	return out, nil
}

func (s *memStore) ReplaceSynonyms(_ context.Context, groups []api.SynonymGroup, now int64) ([]api.SynonymGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]api.SynonymGroup, 0, len(groups))
	for _, g := range groups {
		if g.GroupID == "" {
			s.seq++
			g.GroupID = "syn-" + strconv.Itoa(s.seq)
		}
		g.UpdatedAt = now
		out = append(out, g)
	}
	s.synonyms = out
	return out, nil
}

func (s *memStore) UpsertHistory(_ context.Context, accountID, query, norm string, maxPerUser int, now int64) (api.HistoryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := s.history[accountID]
	for i := range rows {
		if rows[i].NormalizedQuery == norm {
			rows[i].Query = query
			rows[i].SearchCount++
			rows[i].UpdatedAt = now
			s.history[accountID] = rows
			return rows[i], nil
		}
	}
	s.seq++
	entry := api.HistoryEntry{
		TermID:          "term-" + strconv.Itoa(s.seq),
		AccountID:       accountID,
		Query:           query,
		NormalizedQuery: norm,
		SearchCount:     1,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	rows = append([]api.HistoryEntry{entry}, rows...)
	if maxPerUser > 0 && len(rows) > maxPerUser {
		rows = rows[:maxPerUser]
	}
	s.history[accountID] = rows
	return entry, nil
}

func (s *memStore) ListHistory(_ context.Context, accountID string, limit int) ([]api.HistoryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := slices.Clone(s.history[accountID])
	slices.SortFunc(rows, func(a, b api.HistoryEntry) int {
		if a.UpdatedAt != b.UpdatedAt {
			if a.UpdatedAt > b.UpdatedAt {
				return -1
			}
			return 1
		}
		return strings.Compare(b.TermID, a.TermID)
	})
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	return rows, nil
}

func (s *memStore) DeleteHistoryByTermID(_ context.Context, accountID, termID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := s.history[accountID]
	for i, r := range rows {
		if r.TermID == termID {
			s.history[accountID] = append(rows[:i], rows[i+1:]...)
			return true, nil
		}
	}
	return false, nil
}

func (s *memStore) ClearHistory(_ context.Context, accountID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.history, accountID)
	return nil
}

func (s *memStore) RecordHotEvent(_ context.Context, ev api.HotEvent) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := strconv.FormatInt(ev.BucketHour, 10) + "|" + ev.NormalizedQuery + "|" + ev.ActorKey
	if _, dup := s.events[key]; dup {
		return false, nil
	}
	s.events[key] = ev
	return true, nil
}

func (s *memStore) ListHotEventsSince(_ context.Context, minBucket int64, _ int) ([]api.HotEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.HotEvent
	for _, ev := range s.events {
		if ev.BucketHour >= minBucket {
			out = append(out, ev)
		}
	}
	return out, nil
}

func (s *memStore) ListHotBoard(_ context.Context, includeBlocked bool, limit int) ([]api.HotTerm, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.HotTerm
	for _, t := range s.board {
		if !includeBlocked && t.Blocked {
			continue
		}
		out = append(out, t)
	}
	hotboard.SortTerms(out)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *memStore) ReplaceComputedHotBoard(_ context.Context, computed []api.HotTerm, _ int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.board = map[string]api.HotTerm{}
	for _, t := range computed {
		s.board[t.NormalizedQuery] = t
	}
	return nil
}

func (s *memStore) ApplyHotTermMutations(_ context.Context, muts []api.HotTermMutation, now int64) ([]api.HotTerm, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range muts {
		norm := m.NormalizedQuery
		if norm == "" {
			norm = textnorm.Normalize(m.Query)
		}
		if m.Remove {
			delete(s.board, norm)
			continue
		}
		cur := s.board[norm]
		cur.NormalizedQuery = norm
		if m.Query != "" {
			cur.DisplayQuery = m.Query
		}
		prevBoost := cur.Boost
		if m.Pinned != nil {
			cur.Pinned = *m.Pinned
		}
		if m.PinOrder != nil {
			cur.PinOrder = *m.PinOrder
		}
		if m.Blocked != nil {
			cur.Blocked = *m.Blocked
		}
		if m.Boost != nil {
			cur.Score = cur.Score - prevBoost + *m.Boost
			cur.Boost = *m.Boost
		}
		cur.UpdatedAt = now
		s.board[norm] = cur
	}
	var out []api.HotTerm
	for _, t := range s.board {
		out = append(out, t)
	}
	hotboard.SortTerms(out)
	return out, nil
}

func (s *memStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	rows, err := s.ListHistory(ctx, accountID, 500)
	return api.ExportBundle{SearchHistory: rows}, err
}

func (s *memStore) CleanupAccountData(ctx context.Context, accountID string) error {
	return s.ClearHistory(ctx, accountID)
}

func buildTestPNG(t *testing.T, variant int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			switch variant {
			case 0:
				if x+y < 64 {
					img.SetRGBA(x, y, color.RGBA{R: 235, G: 215, B: uint8(x * 3), A: 255})
				} else {
					img.SetRGBA(x, y, color.RGBA{R: 20, G: 25, B: 35, A: 255})
				}
			case 1:
				if x+y < 64 {
					img.SetRGBA(x, y, color.RGBA{R: 230, G: 210, B: uint8(x * 3), A: 255})
				} else {
					img.SetRGBA(x, y, color.RGBA{R: 22, G: 28, B: 38, A: 255})
				}
			default:
				if ((x / 4) + (y / 8)) % 2 == 0 {
					img.SetRGBA(x, y, color.RGBA{R: 5, G: 5, B: 5, A: 255})
				} else {
					img.SetRGBA(x, y, color.RGBA{R: 250, G: 250, B: 250, A: 255})
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func newTestServer(t *testing.T) (*testRoutes, *memStore, *testGuard, *testIndexClient, *testCfg, *testPrefs, *testAudit, *testJobs) {
	t.Helper()
	now := time.Date(2026, 6, 1, 15, 0, 0, 0, time.UTC)
	st := newMemStore()
	idxClient := &testIndexClient{enabled: false}
	cfg := &testCfg{}
	prefs := &testPrefs{noRecent: map[string]bool{}}
	aud := &testAudit{}
	jb := &testJobs{}
	emb := testEmbedder{
		byText: map[string][]float32{
			"starlight piano melody": {1.0, 0.0, 0.0},
		},
	}

	sources := registry.NewSources()
	if err := sources.AddSearchSource(content.SearchSource{
		Kind: api.KindPost,
		SearchLocal: func(_ context.Context, _ content.SearchFallbackQuery) ([]content.SearchItem, error) {
			return []content.SearchItem{
				{
					Kind:        api.KindPost,
					ID:          "post-fallback-1",
					Title:       "Community Live Concert Recap",
					Snippet:     "Crowd highlights from the live concert in Tokyo",
					AuthorUID:   42,
					Partition:   "music",
					Views:       800,
					PublishedAt: now.Add(-2 * time.Hour).UnixMilli(),
				},
			}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	guard := &testGuard{principal: &access.Principal{AccountID: "acct-admin", UID: 1}}
	indexer := &indexing.Service{
		Store:       st,
		IndexClient: idxClient,
		Embedder:    emb,
		Jobs:        jb,
		RuntimeCfg:  cfg,
		Clock:       testClock{now: now},
	}

	tr := &testRoutes{mux: http.NewServeMux()}
	err := httpapi.Handlers{
		Store:       st,
		Indexer:     indexer,
		Sources:     sources.Seal(),
		IndexClient: idxClient,
		Embedder:    emb,
		Videos: testVideos{
			byRef: map[string]httpapi.ResolvedVideo{
				"10086": {
					VideoUUID: "vid-uuid-10086",
					VideoID:   10086,
					ShortCode: "DK1AbCdEf123",
					AuthorUID: 42,
					Published: true,
				},
				"DK1AbCdEf123": {
					VideoUUID: "vid-uuid-10086",
					VideoID:   10086,
					ShortCode: "DK1AbCdEf123",
					AuthorUID: 42,
					Published: true,
				},
			},
		},
		Articles: testArticles{
			byRef: map[string]httpapi.ResolvedArticle{
				"cv10042": {
					ArticleID: "art-uuid-10042",
					ArticleNo: 10042,
					ShortCode: "DA1XyZaBc789",
					Title:     "Deep Dive on Anime Compositing",
					AuthorUID: 77,
					Published: true,
				},
				"DA1XyZaBc789": {
					ArticleID: "art-uuid-10042",
					ArticleNo: 10042,
					ShortCode: "DA1XyZaBc789",
					Title:     "Deep Dive on Anime Compositing",
					AuthorUID: 77,
					Published: true,
				},
			},
		},
		RuntimeCfg:  cfg,
		HotCache:    testHotCache{},
		Preferences: prefs,
		Jobs:        jb,
		Guard:       guard,
		Responder:   testResponder{},
		Audit:       aud,
		Clock:       testClock{now: now},
	}.Register(tr)
	if err != nil {
		t.Fatal(err)
	}
	return tr, st, guard, idxClient, cfg, prefs, aud, jb
}

func doJSON(t *testing.T, mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.RemoteAddr = "198.51.100.7:1234"
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestFederatedSearchFiltersSortsDirectJumpAndDegrade503(t *testing.T) {
	tr, _, _, idxClient, cfg, _, _, _ := newTestServer(t)

	// Index three documents via admin upsert endpoint.
	baseTime := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC).UnixMilli()
	for _, payload := range []string{
		`{"id":"v1","kind":"video","shortCode":"DK1AbCdEf123","title":"Live Concert Short","body":"dokidoki live concert","tags":["音乐"],"topics":["anime"],"authorUid":42,"partition":"music","subPartition":"live","hasSubtitles":true,"durationSeconds":300,"views":1000,"danmakuCount":50,"favoriteCount":90,"publishedAt":` + strconv.FormatInt(baseTime, 10) + `}`,
		`{"id":"v2","kind":"video","title":"Live Concert Extended","body":"dokidoki live concert full","tags":["音乐"],"topics":["anime"],"authorUid":42,"partition":"music","subPartition":"live","hasSubtitles":false,"durationSeconds":1200,"views":5000,"danmakuCount":200,"favoriteCount":30,"publishedAt":` + strconv.FormatInt(baseTime+3600_000, 10) + `}`,
		`{"id":"v3","kind":"video","title":"Live Concert Spoiler","body":"spoiler clip","authorUid":99,"partition":"music","durationSeconds":4000,"views":9000,"danmakuCount":10,"favoriteCount":500,"publishedAt":` + strconv.FormatInt(baseTime+7200_000, 10) + `}`,
	} {
		rec := doJSON(t, tr.mux, http.MethodPost, "/api/v1/admin/search/documents/upsert", payload)
		if rec.Code != http.StatusOK {
			t.Fatalf("upsert failed: %d %s", rec.Code, rec.Body.String())
		}
	}

	// 1. Federated fallback search combining search-documents + passive search.sources@1 ("post") with structured operators.
	rec := doJSON(t, tr.mux, http.MethodGet, `/api/v1/search?q=from%3A42+%22live+concert%22+-spoiler&partition=music&sort=views`, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("search failed: %d %s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data httpapi.SearchResponseDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if !env.Data.Degraded || env.Data.Source != "local_fallback" {
		t.Fatalf("expected local_fallback degraded response, got %+v", env.Data)
	}
	if len(env.Data.Hits) != 3 {
		t.Fatalf("expected 3 hits (v2, v1, passive post-fallback-1), got %d: %+v", len(env.Data.Hits), env.Data.Hits)
	}
	if env.Data.Hits[0].ID != "v2" || env.Data.Hits[1].ID != "v1" || env.Data.Hits[2].ID != "post-fallback-1" {
		t.Fatalf("sort=views order mismatch: %+v", env.Data.Hits)
	}

	// 2. Multi-dimensional filter: durationBucket=under_10m + hasSubtitles=true + subPartition=live + sort=favorites.
	rec = doJSON(t, tr.mux, http.MethodGet, `/api/v1/search?q=concert&type=video&durationBucket=under_10m&hasSubtitles=true&subPartition=live&sort=favorites`, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("filtered search failed: %d %s", rec.Code, rec.Body.String())
	}
	env.Data = httpapi.SearchResponseDTO{}
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if len(env.Data.Hits) != 1 || env.Data.Hits[0].ID != "v1" {
		t.Fatalf("expected only v1 under_10m+subtitles, got %+v", env.Data.Hits)
	}

	// 3. Sort by danmaku & durationBucket=10m_30m.
	rec = doJSON(t, tr.mux, http.MethodGet, `/api/v1/search?q=concert&type=video&durationBucket=10m_30m&sort=danmaku`, "")
	env.Data = httpapi.SearchResponseDTO{}
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if len(env.Data.Hits) != 1 || env.Data.Hits[0].ID != "v2" {
		t.Fatalf("expected only v2 in 10m_30m, got %+v", env.Data.Hits)
	}

	// 4. Direct jump: DK1AbCdEf123 resolves via VideoResolver AND still returns normal hits!
	rec = doJSON(t, tr.mux, http.MethodGet, `/api/v1/search?q=DK1AbCdEf123`, "")
	env.Data = httpapi.SearchResponseDTO{}
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if env.Data.DirectMatch == nil || env.Data.DirectMatch.VideoID != 10086 || env.Data.DirectMatch.ShortCode != "DK1AbCdEf123" || env.Data.DirectMatch.MatchType != "short_code" {
		t.Fatalf("expected DK1 directMatch, got %+v", env.Data.DirectMatch)
	}
	if len(env.Data.Hits) != 1 || env.Data.Hits[0].ID != "v1" {
		t.Fatalf("expected normal hit alongside directMatch, got %+v", env.Data.Hits)
	}

	// 5. Direct jump: pure numeric ID 10086, cv10042 articleNo, and DA1XyZaBc789 article shortCode.
	rec = doJSON(t, tr.mux, http.MethodGet, `/api/v1/search?q=10086`, "")
	env.Data = httpapi.SearchResponseDTO{}
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if env.Data.DirectMatch == nil || env.Data.DirectMatch.MatchType != "video_id" || env.Data.DirectMatch.VideoID != 10086 {
		t.Fatalf("expected numeric directMatch, got %+v", env.Data.DirectMatch)
	}
	rec = doJSON(t, tr.mux, http.MethodGet, `/api/v1/search?q=CV10042`, "")
	env.Data = httpapi.SearchResponseDTO{}
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if env.Data.DirectMatch == nil || env.Data.DirectMatch.Kind != api.KindArticle || env.Data.DirectMatch.MatchType != "article_no" || env.Data.DirectMatch.ArticleNo != 10042 || env.Data.DirectMatch.ShortCode != "DA1XyZaBc789" {
		t.Fatalf("expected cv10042 article directMatch, got %+v", env.Data.DirectMatch)
	}
	rec = doJSON(t, tr.mux, http.MethodGet, `/api/v1/search?q=DA1XyZaBc789`, "")
	env.Data = httpapi.SearchResponseDTO{}
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if env.Data.DirectMatch == nil || env.Data.DirectMatch.Kind != api.KindArticle || env.Data.DirectMatch.MatchType != "short_code" || env.Data.DirectMatch.ID != "art-uuid-10042" {
		t.Fatalf("expected DA1 article directMatch, got %+v", env.Data.DirectMatch)
	}

	// 6. runtimecfg degradeToLocal=false returns 503 when external search.index@1 is unavailable or fails.
	cfg.raw = []byte(`{"degradeToLocal":false}`)
	rec = doJSON(t, tr.mux, http.MethodGet, `/api/v1/search?q=concert`, "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when degradeToLocal=false and index disabled, got %d %s", rec.Code, rec.Body.String())
	}

	// 7. When external index is enabled and healthy, serves external results directly.
	idxClient.enabled = true
	idxClient.searchRes = search.SearchResult{
		Hits:  []search.Hit{{ID: "ext-1", Kind: api.KindVideo, Title: "External Hit", Score: 9.5}},
		Total: 1,
	}
	rec = doJSON(t, tr.mux, http.MethodGet, `/api/v1/search?q=concert`, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("external index search failed: %d %s", rec.Code, rec.Body.String())
	}
	env.Data = httpapi.SearchResponseDTO{}
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if env.Data.Degraded || env.Data.Source != "index" || len(env.Data.Hits) != 1 || env.Data.Hits[0].ID != "ext-1" {
		t.Fatalf("expected external index hit, got %+v", env.Data)
	}

	// 8. External error with degradeToLocal=false -> 503.
	idxClient.searchErr = errors.New("cluster timeout")
	rec = doJSON(t, tr.mux, http.MethodGet, `/api/v1/search?q=concert`, "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on external error with degradeToLocal=false, got %d", rec.Code)
	}
}

func TestSuggestSynonymsSchemaSyncHistoryAndHotBoard(t *testing.T) {
	tr, _, guard, idxClient, _, prefs, aud, _ := newTestServer(t)

	// Index CJK document.
	rec := doJSON(t, tr.mux, http.MethodPost, "/api/v1/admin/search/documents/upsert",
		`{"id":"m1","kind":"video","title":"音樂現場精选","tags":["dokidoki","音樂"],"views":500}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("upsert: %d %s", rec.Code, rec.Body.String())
	}

	// Update synonyms and sync external schema.
	rec = doJSON(t, tr.mux, http.MethodPut, "/api/v1/admin/search/synonyms",
		`{"groups":[{"groupId":"g1","terms":["音乐","music","BGM"]}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("put synonyms: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, tr.mux, http.MethodGet, "/api/v1/admin/search/synonyms", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"BGM"`) {
		t.Fatalf("get synonyms: %d %s", rec.Code, rec.Body.String())
	}
	idxClient.enabled = true
	rec = doJSON(t, tr.mux, http.MethodPost, "/api/v1/admin/search/schema/sync", "")
	if rec.Code != http.StatusOK || idxClient.schemaCalls != 1 || len(idxClient.lastSynonyms) != 1 {
		t.Fatalf("schema sync: code=%d calls=%d syns=%v body=%s", rec.Code, idxClient.schemaCalls, idxClient.lastSynonyms, rec.Body.String())
	}

	// Pinyin autocomplete + Levenshtein didYouMean.
	idxClient.enabled = false
	rec = doJSON(t, tr.mux, http.MethodGet, "/api/v1/search/suggest?q=yinyue&limit=5", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("suggest pinyin: %d %s", rec.Code, rec.Body.String())
	}
	var sugEnv struct {
		Data httpapi.SuggestResponseDTO `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &sugEnv)
	if len(sugEnv.Data.Suggestions) == 0 {
		t.Fatalf("expected pinyin suggestions for yinyue, got %+v", sugEnv.Data)
	}

	rec = doJSON(t, tr.mux, http.MethodGet, "/api/v1/search/suggest?q=dokidko&limit=5", "")
	sugEnv.Data = httpapi.SuggestResponseDTO{}
	_ = json.Unmarshal(rec.Body.Bytes(), &sugEnv)
	if sugEnv.Data.DidYouMean != "dokidoki" {
		t.Fatalf("expected didYouMean=dokidoki, got %+v", sugEnv.Data)
	}

	// Cloud recent search history CRUD + noRecentSearch opt-out.
	guard.principal = &access.Principal{AccountID: "acct-user1", UID: 101}
	rec = doJSON(t, tr.mux, http.MethodPost, "/api/v1/me/search-history", `{"query":"DokiDoki Live"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("post history: %d %s", rec.Code, rec.Body.String())
	}
	var histPost struct {
		Data httpapi.RecordSearchHistoryResponseDTO `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &histPost)
	if !histPost.Data.Recorded || histPost.Data.Item == nil {
		t.Fatalf("expected recorded history entry, got %+v", histPost.Data)
	}
	termID := histPost.Data.Item.TermID

	rec = doJSON(t, tr.mux, http.MethodGet, "/api/v1/me/search-history", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), termID) {
		t.Fatalf("list history: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, tr.mux, http.MethodDelete, "/api/v1/me/search-history/"+termID, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete single history: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, tr.mux, http.MethodDelete, "/api/v1/me/search-history/"+termID, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting missing termId, got %d", rec.Code)
	}

	// Enable noRecentSearch preference -> POST skips recording, GET returns optedOut=true.
	prefs.noRecent["acct-user1"] = true
	rec = doJSON(t, tr.mux, http.MethodPost, "/api/v1/me/search-history", `{"query":"Should Not Save"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"optedOut":true`) {
		t.Fatalf("expected noRecentSearch opt-out, got %d %s", rec.Code, rec.Body.String())
	}

	// Curate hot terms (pin + block) and verify /api/v1/search/hot promotes pinned and excludes blocked.
	guard.principal = &access.Principal{AccountID: "acct-admin", UID: 1}
	rec = doJSON(t, tr.mux, http.MethodPut, "/api/v1/admin/search/hot-terms",
		`{"items":[{"query":"Festival 2026","pinned":true,"pinOrder":1},{"query":"SpamTerm","blocked":true},{"query":"AnimeOST","boost":15}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("put hot-terms: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, tr.mux, http.MethodGet, "/api/v1/search/hot?limit=10", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get hot board: %d %s", rec.Code, rec.Body.String())
	}
	var hotEnv struct {
		Data httpapi.HotBoardResponseDTO `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &hotEnv)
	if len(hotEnv.Data.Items) != 2 || hotEnv.Data.Items[0].Query != "Festival 2026" || !hotEnv.Data.Items[0].Pinned {
		t.Fatalf("unexpected hot board: %+v", hotEnv.Data)
	}
	for _, it := range hotEnv.Data.Items {
		if it.Query == "SpamTerm" {
			t.Fatalf("blocked hot term leaked into public board")
		}
	}

	// Verify static audit actions recorded.
	if len(aud.events) < 4 {
		t.Fatalf("expected admin audit events, got %d", len(aud.events))
	}
}

func TestSemanticRRFAndReverseImageSearchJSONAndMultipart(t *testing.T) {
	tr, _, _, _, _, _, _, _ := newTestServer(t)

	// Index two documents with embeddings + one with similar PNG and one with dissimilar PNG.
	pngOrig := buildTestPNG(t, 0)
	pngSimilar := buildTestPNG(t, 1)
	pngDiff := buildTestPNG(t, 2)

	rec := doJSON(t, tr.mux, http.MethodPost, "/api/v1/admin/search/documents/upsert",
		`{"id":"sub-1","kind":"subtitle","title":"Moonlit Evening Lyrics","body":"quiet night sky symphony","embedding":[0.98,0.05,0.0],"imageBase64":"`+base64.StdEncoding.EncodeToString(pngSimilar)+`","featureVector":[0.95,0.05,0.0]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("upsert sub-1: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, tr.mux, http.MethodPost, "/api/v1/admin/search/documents/upsert",
		`{"id":"art-1","kind":"article","title":"Starlight Piano Melody Guide","body":"starlight piano melody chords","embedding":[0.0,1.0,0.0],"imageBase64":"`+base64.StdEncoding.EncodeToString(pngDiff)+`","featureVector":[0.0,0.0,1.0]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("upsert art-1: %d %s", rec.Code, rec.Body.String())
	}

	// 1. Semantic vector-heavy (alpha=0.85) favors sub-1 whose vector aligns with [1,0,0].
	rec = doJSON(t, tr.mux, http.MethodPost, "/api/v1/search/semantic",
		`{"query":"starlight piano melody","kinds":["subtitle","article"],"alpha":0.85,"limit":10}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("semantic search: %d %s", rec.Code, rec.Body.String())
	}
	var semEnv struct {
		Data httpapi.SemanticSearchResponseDTO `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &semEnv)
	if len(semEnv.Data.Hits) != 2 || semEnv.Data.Hits[0].ID != "sub-1" || semEnv.Data.Hits[0].Snippet == "" {
		t.Fatalf("expected vector-aligned sub-1 first with snippet, got %+v", semEnv.Data)
	}

	// 2. Lexical-heavy (alpha=0.1) favors art-1 whose text matches exact query.
	rec = doJSON(t, tr.mux, http.MethodPost, "/api/v1/search/semantic",
		`{"query":"starlight piano melody","kinds":["subtitle","article"],"alpha":0.1,"limit":10}`)
	semEnv.Data = httpapi.SemanticSearchResponseDTO{}
	_ = json.Unmarshal(rec.Body.Bytes(), &semEnv)
	if len(semEnv.Data.Hits) != 2 || semEnv.Data.Hits[0].ID != "art-1" {
		t.Fatalf("expected lexical-aligned art-1 first at alpha=0.1, got %+v", semEnv.Data)
	}

	// 3. Reverse image search via JSON imageBase64 + featureVector -> matches similar sub-1 and excludes dissimilar art-1!
	rec = doJSON(t, tr.mux, http.MethodPost, "/api/v1/search/by-image",
		`{"imageBase64":"`+base64.StdEncoding.EncodeToString(pngOrig)+`","featureVector":[1.0,0.0,0.0],"maxDistance":10,"limit":10}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("by-image JSON: %d %s", rec.Code, rec.Body.String())
	}
	var imgEnv struct {
		Data httpapi.ImageSearchResponseDTO `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &imgEnv)
	if len(imgEnv.Data.Hits) != 1 || imgEnv.Data.Hits[0].ID != "sub-1" || imgEnv.Data.Hits[0].Distance > 6 {
		t.Fatalf("expected similar PNG sub-1 match with small distance, got %+v", imgEnv.Data)
	}

	// 4. Reverse image search via multipart/form-data upload.
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("image", "query.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(pngOrig)
	_ = mw.WriteField("maxDistance", "10")
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/search/by-image", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec = httptest.NewRecorder()
	tr.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("by-image multipart: %d %s", rec.Code, rec.Body.String())
	}
	imgEnv.Data = httpapi.ImageSearchResponseDTO{}
	_ = json.Unmarshal(rec.Body.Bytes(), &imgEnv)
	if len(imgEnv.Data.Hits) != 1 || imgEnv.Data.Hits[0].ID != "sub-1" {
		t.Fatalf("multipart reverse image search mismatch: %+v", imgEnv.Data)
	}

	// 5. Delete document via admin endpoint and verify 404 on second delete.
	rec = doJSON(t, tr.mux, http.MethodDelete, "/api/v1/admin/search/documents/subtitle/sub-1", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete doc: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, tr.mux, http.MethodDelete, "/api/v1/admin/search/documents/subtitle/sub-1", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on second delete, got %d", rec.Code)
	}
}

func TestClearHistoryAsyncUpsertAndHTTPAntiSpamHotDedupe(t *testing.T) {
	tr, st, guard, _, _, _, _, jb := newTestServer(t)

	// Async admin upsert queues search.index-document job.
	rec := doJSON(t, tr.mux, http.MethodPost, "/api/v1/admin/search/documents/upsert",
		`{"id":"async-1","kind":"entry","title":"DokiDoki Wiki Entry","async":true}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"queued":true`) || len(jb.reqs) != 1 || jb.reqs[0].Kind != api.JobKindIndexDocument {
		t.Fatalf("async upsert failed: code=%d body=%s jobs=%+v", rec.Code, rec.Body.String(), jb.reqs)
	}

	// Same user repeats search 5 times -> deduplicated to 1 hot event + 1 history entry with searchCount=5.
	guard.principal = &access.Principal{AccountID: "acct-spammer", UID: 77}
	for range 5 {
		rec = doJSON(t, tr.mux, http.MethodGet, "/api/v1/search?q=Vocaloid", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("search failed: %d %s", rec.Code, rec.Body.String())
		}
	}
	// Two distinct users search "IndieGame" -> ranks above "Vocaloid" on live hot board!
	guard.principal = &access.Principal{AccountID: "acct-a", UID: 78}
	_ = doJSON(t, tr.mux, http.MethodGet, "/api/v1/search?q=IndieGame", "")
	guard.principal = &access.Principal{AccountID: "acct-b", UID: 79}
	_ = doJSON(t, tr.mux, http.MethodGet, "/api/v1/search?q=IndieGame", "")

	rec = doJSON(t, tr.mux, http.MethodGet, "/api/v1/search/hot?limit=5", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("hot board failed: %d %s", rec.Code, rec.Body.String())
	}
	var hotEnv struct {
		Data httpapi.HotBoardResponseDTO `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &hotEnv)
	if len(hotEnv.Data.Items) < 2 || hotEnv.Data.Items[0].Query != "IndieGame" || hotEnv.Data.Items[0].UniqueActors != 2 || hotEnv.Data.Items[1].UniqueActors != 1 {
		t.Fatalf("expected IndieGame (2 actors) above Vocaloid (1 deduped actor), got %+v", hotEnv.Data.Items)
	}

	// Clear all history for acct-spammer.
	guard.principal = &access.Principal{AccountID: "acct-spammer", UID: 77}
	entries, _ := st.ListHistory(context.Background(), "acct-spammer", 10)
	if len(entries) != 1 || entries[0].SearchCount != 5 {
		t.Fatalf("expected 1 deduped history entry with searchCount=5, got %+v", entries)
	}
	rec = doJSON(t, tr.mux, http.MethodDelete, "/api/v1/me/search-history", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("clear history failed: %d", rec.Code)
	}
	entries, _ = st.ListHistory(context.Background(), "acct-spammer", 10)
	if len(entries) != 0 {
		t.Fatalf("expected empty history after clear, got %+v", entries)
	}
}
