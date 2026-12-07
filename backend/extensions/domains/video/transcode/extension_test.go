package transcode_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/internal/httpapi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	"go.yaml.in/yaml/v3"
)

type testClock struct{ now time.Time }

func (c *testClock) Now() time.Time { return c.now }

type dynamicGuard struct {
	principal        *access.Principal
	complianceDenied bool
}

func (g *dynamicGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		next(w, r, g.principal)
	}
}
func (g *dynamicGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if g.principal == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r, *g.principal)
	}
}
func (g *dynamicGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(next)
}
func (g *dynamicGuard) CheckCompliance(w http.ResponseWriter, _ *http.Request, _ *access.Principal, contentRating string, _ bool) (access.ComplianceDecision, bool) {
	if g.complianceDenied || contentRating == access.RatingAdult {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":"auth.age_restricted"}}`)) // Test response writer never fails on memory recorder.
		return access.ComplianceDecision{Allowed: false, Code: "age_restricted"}, false
	}
	return access.ComplianceDecision{Allowed: true}, true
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
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data}) // Test response writer never fails on memory recorder.
}
func (testResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (testResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Language", spec.Locale)
	if spec.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(spec.RetryAfter))
	}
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

type memEnqueuer struct {
	mu   sync.Mutex
	reqs []jobs.Request
}

func (e *memEnqueuer) Enqueue(_ context.Context, req jobs.Request) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.reqs = append(e.reqs, req)
	return "qjob-" + strconv.Itoa(len(e.reqs)), nil
}
func (e *memEnqueuer) CancelByDedupe(context.Context, string) error { return nil }
func (e *memEnqueuer) GetStatus(context.Context, string) (jobs.Record, bool, error) {
	return jobs.Record{}, false, nil
}

type stubObjectStore struct{ clk *testClock }

func (stubObjectStore) DriverName() string { return "stub" }
func (stubObjectStore) PutObject(context.Context, objectstore.PutInput) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, nil
}
func (stubObjectStore) GetObject(context.Context, objectstore.GetInput) (objectstore.GetOutput, error) {
	return objectstore.GetOutput{Body: io.NopCloser(bytes.NewReader(nil))}, nil
}
func (stubObjectStore) HeadObject(context.Context, string) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, nil
}
func (stubObjectStore) DeleteObject(context.Context, string) error { return nil }
func (stubObjectStore) ListPrefix(context.Context, string, int, string) (objectstore.ListOutput, error) {
	return objectstore.ListOutput{}, nil
}
func (stubObjectStore) PresignPut(context.Context, objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, nil
}
func (s stubObjectStore) PresignGet(_ context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{
		URL:       "https://cdn.example.test/signed/" + in.Key,
		Method:    http.MethodGet,
		ExpiresAt: s.clk.Now().Add(in.Expires),
	}, nil
}
func (stubObjectStore) InitMultipart(context.Context, string, string) (objectstore.MultipartInit, error) {
	return objectstore.MultipartInit{}, nil
}
func (stubObjectStore) PresignUploadPart(context.Context, string, string, int32, time.Duration) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, nil
}
func (stubObjectStore) CompleteMultipart(context.Context, string, string, []objectstore.CompletedPart) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, nil
}
func (stubObjectStore) AbortMultipart(context.Context, string, string) error { return nil }

type stubVideos struct {
	videos       map[string]httpapi.VideoAccessInfo
	unlockTokens map[string]string
}

func (s *stubVideos) ResolveAccess(_ context.Context, ref string) (httpapi.VideoAccessInfo, bool, error) {
	v, ok := s.videos[ref]
	return v, ok, nil
}
func (s *stubVideos) VerifyUnlockToken(_ context.Context, videoUUID, token string) (bool, error) {
	return s.unlockTokens[videoUUID] != "" && s.unlockTokens[videoUUID] == token, nil
}

type stubFollowing struct{ pairs map[string]bool }

func (f stubFollowing) IsFollowing(_ context.Context, viewer, author string) (bool, error) {
	return f.pairs[viewer+"->"+author], nil
}

type auditSpy struct{ events []audit.Event }

func (a *auditSpy) Record(_ context.Context, ev audit.Event) error {
	a.events = append(a.events, ev)
	return nil
}

