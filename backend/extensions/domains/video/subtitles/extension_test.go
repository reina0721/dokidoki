package subtitles_test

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
	"github.com/reina0721/dokidoki/backend/contracts/infra/asr"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/internal/httpapi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/internal/worker"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	"go.yaml.in/yaml/v3"
)

type testClock struct{ now time.Time }

func (c *testClock) Now() time.Time { return c.now }

type dynamicGuard struct{ principal *access.Principal }

func (g *dynamicGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.principal) }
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
func (g *dynamicGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(next)
}
func (g *dynamicGuard) CheckCompliance(_ http.ResponseWriter, _ *http.Request, _ *access.Principal, _ string, _ bool) (access.ComplianceDecision, bool) {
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

type schemaSink struct{ items []datastore.SchemaSpec }

func (s *schemaSink) AddSchema(p datastore.SchemaSpec) error {
	s.items = append(s.items, p)
	return nil
}

type handlerSink struct{ handlers map[string]jobs.HandlerSpec }

func (s *handlerSink) AddHandler(spec jobs.HandlerSpec) error {
	s.handlers[spec.ID] = spec
	return nil
}

type mediaSourceSink struct{ sources []media.Source }

func (s *mediaSourceSink) AddSource(src media.Source) error {
	s.sources = append(s.sources, src)
	return nil
}

type memEnqueuer struct {
	mu   sync.Mutex
	reqs []jobs.Request
}

func (e *memEnqueuer) Enqueue(_ context.Context, req jobs.Request) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.reqs = append(e.reqs, req)
	return "asr-job-" + strconv.Itoa(len(e.reqs)), nil
}
func (e *memEnqueuer) CancelByDedupe(context.Context, string) error { return nil }
func (e *memEnqueuer) GetStatus(context.Context, string) (jobs.Record, bool, error) {
	return jobs.Record{}, false, nil
}

type memObjectStore struct {
	mu      sync.Mutex
	objects map[string][]byte
	clk     *testClock
}

func (m *memObjectStore) DriverName() string { return "mem" }
func (m *memObjectStore) PutObject(_ context.Context, in objectstore.PutInput) (objectstore.ObjectInfo, error) {
	data, err := io.ReadAll(in.Body)
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objects[in.Key] = data
	return objectstore.ObjectInfo{Key: in.Key, Size: int64(len(data)), ContentType: in.ContentType}, nil
}
func (m *memObjectStore) GetObject(_ context.Context, in objectstore.GetInput) (objectstore.GetOutput, error) {
	m.mu.Lock()
	data, ok := m.objects[in.Key]
	m.mu.Unlock()
	if !ok {
		return objectstore.GetOutput{}, objectstore.ErrNotFound
	}
	return objectstore.GetOutput{
		Body:          io.NopCloser(bytes.NewReader(data)),
		Info:          objectstore.ObjectInfo{Key: in.Key, Size: int64(len(data))},
		ContentLength: int64(len(data)),
	}, nil
}
func (m *memObjectStore) HeadObject(_ context.Context, key string) (objectstore.ObjectInfo, error) {
	m.mu.Lock()
	data, ok := m.objects[key]
	m.mu.Unlock()
	if !ok {
		return objectstore.ObjectInfo{}, objectstore.ErrNotFound
	}
	return objectstore.ObjectInfo{Key: key, Size: int64(len(data))}, nil
}
func (m *memObjectStore) DeleteObject(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objects, key)
	return nil
}
func (m *memObjectStore) ListPrefix(context.Context, string, int, string) (objectstore.ListOutput, error) {
	return objectstore.ListOutput{}, nil
}
func (m *memObjectStore) PresignPut(context.Context, objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, nil
}
func (m *memObjectStore) PresignGet(_ context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{
		URL:       "https://cdn.example.test/signed/" + in.Key,
		Method:    http.MethodGet,
		ExpiresAt: m.clk.Now().Add(in.Expires),
	}, nil
}
func (m *memObjectStore) InitMultipart(context.Context, string, string) (objectstore.MultipartInit, error) {
	return objectstore.MultipartInit{}, nil
}
func (m *memObjectStore) PresignUploadPart(context.Context, string, string, int32, time.Duration) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, nil
}
func (m *memObjectStore) CompleteMultipart(context.Context, string, string, []objectstore.CompletedPart) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, nil
}
func (m *memObjectStore) AbortMultipart(context.Context, string, string) error { return nil }

