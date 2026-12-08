package wiki_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	"go.yaml.in/yaml/v3"
)

type captureSetup struct{ items []datastore.SchemaSpec }

func (c *captureSetup) AddSchema(s datastore.SchemaSpec) error {
	c.items = append(c.items, s)
	return nil
}

type captureSchemas struct{ specs []runtimecfg.SchemaSpec }

func (c *captureSchemas) AddSchema(s runtimecfg.SchemaSpec) error {
	c.specs = append(c.specs, s)
	return nil
}

type captureTargets struct{ items []content.TargetResolver }

func (c *captureTargets) AddTargetResolver(r content.TargetResolver) error {
	c.items = append(c.items, r)
	return nil
}

type captureEmbeds struct{ items []content.EmbedResolver }

func (c *captureEmbeds) AddEmbedResolver(r content.EmbedResolver) error {
	c.items = append(c.items, r)
	return nil
}

type captureSearch struct{ items []content.SearchSource }

func (c *captureSearch) AddSearchSource(s content.SearchSource) error {
	c.items = append(c.items, s)
	return nil
}

type captureTagSources struct{ items []content.TagContentSource }

func (c *captureTagSources) AddTagContentSource(s content.TagContentSource) error {
	c.items = append(c.items, s)
	return nil
}

type captureModeration struct{ items []content.ModerationTarget }

func (c *captureModeration) AddModerationTarget(m content.ModerationTarget) error {
	c.items = append(c.items, m)
	return nil
}

type captureEmbedMeta struct{ items []content.EmbedMetadataProvider }

