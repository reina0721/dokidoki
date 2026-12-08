package tags

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	"go.yaml.in/yaml/v3"
)

type routeCollector struct {
	ids []string
}

func (r *routeCollector) AddRoute(rt transport.Route) error {
	r.ids = append(r.ids, rt.ID)
	return nil
}

type noopGuard struct{}

func (noopGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, nil) }
}
func (noopGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, access.Principal{}) }
}
func (noopGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, access.Principal{}) }
}
func (noopGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, access.Principal{}) }
}
func (noopGuard) CheckCompliance(_ http.ResponseWriter, _ *http.Request, _ *access.Principal, _ string, _ bool) (access.ComplianceDecision, bool) {
	return access.ComplianceDecision{Allowed: true}, true
}

type schemaSink struct{ specs []runtimecfg.SchemaSpec }

func (s *schemaSink) AddSchema(spec runtimecfg.SchemaSpec) error {
	s.specs = append(s.specs, spec)
	return nil
}

type syndicationSink struct{ items []content.SyndicationSource }

func (s *syndicationSink) AddSyndicationSource(src content.SyndicationSource) error {
	s.items = append(s.items, src)
	return nil
}

type searchSink struct{ items []content.SearchSource }

func (s *searchSink) AddSearchSource(src content.SearchSource) error {
	s.items = append(s.items, src)
	return nil
}

type embedSink struct{ items []content.EmbedMetadataProvider }

func (s *embedSink) AddEmbedMetadataProvider(p content.EmbedMetadataProvider) error {
	s.items = append(s.items, p)
	return nil
}

type exportSink struct{ items []content.ExportSource }

func (s *exportSink) AddExportSource(src content.ExportSource) error {
	s.items = append(s.items, src)
	return nil
}

type cleanupSink struct{ items []content.CleanupHook }

func (s *cleanupSink) AddCleanupHook(h content.CleanupHook) error {
	s.items = append(s.items, h)
	return nil
}

type stubRepo struct {
	api.Repository
	tags     map[int64]api.Tag
	subs     []api.SubscribedTag
	cleaned  []string
	expanded []int64
}

func (r *stubRepo) GetByID(_ context.Context, id int64, _ []string) (api.Tag, error) {
	t, ok := r.tags[id]
	if !ok {
		return api.Tag{}, api.ErrNotFound
	}
	return t, nil
}
func (r *stubRepo) CanonicalizeIDs(_ context.Context, ids []int64) ([]int64, error) {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if t, ok := r.tags[id]; ok && t.MergedIntoTagID > 0 {
			out = append(out, t.MergedIntoTagID)
		} else {
			out = append(out, id)
		}
	}
	return out, nil
}
func (r *stubRepo) ExpandQueryIDs(_ context.Context, ids []int64, _ bool) ([]int64, error) {
	if len(r.expanded) > 0 {
		return r.expanded, nil
	}
	return ids, nil
}
func (r *stubRepo) SearchLocalTags(_ context.Context, _ content.SearchFallbackQuery) ([]content.SearchItem, error) {
	return []content.SearchItem{{Kind: "tag", ID: "10", Title: "Anime"}}, nil
}
func (r *stubRepo) ExportSubscribedTags(_ context.Context, _ string) ([]api.SubscribedTag, error) {
	return r.subs, nil
}
func (r *stubRepo) CleanupAccountSubscriptions(_ context.Context, accountID string) error {
	r.cleaned = append(r.cleaned, accountID)
	return nil
}

