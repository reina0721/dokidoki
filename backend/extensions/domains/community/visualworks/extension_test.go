package visualworks

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/api"
	"go.yaml.in/yaml/v3"
)

type stubStore struct {
	works      map[string]api.VisualWork
	anonymized []string
	removed    []string
	restored   []string
}

func (s *stubStore) CreateWork(context.Context, api.CreateWorkInput) (api.VisualWork, error) {
	return api.VisualWork{}, nil
}
func (s *stubStore) GetWork(_ context.Context, id string) (api.VisualWork, error) {
	w, ok := s.works[id]
	if !ok {
		return api.VisualWork{}, api.ErrNotFound
	}
	return w, nil
}
func (s *stubStore) BatchGetWorks(_ context.Context, ids []string) (map[string]api.VisualWork, error) {
	out := map[string]api.VisualWork{}
	for _, id := range ids {
		if w, ok := s.works[id]; ok {
			out[id] = w
		}
	}
	return out, nil
}
func (s *stubStore) UpdateWork(context.Context, api.UpdateWorkInput) (api.VisualWork, error) {
	return api.VisualWork{}, nil
}
func (s *stubStore) DeleteWork(context.Context, string, string, bool, int64) error { return nil }
func (s *stubStore) SyncPagesMetadata(context.Context, string, []api.WorkPage, []string, string, int64) error {
	return nil
}
func (s *stubStore) ListPublicWorks(context.Context, api.PublicListQuery) ([]api.VisualWork, int64, error) {
	return nil, 0, nil
}
func (s *stubStore) ListAuthorWorks(context.Context, api.AuthorListQuery) ([]api.VisualWork, int64, error) {
	return nil, 0, nil
}
func (s *stubStore) ListAdminWorks(context.Context, api.AdminListQuery) ([]api.VisualWork, int64, error) {
	return nil, 0, nil
}
func (s *stubStore) ApproveWork(context.Context, api.ApproveInput) (api.VisualWork, error) {
	return api.VisualWork{}, nil
}
func (s *stubStore) RejectWork(context.Context, api.RejectInput) (api.VisualWork, error) {
	return api.VisualWork{}, nil
}
func (s *stubStore) ModerationRemoveWork(_ context.Context, id, _ string, _ int64) error {
	s.removed = append(s.removed, id)
	return nil
}
func (s *stubStore) ModerationRestoreWork(_ context.Context, id string, _ int64) error {
	s.restored = append(s.restored, id)
	return nil
}
func (s *stubStore) CreateSeries(context.Context, api.CreateSeriesInput) (api.MangaSeries, error) {
	return api.MangaSeries{}, nil
}
func (s *stubStore) GetSeries(context.Context, string) (api.MangaSeries, error) {
	return api.MangaSeries{}, api.ErrSeriesNotFound
}
func (s *stubStore) ListSeries(context.Context, api.ListSeriesQuery) ([]api.MangaSeries, int64, error) {
	return nil, 0, nil
}
func (s *stubStore) UpdateSeries(context.Context, api.UpdateSeriesInput) (api.MangaSeries, error) {
	return api.MangaSeries{}, nil
}
func (s *stubStore) DeleteSeries(context.Context, string, string, int64) error { return nil }
func (s *stubStore) ListSeriesChapters(context.Context, string, bool, bool) ([]api.ChapterRef, error) {
	return nil, nil
}
func (s *stubStore) GetChapterNavigation(context.Context, string, bool) (api.NavigationResult, error) {
	return api.NavigationResult{}, nil
}
func (s *stubStore) ListSpaceWorks(context.Context, api.SpaceListQuery) ([]api.VisualWork, bool, error) {
	return nil, false, nil
}
func (s *stubStore) CountSpaceWorks(context.Context, api.SpaceListQuery) (int64, error) { return 0, nil }
func (s *stubStore) ListFeedWorks(context.Context, content.FeedQuery) ([]api.VisualWork, bool, error) {
	var out []api.VisualWork
	for _, w := range s.works {
		if w.Status == api.StatusPublished {
			out = append(out, w)
		}
	}
	return out, false, nil
}
func (s *stubStore) SearchLocalWorks(context.Context, content.SearchFallbackQuery) ([]api.VisualWork, error) {
	var out []api.VisualWork
	for _, w := range s.works {
		if w.Status == api.StatusPublished && w.Visibility == api.VisibilityPublic {
			out = append(out, w)
		}
	}
	return out, nil
}
func (s *stubStore) ListWorksByTagIDs(_ context.Context, q content.TagContentQuery) ([]api.VisualWork, bool, error) {
	var out []api.VisualWork
	for _, w := range s.works {
		if w.Status != api.StatusPublished || w.Visibility != api.VisibilityPublic {
			continue
		}
		for _, tid := range w.TagIDs {
			if slices.Contains(q.TagIDs, tid) {
				out = append(out, w)
				break
			}
		}
	}
	return out, false, nil
}
func (s *stubStore) CountWorksByTagIDs(ctx context.Context, tagIDs []int64) (int64, error) {
	rows, _, err := s.ListWorksByTagIDs(ctx, content.TagContentQuery{TagIDs: tagIDs})
	return int64(len(rows)), err
}
func (s *stubStore) ExportAccountData(context.Context, string) (api.ExportBundle, error) {
	return api.ExportBundle{}, nil
}
func (s *stubStore) CleanupAccountData(_ context.Context, accountID string) error {
	s.anonymized = append(s.anonymized, accountID)
	return nil
}

