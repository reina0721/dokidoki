package articles_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/richtext"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	"go.yaml.in/yaml/v3"
)

type captureSetup struct{ items []datastore.SchemaSpec }

func (c *captureSetup) AddSchema(p datastore.SchemaSpec) error {
	c.items = append(c.items, p)
	return nil
}

type captureSpace struct{ providers []content.SpaceProvider }

func (c *captureSpace) AddSpaceProvider(p content.SpaceProvider) error {
	c.providers = append(c.providers, p)
	return nil
}

type captureEmbeds struct{ resolvers []content.EmbedResolver }

func (c *captureEmbeds) AddEmbedResolver(r content.EmbedResolver) error {
	c.resolvers = append(c.resolvers, r)
	return nil
}

type captureTagSources struct{ sources []content.TagContentSource }

func (c *captureTagSources) AddTagContentSource(s content.TagContentSource) error {
	c.sources = append(c.sources, s)
	return nil
}

type stubEntitlements struct {
	allow bool
}

func (s stubEntitlements) CheckWorkAccess(_ context.Context, _ entitlement.WorkAccessRequest) (entitlement.WorkAccessDecision, error) {
	if s.allow {
		return entitlement.WorkAccessDecision{Allowed: true, Reason: "ok", MatchedSource: "sponsorship"}, nil
	}
	return entitlement.WorkAccessDecision{Allowed: false, Reason: "sponsor_required"}, nil
}

func (stubEntitlements) GetPlaybackPolicy(_ context.Context, _, _, _ string) (entitlement.PlaybackPolicy, error) {
	return entitlement.PlaybackPolicy{}, nil
}

type captureTargets struct{ resolvers []content.TargetResolver }

func (c *captureTargets) AddTargetResolver(r content.TargetResolver) error {
	c.resolvers = append(c.resolvers, r)
	return nil
}

type captureAssets struct{ sources []media.Source }

func (c *captureAssets) AddSource(s media.Source) error { c.sources = append(c.sources, s); return nil }

type captureExports struct{ sources []content.ExportSource }

func (c *captureExports) AddExportSource(s content.ExportSource) error {
	c.sources = append(c.sources, s)
	return nil
}

type captureCleanups struct{ hooks []content.CleanupHook }

func (c *captureCleanups) AddCleanupHook(h content.CleanupHook) error {
	c.hooks = append(c.hooks, h)
	return nil
}

type captureFeedSources struct{ sources []content.FeedSource }

func (c *captureFeedSources) AddFeedSource(s content.FeedSource) error {
	c.sources = append(c.sources, s)
	return nil
}

type stubArticleFeedStore struct {
	api.Store
	rows []api.Article
}

func (s stubArticleFeedStore) ListFeedArticles(context.Context, api.FeedListQuery) ([]api.Article, bool, error) {
	return s.rows, false, nil
}

type captureRoutes map[string]transport.Route

func (c captureRoutes) AddRoute(r transport.Route) error { c[r.ID] = r; return nil }

type noopGuard struct{}

func (noopGuard) Optional(fn func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, nil) }
}
func (noopGuard) RequireSession(fn func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, access.Principal{}) }
}
func (noopGuard) RequireActiveSession(fn func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, access.Principal{}) }
}
func (noopGuard) RequirePermission(_ string, fn func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, access.Principal{}) }
}
func (noopGuard) CheckCompliance(_ http.ResponseWriter, _ *http.Request, _ *access.Principal, _ string, _ bool) (access.ComplianceDecision, bool) {
	return access.ComplianceDecision{Allowed: true}, true
}

type stubFollowing struct{ allowed bool }

func (f stubFollowing) IsFollowing(context.Context, string, string) (bool, error) {
	return f.allowed, nil
}