func TestManifestDAGParityAndLocales(t *testing.T) {
	var m spi.Manifest
	if err := manifestfile.Read("extension.json", &m); err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	if m.ID != "domains.tags" {
		t.Fatalf("manifest id = %q, want domains.tags", m.ID)
	}

	units := map[string]spi.Declaration{}
	for _, u := range m.Units {
		units[u.ID] = u
	}
	wantUnits := []string{
		"domains.tags.setup",
		"domains.tags.schema",
		"domains.tags.repository",
		"domains.tags.syndication",
		"domains.tags.http",
		"domains.tags.search-source",
		"domains.tags.embed-metadata",
		"domains.tags.export",
		"domains.tags.cleanup",
		"domains.tags.index-inspections",
	}
	for _, id := range wantUnits {
		if _, ok := units[id]; !ok {
			t.Fatalf("missing expected unit %q in extension.json", id)
		}
	}

	// DAG safety check: domains.tags.repository MUST NOT accept tags.content-sources or depend on sibling domains.
	repoUnit := units["domains.tags.repository"]
	if len(repoUnit.Accepts) != 0 {
		t.Fatalf("domains.tags.repository must not accept any slots, got %+v", repoUnit.Accepts)
	}
	for _, req := range repoUnit.Requires {
		if req.Name == "space.work-lookup" || req.Name == "blocking.content-policy" || strings.HasPrefix(req.Name, "videos.") {
			t.Fatalf("domains.tags.repository has forbidden sibling dependency %q", req.Name)
		}
	}
	hasResolve := false
	for _, prov := range repoUnit.Provides {
		if prov.Name == "tags.resolve" {
			hasResolve = true
		}
	}
	if !hasResolve {
		t.Fatal("domains.tags.repository must provide tags.resolve@1.0.0")
	}

	// Verify 1:1 route parity between extension.json, RegisterStoreHTTP, and openapi.yaml.
	rc := &routeCollector{}
	if err := RegisterStoreHTTP(RouteInputs{Routes: rc, Guard: noopGuard{}}); err != nil {
		t.Fatalf("RegisterStoreHTTP: %v", err)
	}
	var manifestRoutes []string
	for _, c := range units["domains.tags.http"].Contributes {
		if c.Slot == "transport.http.routes" {
			manifestRoutes = append(manifestRoutes, c.IDs...)
		}
	}
	slices.Sort(rc.ids)
	slices.Sort(manifestRoutes)
	if !slices.Equal(rc.ids, manifestRoutes) {
		t.Fatalf("route mismatch:\nregistered=%v\nmanifest=%v", rc.ids, manifestRoutes)
	}

	rawSpec, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatalf("read openapi.yaml: %v", err)
	}
	var spec struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(rawSpec, &spec); err != nil {
		t.Fatalf("parse openapi.yaml: %v", err)
	}
	var openapiRoutes []string
	for path, ops := range spec.Paths {
		for method := range ops {
			openapiRoutes = append(openapiRoutes, strings.ToUpper(method)+" "+path)
		}
	}
	slices.Sort(openapiRoutes)
	if !slices.Equal(openapiRoutes, manifestRoutes) {
		t.Fatalf("openapi route mismatch:\nopenapi=%v\nmanifest=%v", openapiRoutes, manifestRoutes)
	}

	// Verify 5 locale catalogs have full parity.
	if _, err := expression.ValidateCatalog("tags", os.DirFS(filepath.Join("internal", "locales"))); err != nil {
		t.Fatalf("locale catalog validation failed: %v", err)
	}
}