type captureSetupSink struct{ schema datastore.SchemaSpec }

func (c *captureSetupSink) AddSchema(s datastore.SchemaSpec) error { c.schema = s; return nil }

type captureSchemaSink struct{ schema runtimecfg.SchemaSpec }

func (c *captureSchemaSink) AddSchema(s runtimecfg.SchemaSpec) error { c.schema = s; return nil }

type captureTargetSink struct{ res content.TargetResolver }

func (c *captureTargetSink) AddTargetResolver(r content.TargetResolver) error { c.res = r; return nil }

type captureSpaceSink struct{ prov content.SpaceProvider }

func (c *captureSpaceSink) AddSpaceProvider(p content.SpaceProvider) error { c.prov = p; return nil }

type captureEmbedSink struct{ res content.EmbedResolver }

func (c *captureEmbedSink) AddEmbedResolver(r content.EmbedResolver) error { c.res = r; return nil }

type captureFeedSink struct{ src content.FeedSource }

func (c *captureFeedSink) AddFeedSource(s content.FeedSource) error { c.src = s; return nil }

type captureSearchSink struct{ src content.SearchSource }

func (c *captureSearchSink) AddSearchSource(s content.SearchSource) error { c.src = s; return nil }

type captureTagSink struct{ src content.TagContentSource }

func (c *captureTagSink) AddTagContentSource(s content.TagContentSource) error { c.src = s; return nil }

type captureModSink struct{ target content.ModerationTarget }

func (c *captureModSink) AddModerationTarget(m content.ModerationTarget) error { c.target = m; return nil }

type captureEmbedMetaSink struct{ prov content.EmbedMetadataProvider }

func (c *captureEmbedMetaSink) AddEmbedMetadataProvider(p content.EmbedMetadataProvider) error {
	c.prov = p
	return nil
}

type captureAssetSink struct{ src media.Source }

func (c *captureAssetSink) AddSource(s media.Source) error { c.src = s; return nil }

type captureExportSink struct{ src content.ExportSource }

func (c *captureExportSink) AddExportSource(s content.ExportSource) error { c.src = s; return nil }

type captureCleanupSink struct{ hook content.CleanupHook }

func (c *captureCleanupSink) AddCleanupHook(h content.CleanupHook) error { c.hook = h; return nil }

