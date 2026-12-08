package comments

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type captureAssetSink struct{ sources []media.Source }

func (s *captureAssetSink) AddSource(src media.Source) error {
	s.sources = append(s.sources, src)
	return nil
}

type captureExportSink struct{ sources []content.ExportSource }

func (s *captureExportSink) AddExportSource(src content.ExportSource) error {
	s.sources = append(s.sources, src)
	return nil
}

func TestThinEntryWiringTargetsAssetsAndExport(t *testing.T) {
	// 1. Targets passive receiver -> BindTargets -> BindStore
	rec := NewTargets()
	if err := rec.AddTargetResolver(content.TargetResolver{
		TargetType: "moment",
		Resolve: func(_ context.Context, ref, _, _ string) (content.ResolvedTarget, bool, error) {
			return content.ResolvedTarget{TargetType: "moment", TargetID: ref, Accessible: true}, true, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	reg, err := BindTargets(TargetInputs{Targets: rec})
	if err != nil {
		t.Fatal(err)
	}
	if !reg.Has("moment") {
		t.Fatal("expected sealed target registry to contain moment")
	}
	st, err := BindStore(StoreInputs{Targets: reg})
	if err != nil || st == nil {
		t.Fatalf("BindStore failed: st=%v err=%v", st, err)
	}

	// 2. RegisterAssetUses contributes "comments" to assets.uses@1
	assetSink := &captureAssetSink{}
	ds := datastoretest.NewStore(t, "domains.comments", store.Schema())
	if err := RegisterAssetUses(AssetUseInputs{Store: ds, Out: assetSink}); err != nil {
		t.Fatal(err)
	}
	if len(assetSink.sources) != 1 || assetSink.sources[0].ID != "comments" || assetSink.sources[0].Reader == nil {
		t.Fatalf("unexpected asset sources: %+v", assetSink.sources)
	}

	// 3. RegisterExport contributes "comments" with filename "comments-export.json"
	exportSink := &captureExportSink{}
	if err := RegisterExport(ExportInputs{Store: ds, Out: exportSink}); err != nil {
		t.Fatal(err)
	}
	if len(exportSink.sources) != 1 || exportSink.sources[0].ID != "comments" || exportSink.sources[0].Filename != "comments-export.json" || exportSink.sources[0].Export == nil {
		t.Fatalf("unexpected export sources: %+v", exportSink.sources)
	}
}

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

type routeRecorder struct{ ids []string }

func (r *routeRecorder) AddRoute(rt transport.Route) error {
	r.ids = append(r.ids, rt.ID)
	return nil
}

func TestManifestHandlerAndOpenAPIExactRouteParity(t *testing.T) {
	rawManifest, err := os.ReadFile("extension.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Format int `json:"format"`
		Units  []struct {
			ID          string `json:"id"`
			Contributes []struct {
				Slot string   `json:"slot"`
				IDs  []string `json:"ids"`
			} `json:"contributes"`
		} `json:"units"`
	}
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatalf("invalid extension.json: %v", err)
	}
	if manifest.Format != 2 {
		t.Fatalf("expected Format 2 manifest, got %d", manifest.Format)
	}
	var manifestRoutes []string
	for _, u := range manifest.Units {
		for _, c := range u.Contributes {
			if c.Slot == "transport.http.routes" {
				manifestRoutes = append(manifestRoutes, c.IDs...)
			}
		}
	}

	rec := &routeRecorder{}
	if err := RegisterStoreHTTP(RouteInputs{Routes: rec, Guard: noopGuard{}}); err != nil {
		t.Fatalf("RegisterStoreHTTP: %v", err)
	}

	rawOpenAPI, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var openAPIRoutes []string
	var currentPath string
	for _, line := range strings.Split(string(rawOpenAPI), "\n") {
		if strings.HasPrefix(line, "  /") && strings.HasSuffix(strings.TrimSpace(line), ":") {
			currentPath = strings.TrimSuffix(strings.TrimSpace(line), ":")
			continue
		}
		if currentPath != "" && strings.HasPrefix(line, "    ") && !strings.HasPrefix(line, "     ") {
			method := strings.TrimSuffix(strings.TrimSpace(line), ":")
			switch method {
			case "get", "post", "put", "patch", "delete":
				openAPIRoutes = append(openAPIRoutes, strings.ToUpper(method)+" "+currentPath)
			}
		}
	}

	slices.Sort(manifestRoutes)
	slices.Sort(rec.ids)
	slices.Sort(openAPIRoutes)
	if !slices.Equal(manifestRoutes, rec.ids) {
		t.Fatalf("extension.json routes != handler routes:\nmanifest=%v\nhandler=%v", manifestRoutes, rec.ids)
	}
	if !slices.Equal(manifestRoutes, openAPIRoutes) {
		t.Fatalf("extension.json routes != openapi.yaml routes:\nmanifest=%v\nopenapi=%v", manifestRoutes, openAPIRoutes)
	}
}
