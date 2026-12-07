package dataexport_test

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
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/internal/archive"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	yekazip "github.com/yeka/zip"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.yaml.in/yaml/v3"
)

type testClock struct{ now time.Time }

func (c *testClock) Now() time.Time { return c.now }

type dynamicGuard struct{ principal access.Principal }

func (g *dynamicGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		next(w, r, g.principal)
	}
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

func (testResponder) Created(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m}) // Test response writer never fails on memory recorder.
}

func (testResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (testResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if spec.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(spec.RetryAfter))
	}
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{ // Test response writer never fails on memory recorder.
		Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message, Params: spec.Params, Details: spec.Details},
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

func (s *setupSink) AddSetup(p docconn.Preparation) error {
	s.items = append(s.items, p)
	return nil
}

type handlerSink struct{ handlers map[string]jobs.HandlerSpec }

func (s *handlerSink) AddHandler(spec jobs.HandlerSpec) error {
	s.handlers[spec.ID] = spec
	return nil
}

type scheduleSink struct{ schedules map[string]jobs.ScheduleSpec }

func (s *scheduleSink) AddSchedule(spec jobs.ScheduleSpec) error {
	s.schedules[spec.ID] = spec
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
	return "job-" + strconv.Itoa(len(e.reqs)), nil
}

func (e *memEnqueuer) CancelByDedupe(context.Context, string) error { return nil }
func (e *memEnqueuer) GetStatus(context.Context, string) (jobs.Record, bool, error) {
	return jobs.Record{}, false, nil
}

type memObjectStore struct {
	mu           sync.Mutex
	objects      map[string][]byte
	lastPresign  objectstore.PresignInput
	deletedKeys  []string
	clk          *testClock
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
	if _, ok := m.objects[key]; !ok {
		return objectstore.ErrNotFound
	}
	delete(m.objects, key)
	m.deletedKeys = append(m.deletedKeys, key)
	return nil
}

func (m *memObjectStore) ListPrefix(context.Context, string, int, string) (objectstore.ListOutput, error) {
	return objectstore.ListOutput{}, nil
}

func (m *memObjectStore) PresignPut(context.Context, objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, nil
}