type captureInspectSink struct{ insp maintenance.Inspection }

func (c *captureInspectSink) AddInspection(i maintenance.Inspection) error { c.insp = i; return nil }

func TestAllUnitsAndPassiveContributions(t *testing.T) {
	st := &stubStore{
		works: map[string]api.VisualWork{
			"w-pub": {
				WorkID:          "w-pub",
				AuthorAccountID: "author-1",
				AuthorUID:       1001,
				Kind:            api.KindIllustration,
				Title:           "Sunset Sky",
				Description:     "Painted in digital oil",
				CoverKey:        "ill-cover.png",
				Pages:           []api.WorkPage{{AssetKey: "ill-cover.png", Width: 2400, Height: 1600}},
				TagIDs:          []int64{42},
				Visibility:      api.VisibilityPublic,
				Status:          api.StatusPublished,
				CommentPolicy:   api.CommentPolicy{Mode: api.CommentPolicyOpen},
			},
			"w-priv": {
				WorkID:          "w-priv",
				AuthorAccountID: "author-1",
				AuthorUID:       1001,
				Kind:            api.KindPhoto,
				Title:           "Private Shoot",
				Visibility:      api.VisibilityPrivate,
				Status:          api.StatusPublished,
			},
		},
	}

	// Setup & RuntimeCfg schema (10 fields)
	setupSink := &captureSetupSink{}
	if err := RegisterSetup(SetupInputs{Schemas: setupSink}); err != nil || setupSink.schema.ID != "visualworks" {
		t.Fatalf("unexpected setup: %+v err=%v", setupSink.schema, err)
	}
	schemaSink := &captureSchemaSink{}
	if err := RegisterSchema(SchemaInputs{Schemas: schemaSink}); err != nil || schemaSink.schema.Namespace != "visualworks" || len(schemaSink.schema.Fields) != 10 {
		t.Fatalf("expected runtimecfg schema with 10 fields, got %+v err=%v", schemaSink.schema, err)
	}

	// All 8 passive contributions in domains.visualworks.contributions
	commentSink := &captureTargetSink{}
	spaceSink := &captureSpaceSink{}
	embedSink := &captureEmbedSink{}
	feedSink := &captureFeedSink{}
	searchSink := &captureSearchSink{}
	tagSink := &captureTagSink{}
	modSink := &captureModSink{}
	metaSink := &captureEmbedMetaSink{}
	if err := RegisterContributions(ContributionsInputs{
		Store:             st,
		CommentTargets:    commentSink,
		SpaceWorks:        spaceSink,
		EmbedResolvers:    embedSink,
		FeedSources:       feedSink,
		SearchSources:     searchSink,
		TagSources:        tagSink,
		ModerationTargets: modSink,
		EmbedMetadata:     metaSink,
	}); err != nil {
		t.Fatalf("RegisterContributions failed: %v", err)
	}

	// Verify tags.content-sources@1
	if tagSink.src.Kind != "visual_work" {
		t.Fatalf("expected tag content source kind visual_work, got %q", tagSink.src.Kind)
	}
	tagItems, _, err := tagSink.src.ListByTagIDs(t.Context(), content.TagContentQuery{TagIDs: []int64{42}, Limit: 10})
	if err != nil || len(tagItems) != 1 || tagItems[0].ID != "w-pub" {
		t.Fatalf("unexpected tag content items: %+v err=%v", tagItems, err)
	}
	if cnt, err := tagSink.src.CountByTags(t.Context(), []int64{42}); err != nil || cnt != 1 {
		t.Fatalf("expected tag count 1, got %d err=%v", cnt, err)
	}

	// Verify comment target & embed visibility gating
	if res, found, err := commentSink.res.Resolve(t.Context(), "w-priv", "stranger", ""); err != nil || !found || res.Accessible || res.DenyingReason != "private" {
		t.Fatalf("expected private comment target denied, got %+v found=%v err=%v", res, found, err)
	}
	if cards, err := embedSink.res.BatchResolve(t.Context(), "stranger", []string{"w-pub", "w-priv"}); err != nil || !cards["w-pub"].Available || cards["w-priv"].Available {
		t.Fatalf("unexpected embed cards: %+v err=%v", cards, err)
	}

	// Verify moderation target snapshot/remove/restore & oEmbed metadata
	if snap, found, err := modSink.target.Snapshot(t.Context(), "w-pub"); err != nil || !found || snap.Title != "Sunset Sky" {
		t.Fatalf("unexpected moderation snapshot: %+v found=%v err=%v", snap, found, err)
	}
	_ = modSink.target.Remove(t.Context(), "w-pub", "mod-1", "violation")
	_ = modSink.target.Restore(t.Context(), "w-pub", "mod-1", "appeal")
	if !slices.Contains(st.removed, "w-pub") || !slices.Contains(st.restored, "w-pub") {
		t.Fatalf("expected remove and restore called on store")
	}
	if em, found, err := metaSink.prov.Resolve(t.Context(), "w-pub"); err != nil || !found || em.OEmbedType != "photo" || em.CanonicalPath != "/visual-works/w-pub" {
		t.Fatalf("unexpected embed metadata: %+v found=%v err=%v", em, found, err)
	}

	// Verify assets, export, cleanup, and index inspections
	assetSink := &captureAssetSink{}
	if err := RegisterAssets(AssetInputs{Out: assetSink}); err != nil || assetSink.src.ID != "visualworks" {
		t.Fatalf("unexpected asset registration: %+v err=%v", assetSink.src, err)
	}
	exportSink := &captureExportSink{}
	if err := RegisterExport(ExportInputs{Store: st, Sources: exportSink}); err != nil || exportSink.src.Filename != "visualworks-export.json" {
		t.Fatalf("unexpected export registration: %+v err=%v", exportSink.src, err)
	}
	cleanupSink := &captureCleanupSink{}
	if err := RegisterCleanup(CleanupInputs{Store: st, Hooks: cleanupSink}); err != nil || cleanupSink.hook.ID != "visualworks" {
		t.Fatalf("unexpected cleanup registration: %+v err=%v", cleanupSink.hook, err)
	}
	_ = cleanupSink.hook.AnonymizeAccount(t.Context(), "acct-bye")
	if !slices.Contains(st.anonymized, "acct-bye") {
		t.Fatalf("expected acct-bye anonymized")
	}
	inspSink := &captureInspectSink{}
	if err := RegisterIndexInspections(InspectionInputs{Out: inspSink}); err != nil || inspSink.insp.ID != "visualworks" {
		t.Fatalf("unexpected inspection registration: %+v err=%v", inspSink.insp, err)
	}
}

func TestManifestAndOpenAPIRouteParity(t *testing.T) {
	rawManifest, err := os.ReadFile("extension.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Units []struct {
			Contributes []struct {
				Slot string   `json:"slot"`
				IDs  []string `json:"ids"`
			} `json:"contributes"`
		} `json:"units"`
	}
	if err := json.Unmarshal(rawManifest, &m); err != nil {
		t.Fatal(err)
	}
	var declared []string
	for _, u := range m.Units {
		for _, c := range u.Contributes {
			if c.Slot == "transport.http.routes" {
				declared = append(declared, c.IDs...)
			}
		}
	}
	rawSpec, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(rawSpec, &doc); err != nil {
		t.Fatal(err)
	}
	var documented []string
	for p, methods := range doc.Paths {
		for method := range methods {
			documented = append(documented, strings.ToUpper(method)+" "+p)
		}
	}
	slices.Sort(declared)
	slices.Sort(documented)
	if !slices.Equal(declared, documented) {
		t.Fatalf("OpenAPI route parity mismatch:\n  declared:   %v\n  documented: %v", declared, documented)
	}
}