func TestContributionsSyndicationSearchEmbedExportCleanupAndSchema(t *testing.T) {
	// 1. Schema
	ss := &schemaSink{}
	if err := RegisterSchema(SchemaInputs{Schemas: ss}); err != nil {
		t.Fatal(err)
	}
	if len(ss.specs) != 1 || ss.specs[0].Namespace != "tags" || len(ss.specs[0].Fields) != 6 {
		t.Fatalf("unexpected runtimecfg schema: %+v", ss.specs)
	}

	// 2. Syndication with passive tags.content-sources@1 + canonical synonym redirect
	repo := &stubRepo{
		tags: map[int64]api.Tag{
			10: {TagID: 10, DefaultLocale: "en", DisplayName: "Anime", WikiSummary: map[string]string{"en": "All anime works"}, CoverKey: "cover-10", CreatedAt: 1000},
			11: {TagID: 11, DefaultLocale: "en", DisplayName: "Cartoon", MergedIntoTagID: 10},
		},
		expanded: []int64{10, 11},
		subs:     []api.SubscribedTag{{Tag: api.Tag{TagID: 10, DefaultLocale: "en", DisplayName: "Anime"}, SubscribedAt: 2000}},
	}
	cs := NewContentSources()
	if err := cs.AddTagContentSource(content.TagContentSource{
		Kind: "video",
		ListByTagIDs: func(_ context.Context, q content.TagContentQuery) ([]content.TagWorkItem, bool, error) {
			if !slices.Contains(q.TagIDs, 10) || !slices.Contains(q.TagIDs, 11) {
				t.Fatalf("expected synonym-expanded tag IDs, got %v", q.TagIDs)
			}
			return []content.TagWorkItem{{Kind: "video", ID: "v-1", ShortCode: "dk1", Title: "Video One", PublishedAt: 5000}}, false, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := cs.AddTagContentSource(content.TagContentSource{
		Kind: "article",
		ListByTagIDs: func(_ context.Context, _ content.TagContentQuery) ([]content.TagWorkItem, bool, error) {
			return []content.TagWorkItem{{Kind: "article", ID: "a-1", Title: "Article Two", PublishedAt: 6000}}, false, nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	synOut := &syndicationSink{}
	out, err := BindSyndication(SyndicationInputs{Repository: repo, ContentSources: cs, Syndication: synOut})
	if err != nil {
		t.Fatal(err)
	}
	if out.Registry == nil || len(out.Registry.ListSources()) != 2 {
		t.Fatalf("expected 2 sealed content sources")
	}
	if len(synOut.items) != 1 || synOut.items[0].Scope != "tag" {
		t.Fatalf("unexpected syndication sink: %+v", synOut.items)
	}
	// Querying merged synonym tag 11 redirects to canonical tag 10 and returns article(6000) then video(5000)
	meta, items, found, err := synOut.items[0].Fetch(t.Context(), "11", 10)
	if err != nil || !found {
		t.Fatalf("syndication Fetch: found=%v err=%v", found, err)
	}
	if meta.Title != "Anime" || meta.LinkPath != "/tags/10" {
		t.Fatalf("unexpected syndication meta: %+v", meta)
	}
	if len(items) != 2 || items[0].ID != "article:a-1" || items[1].ID != "video:v-1" || items[1].LinkPath != "/videos/dk1" {
		t.Fatalf("unexpected syndication items: %+v", items)
	}

	// 3. Search source
	srch := &searchSink{}
	if err := RegisterSearchSource(SearchSourceInputs{Repository: repo, Sources: srch}); err != nil {
		t.Fatal(err)
	}
	if len(srch.items) != 1 || srch.items[0].Kind != "tag" {
		t.Fatalf("unexpected search source: %+v", srch.items)
	}

	// 4. Embed metadata (resolves merged tag 11 -> canonical /tags/10)
	emb := &embedSink{}
	if err := RegisterEmbedMetadata(EmbedMetadataInputs{Repository: repo, Metadata: emb}); err != nil {
		t.Fatal(err)
	}
	em, found, err := emb.items[0].Resolve(t.Context(), "11")
	if err != nil || !found || em.CanonicalPath != "/tags/10" || em.Title != "Anime" {
		t.Fatalf("unexpected embed metadata: %+v found=%v err=%v", em, found, err)
	}

	// 5. Data export & cleanup
	exp := &exportSink{}
	if err := RegisterExport(ExportInputs{Repository: repo, Sources: exp}); err != nil {
		t.Fatal(err)
	}
	raw, err := exp.items[0].Export(t.Context(), "acct-1")
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if _, ok := payload["subscribedTags"]; !ok {
		t.Fatalf("missing subscribedTags in export payload: %s", string(raw))
	}

	cln := &cleanupSink{}
	if err := RegisterCleanup(CleanupInputs{Repository: repo, Hooks: cln}); err != nil {
		t.Fatal(err)
	}
	if err := cln.items[0].AnonymizeAccount(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(repo.cleaned, []string{"acct-1"}) {
		t.Fatalf("cleanup not invoked: %v", repo.cleaned)
	}
}
