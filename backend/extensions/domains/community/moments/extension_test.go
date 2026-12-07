package moments

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.yaml.in/yaml/v3"
)

type stubStore struct {
	byID       map[string]api.Moment
	exported   []byte
	anonymized []string
}

func (s *stubStore) Create(context.Context, api.CreateInput) (api.Moment, error) { return api.Moment{}, nil }
func (s *stubStore) Update(context.Context, api.UpdateInput) (api.Moment, error) { return api.Moment{}, nil }
func (s *stubStore) Delete(context.Context, string, string, bool, int64) error   { return nil }
func (s *stubStore) GetByID(_ context.Context, id string) (api.Moment, bool, error) {
	v, ok := s.byID[id]
	return v, ok, nil
}
func (s *stubStore) BatchGetByIDs(_ context.Context, ids []string) (map[string]api.Moment, error) {
	out := map[string]api.Moment{}
	for _, id := range ids {
		if v, ok := s.byID[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}
func (s *stubStore) ListPublic(context.Context, api.PublicListQuery) ([]api.Moment, bool, error) {
	return nil, false, nil
}
func (s *stubStore) SetLike(context.Context, string, string, int64) (api.LikeResult, error) {
	return api.LikeResult{}, nil
}
func (s *stubStore) RemoveLike(context.Context, string, string) (api.LikeResult, error) {
	return api.LikeResult{}, nil
}
func (s *stubStore) BatchViewerLikes(context.Context, string, []string) (map[string]bool, error) {
	return nil, nil
}
func (s *stubStore) ListPending(context.Context, int, int) ([]api.Moment, int64, error) {
	return nil, 0, nil
}
func (s *stubStore) Approve(context.Context, api.ApproveInput) (api.Moment, error) { return api.Moment{}, nil }
func (s *stubStore) Reject(context.Context, api.RejectInput) (api.Moment, error)   { return api.Moment{}, nil }
func (s *stubStore) ListSpaceWorks(context.Context, content.SpaceQuery) ([]content.WorkSummary, bool, error) {
	return nil, false, nil
}
func (s *stubStore) CountSpaceWorks(context.Context, content.SpaceQuery) (int64, error) { return 0, nil }
func (s *stubStore) ResolveSpaceWorks(context.Context, string, []string) (map[string]content.WorkSummary, error) {
	return nil, nil
}
func (s *stubStore) ExportAccountData(context.Context, string) ([]byte, error) {
	return s.exported, nil
}
func (s *stubStore) AnonymizeAccount(_ context.Context, accountID string) error {
	s.anonymized = append(s.anonymized, accountID)
	return nil
}

type captureSpaceSink struct{ prov content.SpaceProvider }

func (c *captureSpaceSink) AddSpaceProvider(p content.SpaceProvider) error { c.prov = p; return nil }

type captureEmbedSink struct{ res content.EmbedResolver }

func (c *captureEmbedSink) AddEmbedResolver(r content.EmbedResolver) error { c.res = r; return nil }

type captureTargetSink struct{ res content.TargetResolver }

func (c *captureTargetSink) AddTargetResolver(r content.TargetResolver) error { c.res = r; return nil }

type captureExportSink struct{ src content.ExportSource }

func (c *captureExportSink) AddExportSource(s content.ExportSource) error { c.src = s; return nil }

type captureCleanupSink struct{ hook content.CleanupHook }

func (c *captureCleanupSink) AddCleanupHook(h content.CleanupHook) error { c.hook = h; return nil }

type captureAssetSink struct{ src media.Source }

func (c *captureAssetSink) AddSource(s media.Source) error { c.src = s; return nil }

type captureSetupSink struct{ prep docconn.Preparation }

func (c *captureSetupSink) AddSetup(p docconn.Preparation) error { c.prep = p; return nil }

type captureFeedSink struct{ src content.FeedSource }

func (c *captureFeedSink) AddFeedSource(s content.FeedSource) error { c.src = s; return nil }

type stubAuthorFeed struct{ rows []api.MomentFeedItem }

func (s stubAuthorFeed) CursorByAuthors(context.Context, string, []string, int64, string, int) ([]api.MomentFeedItem, bool, error) {
	return s.rows, false, nil
}

func TestHooksAndPassiveContributions(t *testing.T) {
	st := &stubStore{
		byID: map[string]api.Moment{
			"m-pub": {
				MomentID:        "m-pub",
				AuthorAccountID: "author-1",
				AuthorUID:       100,
				Title:           "Public Moment",
				Body:            "Hello world",
				Visibility:      api.VisibilityPublic,
				Status:          api.StatusPublished,
				CommentPolicy:   api.CommentPolicy{Mode: api.CommentPolicyFollowersMinDays, MinFollowDays: 7},
			},
			"m-priv": {
				MomentID:        "m-priv",
				AuthorAccountID: "author-1",
				AuthorUID:       100,
				Body:            "Secret diary",
				Visibility:      api.VisibilityPrivate,
				Status:          api.StatusPublished,
			},
		},
		exported: []byte(`{"moments":[]}`),
	}

	// 1. Space & Embed resolvers
	spaceSink := &captureSpaceSink{}
	embedSink := &captureEmbedSink{}
	if err := RegisterSpace(SpaceInputs{Store: st, Works: spaceSink, Embeds: embedSink}); err != nil {
		t.Fatal(err)
	}
	if spaceSink.prov.Kind != "moment" || embedSink.res.Kind != "moment" {
		t.Fatalf("expected kind=moment on space and embed contributions")
	}
	cards, err := embedSink.res.BatchResolve(t.Context(), "stranger", []string{"m-pub", "m-priv", "m-missing"})
	if err != nil {
		t.Fatal(err)
	}
	if !cards["m-pub"].Available || cards["m-priv"].Available || cards["m-priv"].Reason != "unavailable" || cards["m-missing"].Available {
		t.Fatalf("unexpected embed cards: %+v", cards)
	}

	// 2. Comment target resolver enforces visibility & exposes commentPolicy
	targetSink := &captureTargetSink{}
	if err := RegisterCommentTarget(CommentTargetInputs{Store: st, Targets: targetSink}); err != nil {
		t.Fatal(err)
	}
	if targetSink.res.TargetType != "moment" {
		t.Fatalf("expected TargetType=moment, got %q", targetSink.res.TargetType)
	}
	resolvedPub, found, err := targetSink.res.Resolve(t.Context(), "m-pub", "stranger", "")
	if err != nil || !found || !resolvedPub.Accessible || resolvedPub.Policy.Mode != api.CommentPolicyFollowersMinDays || resolvedPub.Policy.MinFollowDays != 7 {
		t.Fatalf("unexpected public comment target: %+v found=%v err=%v", resolvedPub, found, err)
	}
	resolvedPriv, found, err := targetSink.res.Resolve(t.Context(), "m-priv", "stranger", "")
	if err != nil || !found || resolvedPriv.Accessible || resolvedPriv.DenyingReason != "private" {
		t.Fatalf("expected private comment target denied: %+v found=%v err=%v", resolvedPriv, found, err)
	}

	// 3. Export source MUST use filename "moments-export.json"
	exportSink := &captureExportSink{}
	if err := RegisterExport(ExportInputs{Store: st, Sources: exportSink}); err != nil {
		t.Fatal(err)
	}
	if exportSink.src.ID != "moments" || exportSink.src.Filename != "moments-export.json" {
		t.Fatalf("unexpected export source: %+v", exportSink.src)
	}

	// 4. Cleanup hook invokes AnonymizeAccount
	cleanupSink := &captureCleanupSink{}
	if err := RegisterCleanup(CleanupInputs{Store: st, Hooks: cleanupSink}); err != nil {
		t.Fatal(err)
	}
	if cleanupSink.hook.ID != "moments" {
		t.Fatalf("unexpected cleanup hook id: %q", cleanupSink.hook.ID)
	}
	if err := cleanupSink.hook.AnonymizeAccount(t.Context(), "acct-bye"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(st.anonymized, "acct-bye") {
		t.Fatalf("expected acct-bye anonymized")
	}

	// 5. Setup & AssetUses registrations succeed cleanly
	setupSink := &captureSetupSink{}
	if err := RegisterSetup(SetupInputs{Setups: setupSink}); err != nil || setupSink.prep.ID != "moments" {
		t.Fatalf("unexpected setup registration: %+v err=%v", setupSink.prep, err)
	}
	assetSink := &captureAssetSink{}
	if err := RegisterAssetUses(AssetUseInputs{Out: assetSink}); err != nil || assetSink.src.ID != "moments" {
		t.Fatalf("unexpected asset uses registration: %+v err=%v", assetSink.src, err)
	}

	// 6. feed.sources@1 ("moment") adapts moments.author-feed@1 cleanly
	feedSink := &captureFeedSink{}
	if err := RegisterFeedSource(FeedSourceInputs{
		AuthorFeed: stubAuthorFeed{rows: []api.MomentFeedItem{{
			MomentID: "m-feed-1", AuthorAccountID: "author-1", AuthorUID: 100, Kind: "note", Title: "Note", Body: "Hello", CreatedAt: 5000,
		}}},
		Sources: feedSink,
	}); err != nil {
		t.Fatalf("RegisterFeedSource: %v", err)
	}
	if feedSink.src.Kind != "moment" {
		t.Fatalf("expected feed source kind=moment, got %q", feedSink.src.Kind)
	}
	feedItems, hasMore, err := feedSink.src.ListFeed(t.Context(), content.FeedQuery{AuthorAccountIDs: []string{"author-1"}, Limit: 10})
	if err != nil || hasMore || len(feedItems) != 1 || feedItems[0].ID != "m-feed-1" || feedItems[0].Kind != "moment" {
		t.Fatalf("unexpected moments feed items: %+v hasMore=%v err=%v", feedItems, hasMore, err)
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
