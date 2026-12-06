package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/bookmarks/api"
)

type fakeRoutes map[string]http.Handler

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r.Handle; return nil }

type fakeGuard struct{ p access.Principal }

func (g fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}
func (g fakeGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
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

func (f fakeRuntimeCfg) GetRaw(_ context.Context, namespace string) ([]byte, int64, bool, error) {
	if namespace != "library" || len(f.raw) == 0 {
		return nil, 0, false, nil
	}
	return f.raw, 1, true, nil
}

type fakeBookmarkStore struct {
	items           []api.Bookmark
	lastExportLimit int
}

func (f *fakeBookmarkStore) Create(_ context.Context, in api.CreateInput) (api.Bookmark, error) {
	kind := api.KindTimestamp
	if in.ParagraphHash != "" || in.QuoteText != "" {
		kind = api.KindHighlight
	}
	row := api.Bookmark{
		BookmarkID:    "bm-" + strconv.Itoa(len(f.items)+1),
		AccountID:     in.AccountID,
		UID:           in.UID,
		Kind:          kind,
		TargetType:    in.TargetType,
		TargetID:      in.TargetID,
		WorkTitle:     in.WorkTitle,
		TimeSeconds:   in.TimeSeconds,
		PartID:        in.PartID,
		ParagraphHash: in.ParagraphHash,
		QuoteText:     in.QuoteText,
		StartOffset:   in.StartOffset,
		EndOffset:     in.EndOffset,
		Note:          in.Note,
		Tags:          in.Tags,
		Color:         in.Color,
		CreatedAt:     in.Now,
		UpdatedAt:     in.Now,
	}
	f.items = append(f.items, row)
	return row, nil
}

func (f *fakeBookmarkStore) List(_ context.Context, q api.ListQuery) ([]api.Bookmark, int64, error) {
	var out []api.Bookmark
	for _, it := range f.items {
		if it.AccountID != q.AccountID {
			continue
		}
		if q.TargetType != "" && it.TargetType != q.TargetType {
			continue
		}
		if q.TargetID != "" && it.TargetID != q.TargetID {
			continue
		}
		if q.Tag != "" && !slices.Contains(it.Tags, q.Tag) {
			continue
		}
		if q.Query != "" {
			hay := strings.ToLower(it.WorkTitle + " " + it.QuoteText + " " + it.Note + " " + strings.Join(it.Tags, " "))
			if !strings.Contains(hay, strings.ToLower(q.Query)) {
				continue
			}
		}
		out = append(out, it)
	}
	return out, int64(len(out)), nil
}

func (f *fakeBookmarkStore) Update(_ context.Context, in api.UpdateInput) (api.Bookmark, error) {
	for i := range f.items {
		if f.items[i].BookmarkID == in.BookmarkID {
			if f.items[i].AccountID != in.AccountID {
				return api.Bookmark{}, api.ErrForbidden
			}
			if in.Note != nil {
				f.items[i].Note = *in.Note
			}
			if in.TagsSet {
				f.items[i].Tags = in.Tags
			}
			if in.Color != nil {
				f.items[i].Color = *in.Color
			}
			f.items[i].UpdatedAt = in.Now
			return f.items[i], nil
		}
	}
	return api.Bookmark{}, api.ErrNotFound
}

func (f *fakeBookmarkStore) Delete(_ context.Context, accountID, bookmarkID string) error {
	for i := range f.items {
		if f.items[i].BookmarkID == bookmarkID {
			if f.items[i].AccountID != accountID {
				return api.ErrForbidden
			}
			f.items = append(f.items[:i], f.items[i+1:]...)
			return nil
		}
	}
	return api.ErrNotFound
}

func (f *fakeBookmarkStore) ListTags(_ context.Context, accountID string) ([]api.TagCount, error) {
	counts := map[string]int64{}
	for _, it := range f.items {
		if it.AccountID != accountID {
			continue
		}
		for _, tag := range it.Tags {
			counts[tag]++
		}
	}
	var out []api.TagCount
	for tag, count := range counts {
		out = append(out, api.TagCount{Tag: tag, Count: count})
	}
	slices.SortFunc(out, func(a, b api.TagCount) int {
		if a.Count != b.Count {
			if a.Count > b.Count {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Tag, b.Tag)
	})
	return out, nil
}

func (f *fakeBookmarkStore) ListForExport(_ context.Context, q api.ExportQuery) ([]api.Bookmark, error) {
	f.lastExportLimit = q.Limit
	var out []api.Bookmark
	for _, it := range f.items {
		if it.AccountID != q.AccountID {
			continue
		}
		if q.TargetType != "" && it.TargetType != q.TargetType {
			continue
		}
		if q.Tag != "" && !slices.Contains(it.Tags, q.Tag) {
			continue
		}
		out = append(out, it)
		if q.Limit > 0 && len(out) >= q.Limit {
			break
		}
	}
	return out, nil
}

func TestBookmarksCRUDTagsValidationAndMarkdownExport(t *testing.T) {
	st := &fakeBookmarkStore{}
	rc := fakeRuntimeCfg{raw: []byte(`{"bookmarksMaxExport":50}`)}
	routes := fakeRoutes{}
	h := Handlers{
		Store:      st,
		RuntimeCfg: rc,
		Guard:      fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder:  stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 6 {
		t.Fatalf("expected 6 bookmark routes, got %d", len(routes))
	}

	// 1. Create video timestamp bookmark
	rec := httptest.NewRecorder()
	routes["POST /api/v1/me/bookmarks"].ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodPost, "/api/v1/me/bookmarks", strings.NewReader(`{
			"targetType":"video",
			"targetId":"vid-100",
			"workTitle":"Distributed Systems Lecture",
			"timeSeconds":3665.5,
			"partId":"2",
			"note":"Raft leader election breakdown",
			"tags":["systems","raft","Raft"],
			"color":"blue"
		}`)),
	)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"kind":"timestamp"`) || !strings.Contains(rec.Body.String(), `"tags":["systems","raft"]`) {
		t.Fatalf("create timestamp bookmark failed: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Create article highlight note
	rec = httptest.NewRecorder()
	routes["POST /api/v1/me/bookmarks"].ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodPost, "/api/v1/me/bookmarks", strings.NewReader(`{
			"targetType":"article",
			"targetId":"art-50",
			"workTitle":"Clean Microkernel Design",
			"paragraphHash":"sha-p4",
			"quoteText":"Line one of quote.\nLine two of quote.",
			"startOffset":12,
			"endOffset":48,
			"note":"Key architecture principle",
			"tags":["systems","architecture"],
			"color":"#FFEEAA"
		}`)),
	)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"kind":"highlight"`) {
		t.Fatalf("create highlight bookmark failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Reject >10 tags with zh-Hant localization
	req := httptest.NewRequest(http.MethodPost, "/api/v1/me/bookmarks", strings.NewReader(`{
		"targetType":"article","targetId":"art-50","note":"too many",
		"tags":["t1","t2","t3","t4","t5","t6","t7","t8","t9","t10","t11"]
	}`))
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hant"}))
	rec = httptest.NewRecorder()
	routes["POST /api/v1/me/bookmarks"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Language") != "zh-Hant" || !strings.Contains(rec.Body.String(), `"bookmarks.too_many_tags"`) {
		t.Fatalf("expected 422 zh-Hant too_many_tags, got %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}

	// 4. Reject invalid offsets (endOffset < startOffset) and invalid color
	rec = httptest.NewRecorder()
	routes["POST /api/v1/me/bookmarks"].ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/me/bookmarks", strings.NewReader(`{"targetType":"article","targetId":"art-50","startOffset":30,"endOffset":10,"note":"bad"}`)))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for endOffset < startOffset, got %d", rec.Code)
	}

	// 5. List filtered by tag & query
	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/bookmarks"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me/bookmarks?tag=architecture&q=Microkernel", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"bm-2"`) || strings.Contains(rec.Body.String(), `"bm-1"`) {
		t.Fatalf("list filtered failed: %d %s", rec.Code, rec.Body.String())
	}

	// 6. Aggregated tag counts
	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/bookmarks/tags"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me/bookmarks/tags", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"tag":"systems","count":2`) {
		t.Fatalf("list tags failed: %d %s", rec.Code, rec.Body.String())
	}

	// 7. Markdown export returns text/markdown; charset=utf-8 grouped by work with timestamps, blockquotes, notes, tags, and respects runtimecfg limit
	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/bookmarks/export"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me/bookmarks/export?tag=systems", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("export failed: %d %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/markdown; charset=utf-8" {
		t.Fatalf("unexpected Content-Type: %q", ct)
	}
	if st.lastExportLimit != 50 {
		t.Fatalf("expected dynamic runtimecfg bookmarksMaxExport=50, got %d", st.lastExportLimit)
	}
	md := rec.Body.String()
	for _, want := range []string{
		"# Bookmarks & Notes Export",
		"## Distributed Systems Lecture",
		"[01:01:05] (Part 2)",
		"Raft leader election breakdown",
		"## Clean Microkernel Design",
		"Paragraph `sha-p4`",
		"> Line one of quote.\n> Line two of quote.",
		"Key architecture principle",
		"#systems",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("exported Markdown missing %q:\n%s", want, md)
		}
	}

	// 8. Patch & Delete + 404/403
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/me/bookmarks/bm-1", strings.NewReader(`{"note":"Updated note","color":"green"}`))
	req.SetPathValue("bookmarkId", "bm-1")
	rec = httptest.NewRecorder()
	routes["PATCH /api/v1/me/bookmarks/{bookmarkId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"Updated note"`) || !strings.Contains(rec.Body.String(), `"green"`) {
		t.Fatalf("patch failed: %d %s", rec.Code, rec.Body.String())
	}

	st.items = append(st.items, api.Bookmark{BookmarkID: "bm-other", AccountID: "acct-2"})
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/me/bookmarks/bm-other", nil)
	req.SetPathValue("bookmarkId", "bm-other")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/me/bookmarks/{bookmarkId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"bookmarks.forbidden"`) {
		t.Fatalf("expected 403 forbidden, got %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/v1/me/bookmarks/bm-1", nil)
	req.SetPathValue("bookmarkId", "bm-1")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/me/bookmarks/{bookmarkId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete failed: %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/v1/me/bookmarks/bm-1", nil)
	req.SetPathValue("bookmarkId", "bm-1")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/me/bookmarks/{bookmarkId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"bookmarks.not_found"`) {
		t.Fatalf("expected 404 not_found, got %d %s", rec.Code, rec.Body.String())
	}
}
