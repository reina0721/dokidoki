package history_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	"go.yaml.in/yaml/v3"
)

type testClock struct{ now time.Time }

func (c *testClock) Now() time.Time { return c.now }

type dynamicGuard struct{ p access.Principal }

func (g *dynamicGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}

type testResponder struct{}

func (testResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m}) // Test response writer never fails on memory recorder.
}
func (testResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data}) // Test response writer never fails on memory recorder.
}
func (testResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (testResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Language", spec.Locale)
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{ // Test response writer never fails on memory recorder.
		Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message, Details: spec.Details},
	})
}
func (testResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type routeMux struct{ mux *http.ServeMux }

func (m *routeMux) AddRoute(rt transport.Route) error {
	m.mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	return nil
}

type setupSink struct{ items []docconn.Preparation }

func (s *setupSink) AddSetup(p docconn.Preparation) error { s.items = append(s.items, p); return nil }

type unitCollector struct{ units []host.Unit }

func (u *unitCollector) Add(unit host.Unit) error { u.units = append(u.units, unit); return nil }

type exportSink struct{ sources []content.ExportSource }

func (e *exportSink) AddExportSource(src content.ExportSource) error {
	e.sources = append(e.sources, src)
	return nil
}

type stubPrefs struct{ noHistory map[string]bool }

func (p stubPrefs) PreferencesByAccountID(_ context.Context, accountID string) (httpapi.UserPreferences, bool, error) {
	v, ok := p.noHistory[accountID]
	return httpapi.UserPreferences{NoViewHistory: v}, ok, nil
}

type stubVideoResolver struct{ videos map[string]httpapi.ResolvedVideo }

func (r stubVideoResolver) Resolve(_ context.Context, ref string) (httpapi.ResolvedVideo, bool, error) {
	v, ok := r.videos[ref]
	return v, ok, nil
}

func TestPlaybackProgressSyncCoalescingNoViewHistoryAndExportMongo(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	conn := mongoadapters.ForDatabase(db).Connection()

	var setups setupSink
	if err := history.RegisterSetups(history.SetupInputs{Setups: &setups}); err != nil {
		t.Fatalf("RegisterSetups: %v", err)
	}
	for _, prep := range setups.items {
		if err := prep.Ensure(ctx, conn); err != nil {
			t.Fatalf("setup %s: %v", prep.ID, err)
		}
	}

	units := &unitCollector{}
	writers, err := history.BindWatch(history.WatchInputs{Database: conn, Units: units, Mode: "sync"})
	if err != nil {
		t.Fatalf("BindWatch: %v", err)
	}
	reader, err := history.BindFilter(history.FilterSources{Database: conn})
	if err != nil {
		t.Fatalf("BindFilter: %v", err)
	}
	progStore, err := history.BindProgress(history.ProgressInputs{Database: conn, Units: units})
	if err != nil {
		t.Fatalf("BindProgress: %v", err)
	}

	app, err := host.New(host.Plan{Units: units.units}, host.Options{ShutdownTimeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	if err := app.Start(ctx); err != nil {
		t.Fatalf("app.Start: %v", err)
	}

	clk := &testClock{now: time.Date(2026, 7, 3, 9, 0, 0, 0, time.UTC)}
	userA := access.Principal{AccountID: "acct-progress-a", UID: 301}
	userPrivate := access.Principal{AccountID: "acct-nohistory", UID: 302}
	guard := &dynamicGuard{p: userA}
	mux := &routeMux{mux: http.NewServeMux()}

	vid1UUID := "0194d100-0000-7000-8000-000000000001"
	vid2UUID := "0194d100-0000-7000-8000-000000000002"
	resolver := stubVideoResolver{videos: map[string]httpapi.ResolvedVideo{
		"DK3001": {VideoUUID: vid1UUID, VideoID: 3001, ShortCode: "DK3001", Published: true},
		vid1UUID: {VideoUUID: vid1UUID, VideoID: 3001, ShortCode: "DK3001", Published: true},
		"DK3002": {VideoUUID: vid2UUID, VideoID: 3002, ShortCode: "DK3002", Published: true},
		vid2UUID: {VideoUUID: vid2UUID, VideoID: 3002, ShortCode: "DK3002", Published: true},
	}}

	if err := history.RegisterHTTP(history.RouteInputs{
		Routes:      mux,
		Writer:      writers.Merges,
		Reader:      reader,
		Progress:    progStore,
		Preferences: stubPrefs{noHistory: map[string]bool{userPrivate.AccountID: true}},
		Videos:      resolver,
		Guard:       guard,
		Responder:   testResponder{},
		Clock:       clk,
	}); err != nil {
		t.Fatalf("RegisterHTTP: %v", err)
	}

	doReq := func(method, target string, body any) *httptest.ResponseRecorder {
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req := httptest.NewRequest(method, target, rdr).WithContext(ctx)
		rec := httptest.NewRecorder()
		mux.mux.ServeHTTP(rec, req)
		return rec
	}

	// 1. Existing browsing history route still works cleanly.
	res := doReq(http.MethodPut, "/api/v1/me/history/video/3001", map[string]any{"title": "Episode One"})
	if res.Code != http.StatusOK {
		t.Fatalf("existing PUT history failed: %d %s", res.Code, res.Body.String())
	}

	// 2. Sync per-part float-second playback progress for part "1" and part "2".
	res = doReq(http.MethodPut, "/api/v1/me/playback-progress/DK3001", map[string]any{
		"partId":          "1",
		"positionSeconds": 42.375,
		"durationSeconds": 300.0,
		"completed":       false,
		"deviceId":        "web-chrome",
		"clientUpdatedAt": 1700000002000,
	})
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"accepted":true`) || !strings.Contains(res.Body.String(), `"persisted":true`) {
		t.Fatalf("PUT progress part 1 failed: %d %s", res.Code, res.Body.String())
	}

	// 3. Stale out-of-order ping from mobile device (clientUpdatedAt < 1700000002000) MUST NOT overwrite 42.375!
	res = doReq(http.MethodPut, "/api/v1/me/playback-progress/DK3001", map[string]any{
		"partId":          "1",
		"positionSeconds": 10.125,
		"durationSeconds": 300.0,
		"completed":       false,
		"deviceId":        "ios-stale",
		"clientUpdatedAt": 1700000001000,
	})
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"accepted":false`) || !strings.Contains(res.Body.String(), `42.375`) {
		t.Fatalf("stale PUT progress should keep 42.375: %d %s", res.Code, res.Body.String())
	}

	// 4. Advance clock & sync part "2" on DK3001 and part "1" on DK3002.
	clk.now = clk.now.Add(5 * time.Second)
	res = doReq(http.MethodPut, "/api/v1/me/playback-progress/DK3001", map[string]any{
		"partId":          "2",
		"positionSeconds": 128.625,
		"durationSeconds": 240.0,
		"completed":       false,
		"deviceId":        "tv-app",
		"clientUpdatedAt": 1700000005000,
	})
	if res.Code != http.StatusOK {
		t.Fatalf("PUT progress part 2 failed: %d %s", res.Code, res.Body.String())
	}

	clk.now = clk.now.Add(5 * time.Second)
	res = doReq(http.MethodPut, "/api/v1/me/playback-progress/DK3002", map[string]any{
		"partId":          "1",
		"positionSeconds": 199.5,
		"durationSeconds": 200.0,
		"completed":       true,
		"deviceId":        "tv-app",
		"clientUpdatedAt": 1700000010000,
	})
	if res.Code != http.StatusOK {
		t.Fatalf("PUT progress DK3002 failed: %d %s", res.Code, res.Body.String())
	}

	// 5. User with NoViewHistory == true skips persisting completely!
	guard.p = userPrivate
	res = doReq(http.MethodPut, "/api/v1/me/playback-progress/DK3001", map[string]any{
		"partId":          "1",
		"positionSeconds": 77.5,
		"durationSeconds": 300.0,
		"completed":       false,
		"deviceId":        "private-browser",
		"clientUpdatedAt": 1700000020000,
	})
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"persisted":false`) {
		t.Fatalf("NoViewHistory PUT expected persisted:false: %d %s", res.Code, res.Body.String())
	}
	res = doReq(http.MethodGet, "/api/v1/me/playback-progress/DK3001", nil)
	if res.Code != http.StatusNotFound || !strings.Contains(res.Body.String(), "history.progress_not_found") {
		t.Fatalf("NoViewHistory user should have no stored progress, got %d %s", res.Code, res.Body.String())
	}

	// 6. Stop host -> drains buffered writes durably to MongoDB!
	if err := app.Stop(context.Background()); err != nil {
		t.Fatalf("app.Stop drain failed: %v", err)
	}

	// 7. Verify durable MongoDB state directly via ProgressRepo AND monotonic guard in MongoDB!
	repo := store.NewProgressRepo(conn)
	// Direct stale write against MongoDB MUST NOT overwrite 42.375!
	if err := repo.UpsertProgressBatch(ctx, []api.ProgressSyncInput{{
		AccountID:       userA.AccountID,
		UID:             userA.UID,
		VideoUUID:       vid1UUID,
		VideoID:         3001,
		PartID:          "1",
		PositionSeconds: 1.5,
		DurationSeconds: 300.0,
		DeviceID:        "ancient-device",
		ClientUpdatedAt: 1700000000001,
		UpdatedAt:       clk.Now().UnixMilli(),
	}}); err != nil {
		t.Fatalf("direct stale MongoDB upsert failed: %v", err)
	}
	doc1, found, err := repo.GetProgress(ctx, userA.AccountID, vid1UUID)
	if err != nil || !found {
		t.Fatalf("durable GetProgress failed: found=%v err=%v", found, err)
	}
	if doc1.LastPartID != "2" || len(doc1.Parts) != 2 || doc1.Parts["1"].PositionSeconds != 42.375 || doc1.Parts["2"].PositionSeconds != 128.625 {
		t.Fatalf("unexpected durable playback-progress doc: %+v", doc1)
	}

	// 8. Verify GET single & GET paginated list return durable state cleanly!
	guard.p = userA
	res = doReq(http.MethodGet, "/api/v1/me/playback-progress/DK3001", nil)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"lastPartId":"2"`) || !strings.Contains(res.Body.String(), `42.375`) || !strings.Contains(res.Body.String(), `128.625`) {
		t.Fatalf("GET single progress failed: %d %s", res.Code, res.Body.String())
	}
	res = doReq(http.MethodGet, "/api/v1/me/playback-progress?page=1&pageSize=10", nil)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"total":2`) {
		t.Fatalf("GET list progress failed: %d %s", res.Code, res.Body.String())
	}

	// 9. Verify domains.history.export contributes "history" / "history-export.json" with both browsing & progress!
	expSink := &exportSink{}
	if err := history.RegisterExport(history.ExportInputs{Database: conn, Out: expSink}); err != nil {
		t.Fatalf("RegisterExport: %v", err)
	}
	if len(expSink.sources) != 1 || expSink.sources[0].ID != "history" || expSink.sources[0].Filename != "history-export.json" {
		t.Fatalf("unexpected export source: %+v", expSink.sources)
	}
	rawExport, err := expSink.sources[0].Export(ctx, userA.AccountID)
	if err != nil {
		t.Fatalf("ExportAccountHistory failed: %v", err)
	}
	if !strings.Contains(string(rawExport), "Episode One") || !strings.Contains(string(rawExport), vid1UUID) || !strings.Contains(string(rawExport), "128.625") {
		t.Fatalf("export payload missing history or playback progress: %s", string(rawExport))
	}
}

func TestHistoryManifestOpenAPIAndLocalesParity(t *testing.T) {
	keys, err := locales.Catalog().Validate()
	if err != nil || len(keys) == 0 {
		t.Fatalf("locales.Catalog().Validate(): keys=%v err=%v", keys, err)
	}
	var manifest spi.Manifest
	if err := manifestfile.Read("extension.json", &manifest); err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	if manifest.Format != spi.NamedFormat || manifest.ID != "domains.history" {
		t.Fatalf("unexpected manifest header: %+v", manifest)
	}
	declared := map[string]bool{}
	for _, u := range manifest.Units {
		if err := u.ValidateBindings(manifest.Format); err != nil {
			t.Fatalf("unit %s ValidateBindings: %v", u.ID, err)
		}
		for _, c := range u.Contributes {
			if c.Slot == "transport.http.routes" {
				for _, id := range c.IDs {
					declared[id] = true
				}
			}
		}
	}
	rawOpenAPI, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatalf("read openapi.yaml: %v", err)
	}
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(rawOpenAPI, &doc); err != nil {
		t.Fatalf("parse openapi.yaml: %v", err)
	}
	documented := map[string]bool{}
	for p, methods := range doc.Paths {
		for m := range methods {
			documented[strings.ToUpper(m)+" "+p] = true
		}
	}
	if len(declared) != len(documented) {
		t.Fatalf("route count mismatch: declared=%v documented=%v", declared, documented)
	}
	for id := range declared {
		if !documented[id] {
			t.Errorf("declared route %q missing from openapi.yaml", id)
		}
	}
}