func TestPassiveContributionsAndCommentParagraphExists(t *testing.T) {
	ctx := t.Context()

	var setups captureSetup
	if err := articles.RegisterSetup(articles.SetupInputs{Schemas: &setups}); err != nil {
		t.Fatal(err)
	}
	if len(setups.items) != 1 || setups.items[0].ID != "articles" {
		t.Fatalf("unexpected setup items: %+v", setups.items)
	}
	ds := datastoretest.NewStore(t, "domains.articles", setups.items[0])

	st, err := articles.BindStore(articles.StoreInputs{
		Store: ds,
	})
	if err != nil {
		t.Fatal(err)
	}

	proc := richtext.New()
	parsed, err := proc.Process(richtext.Input{
		Format:   api.FormatMarkdown,
		Markdown: "# Anchor Guide\n\nParagraph alpha for annotation.\n\nParagraph beta for annotation.",
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC).UnixMilli()
	art, err := st.CreateArticle(ctx, api.CreateArticleInput{
		AuthorAccountID:    "author-1",
		AuthorUID:          100,
		Title:              "Anchor Guide",
		Summary:            "Annotations test",
		Cover:              "cover-key-1",
		Format:             parsed.Format,
		Markdown:           parsed.Markdown,
		SanitizedHTML:      parsed.SanitizedHTML,
		WordCount:          parsed.WordCount,
		ReadingTimeSeconds: parsed.ReadingTimeSeconds,
		TOC:                parsed.TOC,
		Paragraphs:         parsed.Paragraphs,
		EmbeddedRefs:       parsed.EmbeddedRefs,
		TagIDs:             []int64{101, 202},
		Visibility:         api.VisibilityPublic,
		Status:             api.StatusPublished,
		AgeRating:          access.RatingAll,
		CommentPolicy:      api.CommentPolicy{Mode: api.CommentPolicyFollowersMinDays, MinFollowDays: 7},
		Now:                now,
	})
	if err != nil {
		t.Fatal(err)
	}
	gatedArt, err := st.CreateArticle(ctx, api.CreateArticleInput{
		AuthorAccountID:    "author-1",
		AuthorUID:          100,
		Title:              "Sponsor Chapter",
		Summary:            "Sponsor gated",
		Format:             parsed.Format,
		Markdown:           parsed.Markdown,
		SanitizedHTML:      parsed.SanitizedHTML,
		WordCount:          parsed.WordCount,
		ReadingTimeSeconds: parsed.ReadingTimeSeconds,
		TOC:                parsed.TOC,
		Paragraphs:         parsed.Paragraphs,
		TagIDs:             []int64{101},
		Visibility:         api.VisibilitySponsorsOnly,
		RequiredTierID:     "tier-gold",
		Status:             api.StatusPublished,
		AgeRating:          access.RatingAll,
		CommentPolicy:      api.CommentPolicy{Mode: api.CommentPolicyOpen},
		Now:                now + 1000,
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1. space.works@1 + content.embed-resolvers@1 + tags.content-sources@1
	var sp captureSpace
	var emb captureEmbeds
	var tagSrc captureTagSources
	if err := articles.RegisterSpace(articles.SpaceInputs{
		Store:        st,
		Following:    stubFollowing{allowed: true},
		Entitlements: stubEntitlements{allow: false},
		Space:        &sp,
		Embeds:       &emb,
		TagSources:   &tagSrc,
	}); err != nil {
		t.Fatal(err)
	}
	if len(sp.providers) != 1 || sp.providers[0].Kind != "article" {
		t.Fatalf("unexpected space providers: %+v", sp.providers)
	}
	if len(tagSrc.sources) != 1 || tagSrc.sources[0].Kind != "article" {
		t.Fatalf("unexpected tag content sources: %+v", tagSrc.sources)
	}
	taggedItems, taggedMore, err := tagSrc.sources[0].ListByTagIDs(ctx, content.TagContentQuery{
		TagIDs: []int64{101},
		Limit:  10,
	})
	if err != nil || taggedMore || len(taggedItems) != 1 || taggedItems[0].ID != art.ArticleID || taggedItems[0].Kind != "article" {
		t.Fatalf("ListByTagIDs should return only public published article: items=%+v hasMore=%v err=%v", taggedItems, taggedMore, err)
	}
	taggedCount, err := tagSrc.sources[0].CountByTags(ctx, []int64{101})
	if err != nil || taggedCount != 1 {
		t.Fatalf("CountByTags: %d err=%v", taggedCount, err)
	}
	works, hasMore, err := sp.providers[0].ListWorks(ctx, content.SpaceQuery{
		AuthorAccountID: "author-1",
		ViewerAccountID: "viewer-2",
		Sort:            "latest",
		Limit:           10,
	})
	if err != nil || hasMore || len(works) != 1 || works[0].ID != art.ArticleID {
		t.Fatalf("ListWorks: works=%+v hasMore=%v err=%v", works, hasMore, err)
	}
	cnt, err := sp.providers[0].CountWorks(ctx, content.SpaceQuery{AuthorAccountID: "author-1", ViewerAccountID: "viewer-2"})
	if err != nil || cnt != 1 {
		t.Fatalf("CountWorks: %d err=%v", cnt, err)
	}
	cards, err := emb.resolvers[0].BatchResolve(ctx, "viewer-2", []string{art.ArticleID, gatedArt.ArticleID, "missing-id"})
	if err != nil || !cards[art.ArticleID].Available || cards[gatedArt.ArticleID].Available || cards["missing-id"].Available {
		t.Fatalf("BatchResolve: %+v err=%v", cards, err)
	}

	// 2. comments.targets@1 with ParagraphExists validation & entitlement gating
	var targets captureTargets
	if err := articles.RegisterCommentTarget(articles.CommentTargetInputs{
		Store:        st,
		Entitlements: stubEntitlements{allow: false},
		Targets:      &targets,
	}); err != nil {
		t.Fatal(err)
	}
	if len(targets.resolvers) != 1 || targets.resolvers[0].TargetType != "article" {
		t.Fatalf("unexpected target resolvers: %+v", targets.resolvers)
	}
	gatedResolved, gatedFound, err := targets.resolvers[0].Resolve(ctx, gatedArt.ArticleID, "viewer-2", "")
	if err != nil || !gatedFound || gatedResolved.Accessible {
		t.Fatalf("expected gated article comment target denied when unentitled: %+v found=%v err=%v", gatedResolved, gatedFound, err)
	}
	resolved, found, err := targets.resolvers[0].Resolve(ctx, art.ArticleID, "viewer-2", "")
	if err != nil || !found || !resolved.Accessible || resolved.Policy.Mode != api.CommentPolicyFollowersMinDays || resolved.Policy.MinFollowDays != 7 {
		t.Fatalf("Resolve target: %+v found=%v err=%v", resolved, found, err)
	}
	if resolved.ParagraphExists == nil {
		t.Fatal("expected ResolvedTarget.ParagraphExists to be populated")
	}
	if !resolved.ParagraphExists(art.Paragraphs[0].Hash) || !resolved.ParagraphExists(art.Paragraphs[1].Hash) {
		t.Fatalf("expected valid paragraph hashes to exist: %+v", art.Paragraphs)
	}
	if resolved.ParagraphExists("0000000000000000") {
		t.Fatal("expected bogus paragraph hash to return false")
	}

	// 3. assets.uses@1, dataexport.sources@1 ("articles-export.json"), accounts.cleanup@1
	var assetSink captureAssets
	if err := articles.RegisterAssets(articles.AssetInputs{Store: ds, Out: &assetSink}); err != nil {
		t.Fatal(err)
	}
	if len(assetSink.sources) != 1 || assetSink.sources[0].ID != "articles" {
		t.Fatalf("unexpected asset sources: %+v", assetSink.sources)
	}

	var exportSink captureExports
	if err := articles.RegisterExport(articles.ExportInputs{Store: st, Sources: &exportSink}); err != nil {
		t.Fatal(err)
	}
	if len(exportSink.sources) != 1 || exportSink.sources[0].ID != "articles" || exportSink.sources[0].Filename != "articles-export.json" {
		t.Fatalf("unexpected export source: %+v", exportSink.sources)
	}
	exportedBytes, err := exportSink.sources[0].Export(ctx, "author-1")
	if err != nil {
		t.Fatal(err)
	}
	var rawExport map[string]any
	if err := json.Unmarshal(exportedBytes, &rawExport); err != nil {
		t.Fatalf("unmarshal export map: %v", err)
	}
	for _, key := range []string{"articles", "anthologies", "anthologySubscriptions", "errata"} {
		if _, ok := rawExport[key]; !ok {
			t.Fatalf("expected camelCase key %q in export payload: %s", key, string(exportedBytes))
		}
	}
	rawArticles, ok := rawExport["articles"].([]any)
	if !ok || len(rawArticles) != 2 {
		t.Fatalf("unexpected exported articles: %s", string(exportedBytes))
	}
	var targetArt map[string]any
	for _, entry := range rawArticles {
		if m, ok := entry.(map[string]any); ok && m["articleId"] == art.ArticleID {
			targetArt = m
			break
		}
	}
	if targetArt == nil {
		t.Fatalf("expected camelCase articleId=%q in export payload: %s", art.ArticleID, string(exportedBytes))
	}
	cpMap, ok := targetArt["commentPolicy"].(map[string]any)
	if !ok || cpMap["mode"] != api.CommentPolicyFollowersMinDays || cpMap["minFollowDays"] != float64(7) {
		t.Fatalf("expected camelCase commentPolicy in export payload: %s", string(exportedBytes))
	}
	var exportedBundle api.ExportBundle
	if err := json.Unmarshal(exportedBytes, &exportedBundle); err != nil || len(exportedBundle.Articles) != 2 {
		t.Fatalf("unexpected export payload: %s err=%v", string(exportedBytes), err)
	}

	var cleanupSink captureCleanups
	if err := articles.RegisterCleanup(articles.CleanupInputs{Store: st, Hooks: &cleanupSink}); err != nil {
		t.Fatal(err)
	}
	if len(cleanupSink.hooks) != 1 || cleanupSink.hooks[0].ID != "articles" {
		t.Fatalf("unexpected cleanup hooks: %+v", cleanupSink.hooks)
	}
	if err := cleanupSink.hooks[0].AnonymizeAccount(ctx, "author-1"); err != nil {
		t.Fatal(err)
	}
}

func TestManifestRoutesAndOpenAPIParity(t *testing.T) {
	var m spi.Manifest
	if err := manifestfile.Read(filepath.Join(".", "extension.json"), &m); err != nil {
		t.Fatal(err)
	}
	var manifestRoutes []string
	for _, u := range m.Units {
		for _, c := range u.Contributes {
			if c.Slot == "transport.http.routes" {
				manifestRoutes = append(manifestRoutes, c.IDs...)
			}
		}
	}

	registered := captureRoutes{}
	if err := articles.RegisterHTTP(articles.RouteInputs{
		Routes: registered,
		Guard:  noopGuard{},
	}); err != nil {
		t.Fatal(err)
	}
	if len(manifestRoutes) != len(registered) {
		t.Fatalf("route count mismatch: manifest=%d registered=%d", len(manifestRoutes), len(registered))
	}
	for _, id := range manifestRoutes {
		if _, ok := registered[id]; !ok {
			t.Errorf("manifest route %q missing from RegisterHTTP", id)
		}
	}

	rawOpenAPI, err := os.ReadFile(filepath.Join(".", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(rawOpenAPI, &doc); err != nil {
		t.Fatal(err)
	}
	openAPIRoutes := map[string]bool{}
	for path, methods := range doc.Paths {
		for method := range methods {
			var upper string
			switch method {
			case "get":
				upper = http.MethodGet
			case "post":
				upper = http.MethodPost
			case "put":
				upper = http.MethodPut
			case "patch":
				upper = http.MethodPatch
			case "delete":
				upper = http.MethodDelete
			default:
				continue
			}
			openAPIRoutes[upper+" "+path] = true
		}
	}
	if len(openAPIRoutes) != len(registered) {
		t.Fatalf("OpenAPI parity mismatch: openapi=%d registered=%d", len(openAPIRoutes), len(registered))
	}
	for id := range registered {
		if !openAPIRoutes[id] {
			t.Errorf("registered route %q missing from openapi.yaml", id)
		}
	}

	var feedSink captureFeedSources
	if err := articles.RegisterFeedSource(articles.FeedSourceInputs{
		Store: stubArticleFeedStore{rows: []api.Article{{
			ArticleID: "art-feed-1", AuthorAccountID: "author-1", AuthorUID: 100, Title: "Deep Dive", Summary: "Intro", Tags: []string{"go"}, CreatedAt: 7000,
		}}},
		Sources: &feedSink,
	}); err != nil {
		t.Fatalf("RegisterFeedSource: %v", err)
	}
	if len(feedSink.sources) != 1 || feedSink.sources[0].Kind != "article" {
		t.Fatalf("unexpected article feed sources: %+v", feedSink.sources)
	}
	items, hasMore, err := feedSink.sources[0].ListFeed(context.Background(), content.FeedQuery{AuthorAccountIDs: []string{"author-1"}, Limit: 10})
	if err != nil || hasMore || len(items) != 1 || items[0].Kind != "article" || items[0].ID != "art-feed-1" {
		t.Fatalf("unexpected article feed items: %+v hasMore=%v err=%v", items, hasMore, err)
	}
}