func TestTranscodeHTTPFlowAccessControlAndManifestsMongo(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	conn := mongoadapters.ForDatabase(db).Connection()

	var setups setupSink
	if err := transcode.RegisterSetups(transcode.SetupInputs{Setups: &setups}); err != nil {
		t.Fatalf("RegisterSetups: %v", err)
	}
	for _, p := range setups.items {
		if err := p.Ensure(ctx, conn); err != nil {
			t.Fatalf("setup %s: %v", p.ID, err)
		}
	}

	out, err := transcode.BindStore(transcode.StoreInputs{Database: conn})
	if err != nil {
		t.Fatalf("BindStore: %v", err)
	}

	clk := &testClock{now: time.Date(2026, 7, 1, 15, 0, 0, 0, time.UTC)}
	enqueuer := &memEnqueuer{}
	aud := &auditSpy{}
	vidUUID := "0194b200-0000-7000-8000-000000000001"
	videos := &stubVideos{
		videos: map[string]httpapi.VideoAccessInfo{
			vidUUID: {
				VideoUUID:         vidUUID,
				VideoID:           1001,
				ShortCode:         "DK1001",
				AuthorAccountID:   "acct-owner",
				AuthorUID:         10,
				CoCreatorIDs:      []string{"acct-cocreator"},
				Status:            "published",
				Visibility:        "password",
				AgeRating:         access.RatingAll,
				YouthPoolApproved: true,
				PartIDs:           []string{"1"},
			},
			"DK1001": {
				VideoUUID:         vidUUID,
				VideoID:           1001,
				ShortCode:         "DK1001",
				AuthorAccountID:   "acct-owner",
				AuthorUID:         10,
				CoCreatorIDs:      []string{"acct-cocreator"},
				Status:            "published",
				Visibility:        "password",
				AgeRating:         access.RatingAll,
				YouthPoolApproved: true,
				PartIDs:           []string{"1"},
			},
		},
		unlockTokens: map[string]string{vidUUID: "valid-unlock-token"},
	}

	owner := access.Principal{AccountID: "acct-owner", UID: 10}
	coCreator := access.Principal{AccountID: "acct-cocreator", UID: 11}
	stranger := access.Principal{AccountID: "acct-stranger", UID: 99}
	guard := &dynamicGuard{principal: &stranger}
	mux := &routeMux{mux: http.NewServeMux()}

	if err := transcode.RegisterHTTP(transcode.HTTPInputs{
		Store:     out.Store,
		Videos:    videos,
		Enqueuer:  enqueuer,
		Objects:   stubObjectStore{clk: clk},
		Guard:     guard,
		Responder: testResponder{},
		Following: stubFollowing{pairs: map[string]bool{}},
		Clock:     clk,
		Audit:     aud,
		Routes:    mux,
	}); err != nil {
		t.Fatalf("RegisterHTTP: %v", err)
	}

	doReq := func(method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
		var rdr io.Reader
		if body != "" {
			rdr = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, target, rdr).WithContext(ctx)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		mux.mux.ServeHTTP(rec, req)
		return rec
	}

	// 1. Stranger cannot trigger transcode (403 transcode.forbidden).
	res := doReq(http.MethodPost, "/api/v1/videos/"+vidUUID+"/parts/1/transcode", `{"sourceObjectKey":"uploads/v1.mp4"}`, nil)
	if res.Code != http.StatusForbidden || !strings.Contains(res.Body.String(), "transcode.forbidden") {
		t.Fatalf("stranger trigger expected 403, got %d %s", res.Code, res.Body.String())
	}

	// 2. Co-creator can trigger transcode; invalid sourceObjectKey rejected with 422.
	guard.principal = &coCreator
	res = doReq(http.MethodPost, "/api/v1/videos/"+vidUUID+"/parts/1/transcode", `{"sourceObjectKey":"../evil.mp4"}`, nil)
	if res.Code != http.StatusUnprocessableEntity || !strings.Contains(res.Body.String(), "transcode.invalid_input") {
		t.Fatalf("invalid source key expected 422, got %d %s", res.Code, res.Body.String())
	}
	res = doReq(http.MethodPost, "/api/v1/videos/"+vidUUID+"/parts/1/transcode", `{"sourceObjectKey":"uploads/raw/v1.mp4","codecs":["h264","hevc"],"maxHeight":1080}`, nil)
	if res.Code != http.StatusCreated || len(enqueuer.reqs) != 1 || enqueuer.reqs[0].Queue != jobs.QueueMedia || enqueuer.reqs[0].Kind != api.JobKindTranscode {
		t.Fatalf("co-creator trigger failed: code=%d body=%s enqueued=%+v", res.Code, res.Body.String(), enqueuer.reqs)
	}
	if len(aud.events) != 1 || aud.events[0].Action.String() != "transcode.job.trigger" {
		t.Fatalf("expected audit event transcode.job.trigger, got %+v", aud.events)
	}

	// 3. Owner lists transcode jobs.
	guard.principal = &owner
	res = doReq(http.MethodGet, "/api/v1/videos/"+vidUUID+"/transcode-jobs?partId=1", "", nil)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"total":1`) {
		t.Fatalf("list jobs failed: %d %s", res.Code, res.Body.String())
	}

	// Seed ready renditions doc.
	if err := out.Store.UpsertRenditions(ctx, api.VideoRenditions{
		VideoUUID:          vidUUID,
		PartID:             "1",
		HLSMasterKey:       "renditions/" + vidUUID + "/1/v1/master.m3u8",
		DASHManifestKey:    "renditions/" + vidUUID + "/1/v1/manifest.mpd",
		AudioOnlyHLSKey:    "renditions/" + vidUUID + "/1/v1/audio_only.m3u8",
		HDRPreserved:       true,
		LoudnessNormalized: true,
		AudioTracks:        []api.AudioTrackInfo{{Index: 0, Language: "eng", Title: "English", Codec: "aac", Channels: 2}},
		Renditions:         []api.RenditionInfo{{Name: "1080p60", Codec: "hevc", Width: 1920, Height: 1080, MaxFPS: 60, VideoKbps: 4875, AudioKbps: 192, HDR: true}},
		CandidateCovers: []api.CandidateCoverInfo{
			{Index: 0, AssetKey: "covers/" + vidUUID + "/1/candidate_0.webp", BlurHash: "LEHV6nWB2yk8pyo0adR*.7kCMdnj", Width: 1280, Height: 720},
		},
		Sprites: api.SpritesInfo{
			WebVTTKey:   "sprites/" + vidUUID + "/1/sprites.vtt",
			SpriteKeys:  []string{"sprites/" + vidUUID + "/1/sprite_0.webp"},
			ThumbWidth:  160,
			ThumbHeight: 90,
			IntervalSec: 2,
			CueCount:    12,
		},
		DurationSeconds: 24.0,
		UpdatedAt:       clk.Now().UnixMilli(),
	}); err != nil {
		t.Fatalf("UpsertRenditions: %v", err)
	}

	// 4. Password-protected playback-manifest & sprites: denied without token, allowed with X-Video-Access-Token.
	guard.principal = nil
	res = doReq(http.MethodGet, "/api/v1/videos/DK1001/playback-manifest", "", nil)
	if res.Code != http.StatusForbidden || !strings.Contains(res.Body.String(), "transcode.video_access_denied") {
		t.Fatalf("expected 403 without unlock token, got %d %s", res.Code, res.Body.String())
	}
	res = doReq(http.MethodGet, "/api/v1/videos/DK1001/playback-manifest", "", map[string]string{"X-Video-Access-Token": "valid-unlock-token"})
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "master.m3u8") || !strings.Contains(res.Body.String(), "manifest.mpd") || !strings.Contains(res.Body.String(), "audio_only.m3u8") || !strings.Contains(res.Body.String(), `"hdrPreserved":true`) {
		t.Fatalf("expected signed playback manifest with valid token, got %d %s", res.Code, res.Body.String())
	}
	res = doReq(http.MethodGet, "/api/v1/videos/DK1001/parts/1/sprites", "", map[string]string{"X-Video-Access-Token": "valid-unlock-token"})
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "sprites.vtt") || !strings.Contains(res.Body.String(), `"cueCount":12`) {
		t.Fatalf("expected signed sprites manifest, got %d %s", res.Code, res.Body.String())
	}

	// 5. Compliance block denies playback manifest for non-owner.
	guard.complianceDenied = true
	res = doReq(http.MethodGet, "/api/v1/videos/DK1001/playback-manifest", "", map[string]string{"X-Video-Access-Token": "valid-unlock-token"})
	if res.Code != http.StatusForbidden || !strings.Contains(res.Body.String(), "auth.age_restricted") {
		t.Fatalf("expected compliance 403, got %d %s", res.Code, res.Body.String())
	}
	guard.complianceDenied = false

	// 6. Owner lists candidate covers with signed URLs & BlurHash; stranger denied.
	guard.principal = &stranger
	res = doReq(http.MethodGet, "/api/v1/videos/"+vidUUID+"/candidate-covers", "", nil)
	if res.Code != http.StatusForbidden {
		t.Fatalf("stranger candidate covers expected 403, got %d", res.Code)
	}
	guard.principal = &owner
	res = doReq(http.MethodGet, "/api/v1/videos/"+vidUUID+"/candidate-covers", "", nil)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "candidate_0.webp") || !strings.Contains(res.Body.String(), "LEHV6nWB2yk8pyo0adR*.7kCMdnj") {
		t.Fatalf("owner candidate covers failed: %d %s", res.Code, res.Body.String())
	}
}

func TestTranscodeManifestOpenAPIAndLocalesParity(t *testing.T) {
	keys, err := locales.Catalog().Validate()
	if err != nil || len(keys) == 0 {
		t.Fatalf("locales.Catalog().Validate(): keys=%v err=%v", keys, err)
	}
	var manifest spi.Manifest
	if err := manifestfile.Read("extension.json", &manifest); err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	if manifest.Format != spi.NamedFormat || manifest.ID != "domains.transcode" {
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