func (m *memObjectStore) PresignGet(_ context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastPresign = in
	return objectstore.PresignGrant{
		URL:       "https://storage.example.test/signed/" + in.Key,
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

type auditSpy struct{ events []audit.Event }

func (a *auditSpy) Record(_ context.Context, ev audit.Event) error {
	a.events = append(a.events, ev)
	return nil
}

func TestDataExportExtensionEndToEndAES256ZipAndExpirationMongo(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	conn := mongoadapters.ForDatabase(db).Connection()

	var setups setupSink
	if err := dataexport.RegisterSetups(dataexport.SetupInputs{Setups: &setups}); err != nil {
		t.Fatalf("RegisterSetups: %v", err)
	}
	for _, prep := range setups.items {
		if err := prep.Ensure(ctx, conn); err != nil {
			t.Fatalf("setup %s: %v", prep.ID, err)
		}
	}

	clk := &testClock{now: time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)}
	st, err := dataexport.BindStore(dataexport.StoreInputs{Database: conn, Clock: clk})
	if err != nil {
		t.Fatalf("BindStore: %v", err)
	}

	objects := &memObjectStore{objects: map[string][]byte{}, clk: clk}
	enqueuer := &memEnqueuer{}
	aud := &auditSpy{}
	owner := access.Principal{AccountID: "0194a1b2-0000-7000-8000-000000000202", UID: 202}
	guard := &dynamicGuard{principal: owner}
	routes := &routeMux{mux: http.NewServeMux()}

	if err := dataexport.BindHTTP(dataexport.HTTPInputs{
		Decisions: guard,
		Responder: testResponder{},
		Store:     st,
		Enqueuer:  enqueuer,
		Objects:   objects,
		Audit:     aud,
		Clock:     clk,
		Routes:    routes,
	}); err != nil {
		t.Fatalf("BindHTTP: %v", err)
	}

	sources := dataexport.NewSources()
	if err := sources.AddExportSource(content.ExportSource{
		ID:       "compliance",
		Filename: "compliance.json",
		Export: func(_ context.Context, accountID string) ([]byte, error) {
			return json.Marshal(map[string]any{"accountId": accountID, "verified": true})
		},
	}); err != nil {
		t.Fatalf("AddExportSource compliance: %v", err)
	}
	if err := sources.AddExportSource(content.ExportSource{
		ID:       "profile",
		Filename: "profile.json",
		Export: func(_ context.Context, accountID string) ([]byte, error) {
			return json.Marshal(map[string]any{"accountId": accountID, "nickname": "DokiUser"})
		},
	}); err != nil {
		t.Fatalf("AddExportSource profile: %v", err)
	}

	handlers := &handlerSink{handlers: map[string]jobs.HandlerSpec{}}
	schedules := &scheduleSink{schedules: map[string]jobs.ScheduleSpec{}}
	if err := dataexport.RegisterWorker(dataexport.WorkerInputs{
		Sources:   sources,
		Store:     st,
		Objects:   objects,
		Clock:     clk,
		Handlers:  handlers,
		Schedules: schedules,
	}); err != nil {
		t.Fatalf("RegisterWorker: %v", err)
	}
	if _, ok := handlers.handlers["dataexport.package"]; !ok {
		t.Fatal("missing dataexport.package handler")
	}
	if _, ok := handlers.handlers["dataexport.expire-cleanup"]; !ok {
		t.Fatal("missing dataexport.expire-cleanup handler")
	}
	if sched, ok := schedules.schedules["dataexport.expire-sweep"]; !ok || sched.Interval != time.Hour {
		t.Fatalf("unexpected expire-sweep schedule: %+v ok=%v", sched, ok)
	}

	send := func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil).WithContext(ctx)
		rec := httptest.NewRecorder()
		routes.mux.ServeHTTP(rec, req)
		return rec
	}

	// 1. POST /api/v1/me/data-exports returns 201 + 20-char one-time password + Cache-Control: no-store
	res := send(http.MethodPost, "/api/v1/me/data-exports")
	if res.Code != http.StatusCreated || res.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("POST data-exports: %d cc=%q body=%s", res.Code, res.Header().Get("Cache-Control"), res.Body.String())
	}
	var createEnv struct {
		Data struct {
			ExportID        string `json:"exportId"`
			Status          string `json:"status"`
			ArchivePassword string `json:"archivePassword"`
			RequestedAt     string `json:"requestedAt"`
		} `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &createEnv); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	exportID := createEnv.Data.ExportID
	password := createEnv.Data.ArchivePassword
	if exportID == "" || createEnv.Data.Status != "queued" || len(password) != 20 {
		t.Fatalf("unexpected create payload: %+v", createEnv.Data)
	}

	// Raw password MUST NOT exist anywhere in MongoDB user-data-exports document!
	var rawDoc bson.M
	if err := db.Collection("user-data-exports").FindOne(ctx, bson.M{"exportId": exportID}).Decode(&rawDoc); err != nil {
		t.Fatalf("read Mongo export doc: %v", err)
	}
	docJSON, _ := json.Marshal(rawDoc)
	if strings.Contains(string(docJSON), password) {
		t.Fatalf("raw archive password persisted in MongoDB document: %s", string(docJSON))
	}

	// 2. Immediate second request rejected by 24h cooldown (429 + Retry-After)
	res = send(http.MethodPost, "/api/v1/me/data-exports")
	if res.Code != http.StatusTooManyRequests || res.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 cooldown with Retry-After, got %d ra=%q body=%s", res.Code, res.Header().Get("Retry-After"), res.Body.String())
	}

	// 3. GET /api/v1/me/data-exports lists export without returning raw password
	res = send(http.MethodGet, "/api/v1/me/data-exports")
	if res.Code != http.StatusOK || strings.Contains(res.Body.String(), password) || !strings.Contains(res.Body.String(), exportID) {
		t.Fatalf("GET data-exports: %d body=%s", res.Code, res.Body.String())
	}

	// 4. Download while queued returns 409 dataexport.not_ready
	res = send(http.MethodGet, "/api/v1/me/data-exports/"+exportID+"/download")
	if res.Code != http.StatusConflict || !strings.Contains(res.Body.String(), "dataexport.not_ready") {
		t.Fatalf("download while queued: %d body=%s", res.Code, res.Body.String())
	}

	// 5. Run async dataexport.package worker job
	if len(enqueuer.reqs) != 1 || enqueuer.reqs[0].Queue != jobs.QueueGeneral || enqueuer.reqs[0].Kind != "dataexport.package" {
		t.Fatalf("unexpected enqueued jobs: %+v", enqueuer.reqs)
	}
	var progress []int
	if err := handlers.handlers["dataexport.package"].Handle(ctx, jobs.JobContext{
		JobID:   "job-1",
		Queue:   jobs.QueueGeneral,
		Kind:    "dataexport.package",
		Attempt: 1,
		Payload: enqueuer.reqs[0].Payload,
		Heartbeat: func(_ context.Context, pct int, _ string) error {
			progress = append(progress, pct)
			return nil
		},
	}); err != nil {
		t.Fatalf("dataexport.package Handle: %v", err)
	}
	if len(progress) == 0 || progress[len(progress)-1] != 100 {
		t.Fatalf("expected progress heartbeats reaching 100, got %v", progress)
	}

	// 6. Verify AES-256 encrypted ZIP uploaded under data-exports/<accountId>/<exportId>.zip and decrypt with yeka/zip!
	expectedKey := "data-exports/" + owner.AccountID + "/" + exportID + ".zip"
	zipBytes, ok := objects.objects[expectedKey]
	if !ok || len(zipBytes) == 0 {
		t.Fatalf("expected uploaded archive at %q", expectedKey)
	}
	zr, err := yekazip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("open uploaded zip: %v", err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		if !f.IsEncrypted() {
			t.Fatalf("uploaded entry %q not encrypted", f.Name)
		}
		f.SetPassword(password)
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("decrypt entry %q: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close() // Closing verified archive reader in test.
		if err != nil {
			t.Fatalf("read decrypted entry %q: %v", f.Name, err)
		}
		files[f.Name] = b
	}
	var mf archive.Manifest
	if err := json.Unmarshal(files["manifest.json"], &mf); err != nil || mf.ExportID != exportID || len(mf.Files) != 2 {
		t.Fatalf("unexpected decrypted manifest: %+v err=%v", mf, err)
	}
	if !strings.Contains(string(files["compliance.json"]), `"verified":true`) || !strings.Contains(string(files["profile.json"]), `"nickname":"DokiUser"`) {
		t.Fatalf("unexpected decrypted source files: %s | %s", files["compliance.json"], files["profile.json"])
	}

	// 7. Other user cannot download (404 dataexport.not_found)
	guard.principal = access.Principal{AccountID: "0194a1b2-0000-7000-8000-000000000999", UID: 999}
	res = send(http.MethodGet, "/api/v1/me/data-exports/"+exportID+"/download")
	if res.Code != http.StatusNotFound {
		t.Fatalf("other user download expected 404, got %d body=%s", res.Code, res.Body.String())
	}

	// 8. Owner downloads -> 200 with 5-minute presigned URL & Content-Disposition & Cache-Control: no-store
	guard.principal = owner
	res = send(http.MethodGet, "/api/v1/me/data-exports/"+exportID+"/download")
	if res.Code != http.StatusOK || res.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("owner download: %d cc=%q body=%s", res.Code, res.Header().Get("Cache-Control"), res.Body.String())
	}
	if objects.lastPresign.Expires != 5*time.Minute ||
		objects.lastPresign.ContentDisposition != `attachment; filename="dokidoki-export-`+exportID+`.zip"` {
		t.Fatalf("unexpected presign input: %+v", objects.lastPresign)
	}

	// 9. Advance clock past 7d -> download returns 410 dataexport.expired, expire-cleanup deletes object & marks expired
	clk.now = clk.now.Add(7*24*time.Hour + time.Minute)
	res = send(http.MethodGet, "/api/v1/me/data-exports/"+exportID+"/download")
	if res.Code != http.StatusGone || !strings.Contains(res.Body.String(), "dataexport.expired") {
		t.Fatalf("expired download expected 410, got %d body=%s", res.Code, res.Body.String())
	}
	if err := handlers.handlers["dataexport.expire-cleanup"].Handle(ctx, jobs.JobContext{
		JobID: "job-cleanup-1",
		Queue: jobs.QueueGeneral,
		Kind:  "dataexport.expire-cleanup",
	}); err != nil {
		t.Fatalf("expire-cleanup Handle: %v", err)
	}
	if _, stillPresent := objects.objects[expectedKey]; stillPresent {
		t.Fatalf("expected expired object %q to be deleted from objectstore", expectedKey)
	}
	rec, found, err := st.FindByID(ctx, exportID)
	if err != nil || !found || rec.Status != "expired" {
		t.Fatalf("expected status expired after sweep, got %+v found=%v err=%v", rec, found, err)
	}
}

func TestDataExportManifestOpenAPIAndLocalesParity(t *testing.T) {
	keys, err := locales.Catalog().Validate()
	if err != nil || len(keys) == 0 {
		t.Fatalf("locales.Catalog().Validate(): keys=%v err=%v", keys, err)
	}
	var manifest spi.Manifest
	if err := manifestfile.Read("extension.json", &manifest); err != nil {
		t.Fatalf("parse extension.json: %v", err)
	}
	declared := map[string]bool{}
	for _, u := range manifest.Units {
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
