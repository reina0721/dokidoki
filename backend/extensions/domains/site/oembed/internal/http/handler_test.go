package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/oembed/internal/registry"
)

type fakeRoutes map[string]http.Handler

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r.Handle; return nil }

type stubResponder struct{}

func (stubResponder) OK(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}
func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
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
func (stubResponder) Decode(_ http.ResponseWriter, _ *http.Request, _ any) bool { return false }

type stubRuntimeCfg struct{ raw []byte }

func (r stubRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != "oembed" || len(r.raw) == 0 {
		return nil, 0, false, nil
	}
	return r.raw, 1, true, nil
}

type stubVideoCards struct{ cards map[string]VideoCard }

func (s stubVideoCards) BatchByRefs(_ context.Context, refs []string) (map[string]VideoCard, error) {
	out := map[string]VideoCard{}
	for _, ref := range refs {
		if c, ok := s.cards[ref]; ok {
			out[ref] = c
		}
	}
	return out, nil
}

type stubWorkLookup struct{ works map[string]content.WorkSummary }

func (s stubWorkLookup) ResolveWork(_ context.Context, _, kind, id string) (content.WorkSummary, bool, error) {
	w, ok := s.works[kind+":"+id]
	return w, ok, nil
}

func TestOEmbedPassiveSlotFallbacksClampingAndSecurity(t *testing.T) {
	provs := registry.NewProviders()
	if err := provs.AddEmbedMetadataProvider(content.EmbedMetadataProvider{
		Kind: "collection",
		Resolve: func(_ context.Context, ref string) (content.EmbedMetadata, bool, error) {
			if ref != "col-1" {
				return content.EmbedMetadata{}, false, nil
			}
			return content.EmbedMetadata{
				Kind:          "collection",
				ID:            "col-1",
				CanonicalPath: "/collections/col-1",
				Title:         "Anime OST <Best>",
				Description:   "Curated soundtrack playlist",
				AuthorName:    "Reina",
				AuthorPath:    "/users/7",
				ThumbnailURL:  "/covers/col-1.jpg",
				Width:         800,
				Height:        450,
				OEmbedType:    "rich",
			}, true, nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	routes := fakeRoutes{}
	h := Handlers{
		Providers: provs.Seal(),
		Responder: stubResponder{},
		RuntimeCfg: stubRuntimeCfg{raw: []byte(`{
			"providerName": "DokiDoki",
			"providerUrl": "https://doki.example",
			"defaultWidth": 640,
			"defaultHeight": 360,
			"allowedOrigins": ["https://doki.example"]
		}`)},
		VideoCards: stubVideoCards{cards: map[string]VideoCard{
			"42": {
				VideoUUID: "vid-uuid-42",
				VideoID:   42,
				Title:     "Demo Video",
				Cover:     "https://cdn.doki.example/v42.jpg",
				AuthorUID: 99,
			},
		}},
		Works: stubWorkLookup{works: map[string]content.WorkSummary{
			"article:art-1": {
				Kind:       "article",
				ID:         "art-1",
				Title:      "Architecture Deep Dive",
				Summary:    "How microkernels stay modular",
				CoverURL:   "/covers/art-1.png",
				AuthorUID:  12,
				Visibility: "public",
			},
			"moment:priv-1": {
				Kind:       "moment",
				ID:         "priv-1",
				Title:      "Secret Draft",
				Visibility: "private",
			},
		}},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// 1. Video fallback via videos.cards@1 on GET /api/v1/embed/metadata?url=...
	target := url.QueryEscape("https://doki.example/videos/42")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/embed/metadata?url="+target, nil)
	rec := httptest.NewRecorder()
	routes["GET /api/v1/embed/metadata"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("video metadata failed: %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{`"og:type":"video.other"`, `"twitter:card":"player"`, `"canonicalUrl":"https://doki.example/videos/42"`, `"og:site_name":"DokiDoki"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in metadata response: %s", want, body)
		}
	}

	// 2. Article fallback via space.work-lookup@1 on GET /api/v1/embed/{kind}/{ref}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/embed/article/art-1", nil)
	req.SetPathValue("kind", "article")
	req.SetPathValue("ref", "art-1")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/embed/{kind}/{ref}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"og:type":"article"`) || !strings.Contains(rec.Body.String(), `"twitter:card":"summary_large_image"`) {
		t.Fatalf("article metadata failed: %d %s", rec.Code, rec.Body.String())
	}

	// Private moment must NOT leak via fallback -> 404
	req = httptest.NewRequest(http.MethodGet, "/api/v1/embed/moment/priv-1", nil)
	req.SetPathValue("kind", "moment")
	req.SetPathValue("ref", "priv-1")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/embed/{kind}/{ref}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("private work must return 404, got %d %s", rec.Code, rec.Body.String())
	}

	// 3. Standard oEmbed 1.0 JSON response via passive provider with maxwidth/maxheight clamping and HTML escaping
	colURL := url.QueryEscape("https://doki.example/collections/col-1")
	req = httptest.NewRequest(http.MethodGet, "/api/v1/oembed?url="+colURL+"&format=json&maxwidth=400&maxheight=180", nil)
	rec = httptest.NewRecorder()
	routes["GET /api/v1/oembed"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("oembed failed: %d %s", rec.Code, rec.Body.String())
	}
	var oe OEmbedResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &oe); err != nil {
		t.Fatalf("decode oembed JSON: %v", err)
	}
	if oe.Version != "1.0" || oe.Type != "rich" || oe.ProviderName != "DokiDoki" || oe.AuthorName != "Reina" || oe.AuthorURL != "https://doki.example/users/7" {
		t.Fatalf("unexpected oembed fields: %+v", oe)
	}
	if oe.Width != 320 || oe.Height != 180 {
		t.Fatalf("expected aspect-clamped 320x180, got %dx%d", oe.Width, oe.Height)
	}
	if !strings.Contains(oe.HTML, "Anime OST &lt;Best&gt;") || !strings.Contains(oe.HTML, `width="320" height="180"`) {
		t.Fatalf("unexpected iframe HTML: %s", oe.HTML)
	}

	// 4. Unsupported XML format returns 501 Not Implemented localized
	req = httptest.NewRequest(http.MethodGet, "/api/v1/oembed?url="+colURL+"&format=xml", nil)
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"ja"}))
	rec = httptest.NewRecorder()
	routes["GET /api/v1/oembed"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNotImplemented || rec.Header().Get("Content-Language") != "ja" {
		t.Fatalf("expected 501 ja on xml format, got %d %s", rec.Code, rec.Body.String())
	}

	// 5. Unlisted origin rejected with 403
	evilURL := url.QueryEscape("https://evil.example/videos/42")
	req = httptest.NewRequest(http.MethodGet, "/api/v1/oembed?url="+evilURL, nil)
	rec = httptest.NewRecorder()
	routes["GET /api/v1/oembed"].ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "oembed.origin_not_allowed") {
		t.Fatalf("expected 403 origin_not_allowed, got %d %s", rec.Code, rec.Body.String())
	}

	// 6. Invalid dimensions rejected with 422
	req = httptest.NewRequest(http.MethodGet, "/api/v1/oembed?url="+colURL+"&maxwidth=-10", nil)
	rec = httptest.NewRecorder()
	routes["GET /api/v1/oembed"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "oembed.invalid_dimensions") {
		t.Fatalf("expected 422 invalid_dimensions, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestWellKnownAppLinksAndAppleSiteAssociation(t *testing.T) {
	// Unconfigured returns empty valid JSON arrays/sections without nulls.
	unconfiguredRoutes := fakeRoutes{}
	if err := (Handlers{Responder: stubResponder{}}).Register(unconfiguredRoutes); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	unconfiguredRoutes["GET /.well-known/assetlinks.json"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/.well-known/assetlinks.json", nil))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("expected empty [] for unconfigured assetlinks, got %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	unconfiguredRoutes["GET /.well-known/apple-app-site-association"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/.well-known/apple-app-site-association", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"details":[]`) || !strings.Contains(rec.Body.String(), `"apps":[]`) {
		t.Fatalf("expected empty arrays in unconfigured AASA, got %d %s", rec.Code, rec.Body.String())
	}

	// Configured returns normalized SHA-256 fingerprint, handle_all_urls + get_login_creds, and AASA applinks + webcredentials.
	fp := "aa:bb:cc:dd:ee:ff:00:11:22:33:44:55:66:77:88:99:aa:bb:cc:dd:ee:ff:00:11:22:33:44:55:66:77:88:99"
	configuredRoutes := fakeRoutes{}
	h := Handlers{
		Responder: stubResponder{},
		RuntimeCfg: stubRuntimeCfg{raw: []byte(`{
			"androidPackageName": "com.dokidoki.client",
			"androidSha256CertFingerprints": ["` + fp + `", "invalid-fp"],
			"appleAppIds": ["ABCDE12345.com.dokidoki.client", "bad"],
			"appleUniversalLinkPaths": ["/videos/*", "/@*"]
		}`)},
	}
	if err := h.Register(configuredRoutes); err != nil {
		t.Fatal(err)
	}

	rec = httptest.NewRecorder()
	configuredRoutes["GET /.well-known/assetlinks.json"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/.well-known/assetlinks.json", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("configured assetlinks status: %d", rec.Code)
	}
	var statements []AndroidAssetLinkStatement
	if err := json.Unmarshal(rec.Body.Bytes(), &statements); err != nil || len(statements) != 1 {
		t.Fatalf("decode assetlinks: err=%v statements=%+v", err, statements)
	}
	if statements[0].Target.PackageName != "com.dokidoki.client" || len(statements[0].Target.Sha256CertFingerprints) != 1 || statements[0].Target.Sha256CertFingerprints[0] != strings.ToUpper(fp) {
		t.Fatalf("unexpected assetlink target: %+v", statements[0].Target)
	}

	rec = httptest.NewRecorder()
	configuredRoutes["GET /.well-known/apple-app-site-association"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/.well-known/apple-app-site-association", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("configured AASA status: %d", rec.Code)
	}
	var aasa AppleAppSiteAssociation
	if err := json.Unmarshal(rec.Body.Bytes(), &aasa); err != nil {
		t.Fatalf("decode AASA: %v", err)
	}
	if len(aasa.WebCredentials.Apps) != 1 || aasa.WebCredentials.Apps[0] != "ABCDE12345.com.dokidoki.client" || len(aasa.AppLinks.Details) != 1 {
		t.Fatalf("unexpected AASA document: %+v", aasa)
	}
}
