package circles_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	"go.yaml.in/yaml/v3"
)

type captureSetup struct{ items []datastore.SchemaSpec }

func (c *captureSetup) AddSchema(s datastore.SchemaSpec) error {
	c.items = append(c.items, s)
	return nil
}

type captureSchemas struct{ items []runtimecfg.SchemaSpec }

func (c *captureSchemas) AddSchema(s runtimecfg.SchemaSpec) error {
	c.items = append(c.items, s)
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

type captureTargets struct{ resolvers []content.TargetResolver }

func (c *captureTargets) AddTargetResolver(r content.TargetResolver) error {
	c.resolvers = append(c.resolvers, r)
	return nil
}

type captureMetadata struct{ providers []content.EmbedMetadataProvider }

func (c *captureMetadata) AddEmbedMetadataProvider(p content.EmbedMetadataProvider) error {
	c.providers = append(c.providers, p)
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

type captureSearchSources struct{ sources []content.SearchSource }

func (c *captureSearchSources) AddSearchSource(s content.SearchSource) error {
	c.sources = append(c.sources, s)
	return nil
}

type captureModerationTargets struct{ targets []content.ModerationTarget }

func (c *captureModerationTargets) AddModerationTarget(t content.ModerationTarget) error {
	c.targets = append(c.targets, t)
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

func TestManifestRoutesOpenAPIAndContributionsParity(t *testing.T) {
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
	if err := circles.RegisterHTTP(circles.RouteInputs{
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
	for p, methods := range doc.Paths {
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
			openAPIRoutes[upper+" "+p] = true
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

	// Verify every thin entrypoint registers its declared contribution IDs cleanly without I/O.
	var setups captureSetup
	if err := circles.RegisterSetup(circles.SetupInputs{Schemas: &setups}); err != nil || len(setups.items) != 1 || setups.items[0].ID != "circles" {
		t.Fatalf("RegisterSetup: %+v err=%v", setups.items, err)
	}
	var schemas captureSchemas
	if err := circles.RegisterSchema(circles.SchemaInputs{Schemas: &schemas}); err != nil || len(schemas.items) != 1 || schemas.items[0].Namespace != "circles" {
		t.Fatalf("RegisterSchema: %+v err=%v", schemas.items, err)
	}
	var sp captureSpace
	var emb captureEmbeds
	var tagSrc captureTagSources
	if err := circles.RegisterSpace(circles.SpaceInputs{Space: &sp, Embeds: &emb, TagSources: &tagSrc}); err != nil || len(sp.providers) != 1 || len(emb.resolvers) != 2 || len(tagSrc.sources) != 1 || tagSrc.sources[0].Kind != "post" {
		t.Fatalf("RegisterSpace: sp=%+v emb=%+v tagSrc=%+v err=%v", sp.providers, emb.resolvers, tagSrc.sources, err)
	}
	var targets captureTargets
	if err := circles.RegisterCommentTarget(circles.CommentTargetInputs{Targets: &targets}); err != nil || len(targets.resolvers) != 1 || targets.resolvers[0].TargetType != "circle_post" {
		t.Fatalf("RegisterCommentTarget: %+v err=%v", targets.resolvers, err)
	}
	var meta captureMetadata
	if err := circles.RegisterEmbedMetadata(circles.EmbedMetadataInputs{Metadata: &meta}); err != nil || len(meta.providers) != 2 {
		t.Fatalf("RegisterEmbedMetadata: %+v err=%v", meta.providers, err)
	}
	var assets captureAssets
	if err := circles.RegisterAssets(circles.AssetInputs{Out: &assets}); err != nil || len(assets.sources) != 1 || assets.sources[0].ID != "circles" {
		t.Fatalf("RegisterAssets: %+v err=%v", assets.sources, err)
	}
	var exports captureExports
	if err := circles.RegisterExport(circles.ExportInputs{Sources: &exports}); err != nil || len(exports.sources) != 1 || exports.sources[0].Filename != "circles-export.json" {
		t.Fatalf("RegisterExport: %+v err=%v", exports.sources, err)
	}
	var cleanups captureCleanups
	if err := circles.RegisterCleanup(circles.CleanupInputs{Hooks: &cleanups}); err != nil || len(cleanups.hooks) != 1 || cleanups.hooks[0].ID != "circles" {
		t.Fatalf("RegisterCleanup: %+v err=%v", cleanups.hooks, err)
	}
	var feedSources captureFeedSources
	if err := circles.RegisterFeedSource(circles.FeedSourceInputs{Sources: &feedSources}); err != nil || len(feedSources.sources) != 1 || feedSources.sources[0].Kind != "post" {
		t.Fatalf("RegisterFeedSource: %+v err=%v", feedSources.sources, err)
	}
	var searchSources captureSearchSources
	if err := circles.RegisterSearchSource(circles.SearchSourceInputs{Sources: &searchSources}); err != nil || len(searchSources.sources) != 1 || searchSources.sources[0].Kind != "post" {
		t.Fatalf("RegisterSearchSource: %+v err=%v", searchSources.sources, err)
	}
	var modTargets captureModerationTargets
	if err := circles.RegisterModerationTarget(circles.ModerationTargetInputs{Targets: &modTargets}); err != nil || len(modTargets.targets) != 1 || modTargets.targets[0].TargetType != "circle_post" {
		t.Fatalf("RegisterModerationTarget: %+v err=%v", modTargets.targets, err)
	}
}

func TestLocalesFiveLanguagesAndBidirectionalUsage(t *testing.T) {
	locDir := filepath.Join(".", "internal", "locales")
	for _, file := range []string{"en.json", "zh-Hans.json", "zh-Hant.json", "ja.json", "ko.json"} {
		if _, err := os.Stat(filepath.Join(locDir, file)); err != nil {
			t.Fatalf("missing locale file %s: %v", file, err)
		}
	}
	keys, err := expression.ValidateCatalog("circles", os.DirFS(locDir))
	if err != nil {
		t.Fatalf("ValidateCatalog: %v", err)
	}

	codeRe := regexp.MustCompile(`^circles\.[a-z0-9_]+$`)
	used := map[string]bool{}
	err = filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		file, parseErr := parser.ParseFile(fset, p, nil, 0)
		if parseErr != nil {
			return parseErr
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Define" {
					return false
				}
			}
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			val, unqErr := strconv.Unquote(lit.Value)
			if unqErr != nil || !codeRe.MatchString(val) {
				return true
			}
			used[val] = true
			if !slices.Contains(keys, val) {
				t.Errorf("%s: code %q missing from en.json", fset.Position(lit.Pos()), val)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range keys {
		if !used[k] {
			t.Errorf("orphan locale key %q never referenced in production code", k)
		}
	}
}