type stubVideos struct{ videos map[string]httpapi.VideoAccessInfo }

func (s *stubVideos) ResolveAccess(_ context.Context, ref string) (httpapi.VideoAccessInfo, bool, error) {
	v, ok := s.videos[ref]
	return v, ok, nil
}
func (s *stubVideos) VerifyUnlockToken(context.Context, string, string) (bool, error) {
	return false, nil
}

type stubBlocking struct{ blockedUsers map[string]bool }

func (b stubBlocking) BlockRelations(_ context.Context, viewer, _ string, _ int64) (bool, bool, bool, error) {
	if b.blockedUsers[viewer] {
		return false, true, false, nil
	}
	return false, false, false, nil
}

type stubPermissions struct{ admins map[string]bool }

func (p stubPermissions) AllowedPermission(_ context.Context, principal access.Principal, perm string) (bool, error) {
	return perm == "admin.subtitles.moderate" && p.admins[principal.AccountID], nil
}

type spyReferences struct {
	mu       sync.Mutex
	attached []string
	detached []string
}

func (s *spyReferences) Attach(_ context.Context, _, purpose, entity, slot, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attached = append(s.attached, purpose+"|"+entity+"|"+slot+"|"+name)
	return nil
}
func (s *spyReferences) Mark(context.Context, string, string) error { return nil }
func (s *spyReferences) Detach(_ context.Context, _, purpose, entity, slot string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.detached = append(s.detached, purpose+"|"+entity+"|"+slot)
	return nil
}

type stubManifests struct{ summary worker.PlaybackManifestSummary }

func (m stubManifests) GetManifestSummary(_ context.Context, videoUUID, partID string) (worker.PlaybackManifestSummary, bool, error) {
	if m.summary.VideoUUID == videoUUID && m.summary.PartID == partID {
		return m.summary, true, nil
	}
	return worker.PlaybackManifestSummary{}, false, nil
}

type stubASR struct {
	gotAudioPath string
	gotLangHint  string
	result       asr.Result
}

func (a *stubASR) Transcribe(_ context.Context, req asr.Request) (asr.Result, error) {
	a.gotAudioPath = req.AudioPath
	a.gotLangHint = req.LanguageHint
	if _, err := os.Stat(req.AudioPath); err != nil {
		return asr.Result{}, err
	}
	return a.result, nil
}

type auditSpy struct{ events []audit.Event }

func (a *auditSpy) Record(_ context.Context, ev audit.Event) error {
	a.events = append(a.events, ev)
	return nil
}