func (c *captureEmbedMeta) AddEmbedMetadataProvider(p content.EmbedMetadataProvider) error {
	c.items = append(c.items, p)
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

type captureInspections struct{ items []maintenance.Inspection }

func (c *captureInspections) AddInspection(i maintenance.Inspection) error {
	c.items = append(c.items, i)
	return nil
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

func TestPassiveContributionsGlossaryPortExportCleanupAndInspections(t *testing.T) {
	ctx := t.Context()

	var setups captureSetup
	if err := wiki.RegisterSetup(wiki.SetupInputs{Schemas: &setups}); err != nil {
		t.Fatal(err)
	}
	if len(setups.items) != 1 || setups.items[0].ID != "wiki" {
		t.Fatalf("unexpected setup items: %+v", setups.items)
	}
	ds := datastoretest.NewStore(t, "domains.wiki", setups.items[0])

	var schemas captureSchemas
	if err := wiki.RegisterSchema(wiki.SchemaInputs{Schemas: &schemas}); err != nil {
		t.Fatal(err)
	}
	if len(schemas.specs) != 1 || schemas.specs[0].Namespace != "wiki" || len(schemas.specs[0].Fields) != 7 {
		t.Fatalf("unexpected runtimecfg schemas: %+v", schemas.specs)
	}

	out, err := wiki.BindStore(wiki.StoreInputs{
		Store: ds,
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 8, 2, 0, 0, 0, time.UTC).UnixMilli()
	entry, err := out.Store.CreateEntry(ctx, api.CreateEntryInput{
		Slug:             "vocaloid-glossary",
		Title:            "Vocaloid Glossary",
		Aliases:          []string{"voca", "ボカロ"},
		Summary:          "Singing voice synthesizer glossary.",
		BodyMarkdown:     "# Vocaloid\n\nSynthesizer terms.",
		BodyHTML:         "<h1 id=\"vocaloid\">Vocaloid</h1><p>Synthesizer terms.</p>",
		CoverKey:         "uploads/wiki-image/voca.webp",
		TagIDs:           []int64{42, 77},
		Category:         "music",
		CreatorAccountID: "creator-1",
		CreatorUID:       501,
		Now:              now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := out.Store.CreateProposal(ctx, api.CreateProposalInput{
		EntryID:              entry.EntryID,
		BaseRevision:         1,
		ProposerAccountID:    "creator-1",
		ProposerUID:          501,
		ProposedTitle:        "Vocaloid Glossary Expanded",
		ProposedBodyMarkdown: "# Vocaloid\n\nExpanded.",
		Now:                  now + 1000,
	}); err != nil {
		t.Fatal(err)
	}

	// Verify narrow cross-leaf port wiki.glossary@1.0.0.
	glossaryCards, err := out.Glossary.BatchGlossary(ctx, []string{"ボカロ", "vocaloid-glossary"})
	if err != nil || len(glossaryCards) != 2 || glossaryCards["ボカロ"].EntryID != entry.EntryID || glossaryCards["ボカロ"].CanonicalPath != "/wiki/vocaloid-glossary" {
		t.Fatalf("wiki.glossary@1.0.0 mismatch: %+v err=%v", glossaryCards, err)
	}

	// Verify all 6 passive contributions from domains.wiki.contributions.
	var (
		targets  captureTargets
		embeds   captureEmbeds
		searches captureSearch
		tagSrcs  captureTagSources
		mods     captureModeration
		metaSink captureEmbedMeta
	)
	if err := wiki.RegisterContributions(wiki.ContributionInputs{
		Store:             out.Store,
		Targets:           &targets,
		Embeds:            &embeds,
		SearchSources:     &searches,
		TagSources:        &tagSrcs,
		ModerationTargets: &mods,
		EmbedMetadata:     &metaSink,
	}); err != nil {
		t.Fatal(err)
	}

	resolvedTarget, found, err := targets.items[0].Resolve(ctx, "vocaloid-glossary", "viewer-1", "")
	if err != nil || !found || !resolvedTarget.Accessible || resolvedTarget.TargetType != "entry" || resolvedTarget.TargetID != entry.EntryID {
		t.Fatalf("comments.targets@1 failed: %+v found=%v err=%v", resolvedTarget, found, err)
	}

	embedCards, err := embeds.items[0].BatchResolve(ctx, "viewer-1", []string{entry.EntryID, "missing"})
	if err != nil || !embedCards[entry.EntryID].Available || embedCards["missing"].Available {
		t.Fatalf("content.embed-resolvers@1 failed: %+v err=%v", embedCards, err)
	}

	searchHits, err := searches.items[0].SearchLocal(ctx, content.SearchFallbackQuery{Keyword: "ボカロ", Limit: 10})
	if err != nil || len(searchHits) != 1 || searchHits[0].Kind != "entry" || searchHits[0].ID != entry.EntryID {
		t.Fatalf("search.sources@1 failed: %+v err=%v", searchHits, err)
	}

	tagItems, hasMore, err := tagSrcs.items[0].ListByTagIDs(ctx, content.TagContentQuery{TagIDs: []int64{42}, Limit: 10})
	if err != nil || hasMore || len(tagItems) != 1 || tagItems[0].ID != entry.EntryID {
		t.Fatalf("tags.content-sources@1 ListByTagIDs failed: %+v hasMore=%v err=%v", tagItems, hasMore, err)
	}
	tagCount, err := tagSrcs.items[0].CountByTags(ctx, []int64{42})
	if err != nil || tagCount != 1 {
		t.Fatalf("tags.content-sources@1 CountByTags = %d err=%v", tagCount, err)
	}

	meta, ok, err := metaSink.items[0].Resolve(ctx, "vocaloid-glossary")
	if err != nil || !ok || meta.CanonicalPath != "/wiki/vocaloid-glossary" || meta.Kind != "entry" {
		t.Fatalf("embed.metadata@1 failed: %+v ok=%v err=%v", meta, ok, err)
	}

	// Moderation target snapshot, remove, and restore.
	snap, ok, err := mods.items[0].Snapshot(ctx, entry.EntryID)
	if err != nil || !ok || snap.TargetType != "entry" || snap.Status != api.StatusPublished {
		t.Fatalf("moderation snapshot failed: %+v ok=%v err=%v", snap, ok, err)
	}
	if err := mods.items[0].Remove(ctx, entry.EntryID, "mod-1", "policy"); err != nil {
		t.Fatalf("moderation Remove: %v", err)
	}
	afterRemove, _, err := targets.items[0].Resolve(ctx, entry.EntryID, "viewer-1", "")
	if err != nil || afterRemove.Accessible {
		t.Fatalf("removed entry must not be accessible: %+v err=%v", afterRemove, err)
	}
	if err := mods.items[0].Restore(ctx, entry.EntryID, "mod-1", "appeal"); err != nil {
		t.Fatalf("moderation Restore: %v", err)
	}

	// Assets, Export, Cleanup, Index Inspections.
	var assetSink captureAssets
	if err := wiki.RegisterAssets(wiki.AssetInputs{Store: ds, Out: &assetSink}); err != nil {
		t.Fatal(err)
	}
	if len(assetSink.sources) != 1 || assetSink.sources[0].ID != "wiki" {
		t.Fatalf("unexpected asset sources: %+v", assetSink.sources)
	}

	var exportSink captureExports
	if err := wiki.RegisterExport(wiki.ExportInputs{Store: out.Store, Sources: &exportSink}); err != nil {
		t.Fatal(err)
	}
	exported, err := exportSink.sources[0].Export(ctx, "creator-1")
	if err != nil {
		t.Fatal(err)
	}
	var rawExport map[string]any
	if err := json.Unmarshal(exported, &rawExport); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"createdEntries", "proposals", "revisions"} {
		if _, exists := rawExport[key]; !exists {
			t.Fatalf("export missing key %q: %s", key, string(exported))
		}
	}

	var cleanupSink captureCleanups
	if err := wiki.RegisterCleanup(wiki.CleanupInputs{Store: out.Store, Hooks: &cleanupSink}); err != nil {
		t.Fatal(err)
	}
	if err := cleanupSink.hooks[0].AnonymizeAccount(ctx, "creator-1"); err != nil {
		t.Fatal(err)
	}
	propsAfter, _, err := out.Store.ListProposals(ctx, entry.EntryID, api.ProposalStatusPending, 1, 10)
	if err != nil || len(propsAfter) != 0 {
		t.Fatalf("cleanup should withdraw pending proposals, got %+v err=%v", propsAfter, err)
	}

	var inspSink captureInspections
	if err := wiki.RegisterIndexInspections(wiki.InspectionInputs{Store: ds, Out: &inspSink}); err != nil {
		t.Fatal(err)
	}
	if len(inspSink.items) != 1 || inspSink.items[0].ID != "wiki" || !inspSink.items[0].Valid() {
		t.Fatalf("unexpected index inspection: %+v", inspSink.items)
	}
	if _, err := inspSink.items[0].Inspect(context.Background()); err != nil {
		t.Fatalf("Index inspection run failed: %v", err)
	}
}

func TestManifestOpenAPIAndLocalesParity(t *testing.T) {
	var m spi.Manifest
	if err := manifestfile.Read(filepath.Join(".", "extension.json"), &m); err != nil {
		t.Fatal(err)
	}
	if m.ID != "domains.wiki" || len(m.Units) != 9 {
		t.Fatalf("unexpected manifest id=%q units=%d", m.ID, len(m.Units))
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
	if err := wiki.RegisterHTTP(wiki.RouteInputs{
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
			switch method {
			case "get":
				openAPIRoutes[http.MethodGet+" "+path] = true
			case "post":
				openAPIRoutes[http.MethodPost+" "+path] = true
			case "put":
				openAPIRoutes[http.MethodPut+" "+path] = true
			case "patch":
				openAPIRoutes[http.MethodPatch+" "+path] = true
			case "delete":
				openAPIRoutes[http.MethodDelete+" "+path] = true
			}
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

	keys, err := expression.ValidateCatalog("wiki", os.DirFS(filepath.Join(".", "internal", "locales")))
	if err != nil {
		t.Fatalf("locale catalog validation failed: %v", err)
	}
	if len(keys) != 32 {
		t.Fatalf("expected 32 locale keys, got %d", len(keys))
	}
}