func TestSubtitlesEndToEndCrowdsourceASRAndAssetUses(t *testing.T) {
	ctx := context.Background()

	var schemas schemaSink
	if err := subtitles.RegisterSetups(subtitles.SetupInputs{Schemas: &schemas}); err != nil {
		t.Fatalf("RegisterSetups: %v", err)
	}
	ds := datastoretest.NewStore(t, "domains.subtitles", schemas.items...)

	refs := &spyReferences{}
	st, err := subtitles.BindStore(subtitles.StoreInputs{
		Store:      ds,
		References: refs,
	})
	if err != nil {
		t.Fatalf("BindStore: %v", err)
	}

	clk := &testClock{now: time.Date(2026, 7, 2, 10, 0, 0, 0, time.UTC)}
	objects := &memObjectStore{objects: map[string][]byte{}, clk: clk}
	enqueuer := &memEnqueuer{}
	aud := &auditSpy{}
	vidUUID := "0194c100-0000-7000-8000-000000000001"
	videos := &stubVideos{
		videos: map[string]httpapi.VideoAccessInfo{
			vidUUID: {
				VideoUUID:         vidUUID,
				VideoID:           2002,
				ShortCode:         "DK2002",
				AuthorAccountID:   "acct-author",
				AuthorUID:         20,
				Status:            "published",
				Visibility:        "public",
				AgeRating:         access.RatingAll,
				YouthPoolApproved: true,
				PartIDs:           []string{"1"},
				PartLinks:         map[string]string{"1": "uploads/" + vidUUID + "/part1.mp4"},
			},
			"DK2002": {
				VideoUUID:         vidUUID,
				VideoID:           2002,
				ShortCode:         "DK2002",
				AuthorAccountID:   "acct-author",
				AuthorUID:         20,
				Status:            "published",
				Visibility:        "public",
				AgeRating:         access.RatingAll,
				YouthPoolApproved: true,
				PartIDs:           []string{"1"},
				PartLinks:         map[string]string{"1": "uploads/" + vidUUID + "/part1.mp4"},
			},
		},
	}

	author := access.Principal{AccountID: "acct-author", UID: 20}
	contributor := access.Principal{AccountID: "acct-contrib", UID: 21}
	blockedUser := access.Principal{AccountID: "acct-blocked", UID: 22}
	moderator := access.Principal{AccountID: "acct-mod", UID: 23}
	guard := &dynamicGuard{principal: &author}
	mux := &routeMux{mux: http.NewServeMux()}

	if err := subtitles.RegisterHTTP(subtitles.HTTPInputs{
		Store:       st,
		Videos:      videos,
		Objects:     objects,
		Enqueuer:    enqueuer,
		Guard:       guard,
		Responder:   testResponder{},
		Blocking:    stubBlocking{blockedUsers: map[string]bool{blockedUser.AccountID: true}},
		Permissions: stubPermissions{admins: map[string]bool{moderator.AccountID: true}},
		Audit:       aud,
		Clock:       clk,
		Routes:      mux,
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

	// 1. Author uploads ASS track with XSS attempt -> sanitized WebVTT + preserved raw ASS + attached asset refs.
	rawASS := "[Script Info]\nScriptType: v4.00+\n\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:01.00,0:00:03.00,Default,,0,0,0,,Hello <script>bad()</script>ASS\n"
	res := doReq(http.MethodPost, "/api/v1/videos/DK2002/parts/1/subtitles", map[string]any{
		"language": "en",
		"label":    "English (ASS)",
		"format":   "ass",
		"content":  rawASS,
	})
	if res.Code != http.StatusCreated {
		t.Fatalf("author upload ASS failed: %d %s", res.Code, res.Body.String())
	}
	var authorTrack struct {
		Data httpapi.SubtitleData `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &authorTrack); err != nil {
		t.Fatalf("decode author upload: %v", err)
	}
	if authorTrack.Data.Format != api.FormatASS || authorTrack.Data.Source != api.SourceAuthor || authorTrack.Data.CueCount != 1 {
		t.Fatalf("unexpected author track: %+v", authorTrack.Data)
	}
	if len(refs.attached) != 2 {
		t.Fatalf("expected 2 attached asset references (raw + vtt), got %v", refs.attached)
	}
	vttObjKey := "subtitles/" + vidUUID + "/1/" + authorTrack.Data.SubtitleID + ".vtt"
	if !strings.Contains(string(objects.objects[vttObjKey]), "Hello ASS") || strings.Contains(string(objects.objects[vttObjKey]), "<script") {
		t.Fatalf("unexpected converted WebVTT in objectstore: %s", string(objects.objects[vttObjKey]))
	}

	// 2. Blocked user cannot submit crowd-sourced subtitle (403 subtitles.blocked).
	guard.principal = &blockedUser
	res = doReq(http.MethodPost, "/api/v1/videos/DK2002/parts/1/subtitle-submissions", map[string]any{
		"language": "ja",
		"label":    "Japanese",
		"format":   "srt",
		"content":  "1\n00:00:01,000 --> 00:00:02,000\nKonnichiwa\n",
	})
	if res.Code != http.StatusForbidden || !strings.Contains(res.Body.String(), "subtitles.blocked") {
		t.Fatalf("expected 403 subtitles.blocked, got %d %s", res.Code, res.Body.String())
	}

	// 3. Contributor submits two crowd-sourced SRT tracks (one to approve, one to reject).
	guard.principal = &contributor
	res = doReq(http.MethodPost, "/api/v1/videos/DK2002/parts/1/subtitle-submissions", map[string]any{
		"language": "zh-Hans",
		"label":    "Simplified Chinese",
		"format":   "srt",
		"content":  "1\n00:00:00,500 --> 00:00:02,500\nTranslated line one\n",
		"note":     "Community translation",
	})
	if res.Code != http.StatusCreated {
		t.Fatalf("contributor submit #1 failed: %d %s", res.Code, res.Body.String())
	}
	var subm1 struct {
		Data httpapi.SubmissionData `json:"data"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &subm1)

	res = doReq(http.MethodPost, "/api/v1/videos/DK2002/parts/1/subtitle-submissions", map[string]any{
		"language": "ja",
		"label":    "Japanese Draft",
		"format":   "vtt",
		"content":  "WEBVTT\n\n00:00:01.000 --> 00:00:03.000\nDraft text\n",
	})
	if res.Code != http.StatusCreated {
		t.Fatalf("contributor submit #2 failed: %d %s", res.Code, res.Body.String())
	}
	var subm2 struct {
		Data httpapi.SubmissionData `json:"data"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &subm2)

	// 4. Author lists submissions, approves #1 transactionally, and rejects #2 with reviewNote.
	guard.principal = &author
	res = doReq(http.MethodGet, "/api/v1/videos/"+vidUUID+"/subtitle-submissions?status=pending", nil)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"total":2`) {
		t.Fatalf("list pending submissions failed: %d %s", res.Code, res.Body.String())
	}

	res = doReq(http.MethodPost, "/api/v1/videos/"+vidUUID+"/subtitle-submissions/"+subm1.Data.SubmissionID+"/approve", map[string]any{
		"reviewNote": "Great timing!",
	})
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"status":"approved"`) || !strings.Contains(res.Body.String(), `"source":"crowd"`) {
		t.Fatalf("approve submission failed: %d %s", res.Code, res.Body.String())
	}
	// Re-approving same submission returns 409 subtitles.submission_not_pending.
	res = doReq(http.MethodPost, "/api/v1/videos/"+vidUUID+"/subtitle-submissions/"+subm1.Data.SubmissionID+"/approve", map[string]any{})
	if res.Code != http.StatusConflict || !strings.Contains(res.Body.String(), "subtitles.submission_not_pending") {
		t.Fatalf("duplicate approve expected 409, got %d %s", res.Code, res.Body.String())
	}

	res = doReq(http.MethodPost, "/api/v1/videos/"+vidUUID+"/subtitle-submissions/"+subm2.Data.SubmissionID+"/reject", map[string]any{
		"reviewNote": "Timing offset needs work",
	})
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"status":"rejected"`) {
		t.Fatalf("reject submission failed: %d %s", res.Code, res.Body.String())
	}

	// 5. Trigger ASR job -> execute subtitles.asr worker -> persists source:"asr" track!
	res = doReq(http.MethodPost, "/api/v1/videos/"+vidUUID+"/parts/1/asr-subtitles", map[string]any{
		"languageHint": "en",
		"label":        "English (Auto)",
	})
	if res.Code != http.StatusCreated || len(enqueuer.reqs) != 1 || enqueuer.reqs[0].Queue != jobs.QueueMedia || enqueuer.reqs[0].Kind != api.JobKindASR {
		t.Fatalf("trigger ASR failed: %d %s reqs=%+v", res.Code, res.Body.String(), enqueuer.reqs)
	}

	audioKey := "renditions/" + vidUUID + "/1/v1/audio_only.m3u8"
	sourceMediaKey := "uploads/" + vidUUID + "/part1.mp4"
	objects.objects[audioKey] = []byte("#EXTM3U\n#EXT-X-VERSION:7\n")
	objects.objects[sourceMediaKey] = []byte("ftypisom-real-binary-media-payload")
	asrEngine := &stubASR{
		result: asr.Result{
			Language: "en",
			WebVTT:   "WEBVTT\n\n00:00:00.000 --> 00:00:02.000\nTranscribed speech <script>x</script>ready.\n",
		},
	}
	handlers := &handlerSink{handlers: map[string]jobs.HandlerSpec{}}
	if err := subtitles.RegisterWorker(subtitles.WorkerInputs{
		Store:   st,
		Objects: objects,
		ASR:     asrEngine,
		Manifests: stubManifests{summary: worker.PlaybackManifestSummary{
			VideoUUID:    vidUUID,
			PartID:       "1",
			Status:       "ready",
			AudioOnlyKey: audioKey,
		}},
		Clock:    clk,
		Handlers: handlers,
	}); err != nil {
		t.Fatalf("RegisterWorker: %v", err)
	}
	if err := handlers.handlers[api.JobKindASR].Handle(ctx, jobs.JobContext{
		JobID:   "asr-job-1",
		Queue:   jobs.QueueMedia,
		Kind:    api.JobKindASR,
		Payload: enqueuer.reqs[0].Payload,
	}); err != nil {
		t.Fatalf("ASR worker Handle failed: %v", err)
	}
	if asrEngine.gotLangHint != "en" || strings.HasSuffix(asrEngine.gotAudioPath, ".m3u8") || !strings.HasSuffix(asrEngine.gotAudioPath, "part1.mp4") {
		t.Fatalf("ASR must skip .m3u8 playlist and use binary source media, got path=%q lang=%q", asrEngine.gotAudioPath, asrEngine.gotLangHint)
	}

	// 6. Anonymous viewer lists all 3 active tracks (author ASS + crowd SRT + ASR VTT) with signed URLs!
	guard.principal = nil
	res = doReq(http.MethodGet, "/api/v1/videos/DK2002/parts/1/subtitles", nil)
	if res.Code != http.StatusOK {
		t.Fatalf("list subtitles failed: %d %s", res.Code, res.Body.String())
	}
	var listResp struct {
		Data []httpapi.SubtitleData `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list subtitles: %v", err)
	}
	if len(listResp.Data) != 3 {
		t.Fatalf("expected 3 active subtitle tracks (author+crowd+asr), got %d: %+v", len(listResp.Data), listResp.Data)
	}

	// 7. Verify domains.subtitles.assets scans active subtitle & submission asset fingerprints!
	assetSink := &mediaSourceSink{}
	if err := subtitles.RegisterAssetUses(subtitles.AssetUseInputs{Store: ds, Out: assetSink}); err != nil {
		t.Fatalf("RegisterAssetUses: %v", err)
	}
	if len(assetSink.sources) != 1 || assetSink.sources[0].ID != "subtitles" {
		t.Fatalf("unexpected asset sources: %+v", assetSink.sources)
	}
	var uses []media.Use
	if err := assetSink.sources[0].Reader.AssetUses(ctx, 16, func(page media.Page) error {
		uses = append(uses, page.Uses...)
		return nil
	}); err != nil {
		t.Fatalf("AssetUses scan failed: %v", err)
	}
	if len(uses) < 5 {
		t.Fatalf("expected >=5 asset use fingerprints across subtitles and submissions, got %d", len(uses))
	}

	// 8. Moderator with admin.subtitles.moderate can delete subtitle track + detach refs + emit audit.
	guard.principal = &moderator
	res = doReq(http.MethodDelete, "/api/v1/videos/DK2002/subtitles/"+authorTrack.Data.SubtitleID, nil)
	if res.Code != http.StatusNoContent {
		t.Fatalf("moderator delete failed: %d %s", res.Code, res.Body.String())
	}
	if len(refs.detached) != 2 {
		t.Fatalf("expected 2 detached asset references, got %v", refs.detached)
	}

	// Verify audit trail captured approve, reject, asr.trigger, and delete.
	actions := map[string]bool{}
	for _, ev := range aud.events {
		actions[ev.Action.String()] = true
	}
	for _, want := range []string{"subtitles.submission.approve", "subtitles.submission.reject", "subtitles.asr.trigger", "subtitles.delete"} {
		if !actions[want] {
			t.Errorf("missing expected audit action %q in %v", want, actions)
		}
	}
}

func TestSubtitlesManifestOpenAPIAndLocalesParity(t *testing.T) {
	keys, err := locales.Catalog().Validate()
	if err != nil || len(keys) == 0 {
		t.Fatalf("locales.Catalog().Validate(): keys=%v err=%v", keys, err)
	}
	var manifest spi.Manifest
	if err := manifestfile.Read("extension.json", &manifest); err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	if manifest.Format != spi.NamedFormat || manifest.ID != "domains.subtitles" {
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
