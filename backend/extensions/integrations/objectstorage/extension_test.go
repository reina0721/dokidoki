package objectstorage_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type unitRecorder struct {
	units []host.Unit
}

func (r *unitRecorder) Add(u host.Unit) error {
	r.units = append(r.units, u)
	return nil
}

func TestBindLocalLifecycleOpensAndClosesRootInHost(t *testing.T) {
	rootDir := t.TempDir()
	cfg, err := objectstorage.Load(t.Context(), configport.Values{
		"OBJECT_STORAGE_DRIVER":          "local",
		"OBJECT_STORAGE_LOCAL_ROOT":      rootDir,
		"OBJECT_STORAGE_PUBLIC_BASE_URL": "https://cdn.example.test",
		"OBJECT_STORAGE_SIGNING_SECRET":  "test-signing-key",
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	var rec unitRecorder
	ports, err := objectstorage.Bind(objectstorage.Inputs{
		Units:    &rec,
		Settings: cfg,
		HTTP:     &http.Client{},
	})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if len(rec.units) != 1 {
		t.Fatalf("expected 1 lifecycle unit, got %d", len(rec.units))
	}

	// Before Init, root must NOT be opened yet (thin entry invariant).
	if _, err := ports.Store.HeadObject(t.Context(), "before/init"); !errors.Is(err, objectstore.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable before host Init, got %v", err)
	}

	app, err := host.New(host.Plan{Units: rec.units}, host.Options{ShutdownTimeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}

	// After Init, storage and local token verification work.
	grant, err := ports.Store.PresignPut(t.Context(), objectstore.PresignInput{
		Key:         "clips/a.txt",
		Expires:     time.Minute,
		ContentType: "text/plain",
	})
	if err != nil {
		t.Fatalf("PresignPut: %v", err)
	}
	token := strings.TrimPrefix(grant.URL, "https://cdn.example.test/api/v1/media/direct/")
	if _, n, err := ports.LocalTokens.VerifyAndWriteUpload(t.Context(), token, strings.NewReader("hello"), 5); err != nil || n != 5 {
		t.Fatalf("VerifyAndWriteUpload: n=%d err=%v", n, err)
	}

	if err := app.Stop(context.Background()); err != nil {
		t.Fatalf("app.Stop: %v", err)
	}
	// After Stop, os.Root is closed so further calls return ErrUnavailable.
	if _, err := ports.Store.HeadObject(t.Context(), "clips/a.txt"); !errors.Is(err, objectstore.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable after Stop, got %v", err)
	}
}

func TestBindRemoteDriverProvidesNonNilLocalTokens(t *testing.T) {
	cfg, err := objectstorage.Load(t.Context(), configport.Values{
		"OBJECT_STORAGE_DRIVER": "s3",
		"OBJECT_STORAGE_BUCKET": "my-bucket",
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var rec unitRecorder
	ports, err := objectstorage.Bind(objectstorage.Inputs{
		Units:    &rec,
		Settings: cfg,
		HTTP:     &http.Client{},
	})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if ports.Store == nil || ports.LocalTokens == nil {
		t.Fatalf("expected non-nil Store and LocalTokens ports")
	}
	if _, err := ports.LocalTokens.VerifyToken("any", time.Now()); !errors.Is(err, objectstore.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable for local tokens on remote driver, got %v", err)
	}
}

type fakeRouter struct {
	mu   sync.RWMutex
	top  storage.Topology
	subs map[int]func(storage.Topology)
	next int
}

func newFakeRouter(top storage.Topology) *fakeRouter {
	return &fakeRouter{top: top.Clone(), subs: map[int]func(storage.Topology){}}
}

func (r *fakeRouter) ClusterMode() storage.ClusterMode {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.top.ClusterMode == "" {
		return storage.ClusterSingleNode
	}
	return r.top.ClusterMode
}

func (r *fakeRouter) Snapshot() storage.Topology {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.top.Clone()
}

func (r *fakeRouter) Subscribe(fn func(storage.Topology)) func() {
	r.mu.Lock()
	r.next++
	id := r.next
	r.subs[id] = fn
	r.mu.Unlock()
	return func() {
		r.mu.Lock()
		delete(r.subs, id)
		r.mu.Unlock()
	}
}

func (r *fakeRouter) Update(top storage.Topology) {
	r.mu.Lock()
	r.top = top.Clone()
	fns := make([]func(storage.Topology), 0, len(r.subs))
	for _, fn := range r.subs {
		fns = append(fns, fn)
	}
	r.mu.Unlock()
	for _, fn := range fns {
		fn(top.Clone())
	}
}

func (r *fakeRouter) ResolveRole(role string) (storage.Endpoint, bool) {
	return r.Snapshot().ResolveRole(role)
}

func (r *fakeRouter) ResolveExtension(manifestID, group string, supported ...storage.EngineKind) (storage.Endpoint, error) {
	return r.Snapshot().ResolveExtension(manifestID, group, supported...)
}

func (r *fakeRouter) StoresByKind(kind storage.EngineKind) []storage.Endpoint {
	return r.Snapshot().StoresByKind(kind)
}

func (r *fakeRouter) RedactedView() storage.TopologyView {
	return r.Snapshot().RedactedView()
}

type proberSink struct {
	probers map[string]storage.EndpointProber
}

func (s *proberSink) AddProber(p storage.EndpointProber) error {
	if s.probers == nil {
		s.probers = map[string]storage.EndpointProber{}
	}
	s.probers[p.ID] = p
	return nil
}

type slotReporterSink struct {
	reporters map[string]storage.SlotStatusReporter
}

func (s *slotReporterSink) AddSlotReporter(rep storage.SlotStatusReporter) error {
	if s.reporters == nil {
		s.reporters = map[string]storage.SlotStatusReporter{}
	}
	s.reporters[rep.ID] = rep
	return nil
}

func TestZeroConfigDefaultCreatesBlobsDirAndAutoSignsTokens(t *testing.T) {
	workDir := t.TempDir()
	t.Chdir(workDir)

	cfg, err := objectstorage.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var rec unitRecorder
	var repSink slotReporterSink
	ports, err := objectstorage.Bind(objectstorage.Inputs{
		Units:         &rec,
		Settings:      cfg,
		HTTP:          &http.Client{},
		SlotReporters: &repSink,
	})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}

	app, err := host.New(host.Plan{Units: rec.units}, host.Options{ShutdownTimeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}
	defer func() { _ = app.Stop(context.Background()) }()

	if _, err := os.Stat(filepath.Join(workDir, "data", "blobs")); err != nil {
		t.Fatalf("expected ./data/blobs directory created on Open: %v", err)
	}
	grant, err := ports.Store.PresignPut(t.Context(), objectstore.PresignInput{
		Key:         "zero/hello.txt",
		Expires:     time.Minute,
		ContentType: "text/plain",
	})
	if err != nil {
		t.Fatalf("PresignPut zero-config: %v", err)
	}
	token := strings.TrimPrefix(grant.URL, "/api/v1/media/direct/")
	if _, n, err := ports.LocalTokens.VerifyAndWriteUpload(t.Context(), token, strings.NewReader("world"), 5); err != nil || n != 5 {
		t.Fatalf("VerifyAndWriteUpload: n=%d err=%v", n, err)
	}
	statuses := repSink.reporters["objectstorage"].Report()
	if len(statuses) != 1 || statuses[0].Driver != "local" || statuses[0].ActiveGeneration != 1 {
		t.Fatalf("unexpected slot status: %+v", statuses)
	}
}

func TestHotSwapAndProbers(t *testing.T) {
	dirA := filepath.Join(t.TempDir(), "a")
	dirB := filepath.Join(t.TempDir(), "b")

	var s3HeadCount, s3PutCount atomic.Int32
	s3Srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodHead && r.URL.Path == "/media-bucket":
			s3HeadCount.Add(1)
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPut && r.URL.Path == "/media-bucket/clips/remote.txt":
			s3PutCount.Add(1)
			w.Header().Set("ETag", `"remote-etag"`)
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer s3Srv.Close()

	router := newFakeRouter(storage.Topology{
		Version: 1,
		Stores: map[string]storage.Endpoint{
			"blob_a": {
				ID:       "blob_a",
				Driver:   "local",
				Kind:     storage.KindBlob,
				Locality: storage.LocalityEmbeddedLocal,
				Path:     dirA,
			},
		},
		Bindings: storage.Bindings{Blob: "blob_a"},
	})

	cfg, err := objectstorage.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var rec unitRecorder
	var pSink proberSink
	var rSink slotReporterSink
	ports, err := objectstorage.Bind(objectstorage.Inputs{
		Units:         &rec,
		Settings:      cfg,
		HTTP:          s3Srv.Client(),
		Topology:      router,
		Probers:       &pSink,
		SlotReporters: &rSink,
	})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}

	// Verify all 4 prober IDs are registered.
	var gotIDs []string
	for id := range pSink.probers {
		gotIDs = append(gotIDs, id)
	}
	slices.Sort(gotIDs)
	if !slices.Equal(gotIDs, []string{"local", "minio", "r2", "s3"}) {
		t.Fatalf("unexpected prober IDs: %v", gotIDs)
	}

	// Probe local directory writability.
	localProbe := pSink.probers["local"].Probe(t.Context(), storage.Endpoint{
		ID:     "probe_local",
		Driver: "local",
		Kind:   storage.KindBlob,
		Path:   filepath.Join(t.TempDir(), "writable"),
	})
	if !localProbe.Reachable || localProbe.Error != "" {
		t.Fatalf("local probe failed: %+v", localProbe)
	}

	// Probe S3 HeadBucket (reachable + unreachable).
	s3Probe := pSink.probers["s3"].Probe(t.Context(), storage.Endpoint{
		ID:       "probe_s3",
		Driver:   "s3",
		Kind:     storage.KindBlob,
		URI:      s3Srv.URL,
		Database: "media-bucket",
		Username: "ak",
		Password: "sk",
		Options:  map[string]string{"pathStyle": "true"},
	})
	if !s3Probe.Reachable || s3Probe.Error != "" {
		t.Fatalf("s3 probe failed: %+v", s3Probe)
	}
	badS3Probe := pSink.probers["minio"].Probe(t.Context(), storage.Endpoint{
		ID:       "probe_bad",
		Driver:   "minio",
		Kind:     storage.KindBlob,
		URI:      s3Srv.URL,
		Database: "missing-bucket",
		Username: "ak",
		Password: "sk",
	})
	if badS3Probe.Reachable || badS3Probe.Error == "" {
		t.Fatalf("expected unreachable probe for missing bucket, got %+v", badS3Probe)
	}

	app, err := host.New(host.Plan{Units: rec.units}, host.Options{ShutdownTimeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}
	defer func() { _ = app.Stop(context.Background()) }()

	// Write object to gen 1 (dirA) and keep an open GetObject reader during swap to verify ref-counted drain.
	if _, err := ports.Store.PutObject(t.Context(), objectstore.PutInput{
		Key:  "a.txt",
		Body: strings.NewReader("from-a"),
		Size: 6,
	}); err != nil {
		t.Fatalf("PutObject dirA: %v", err)
	}
	streamA, err := ports.Store.GetObject(t.Context(), objectstore.GetInput{Key: "a.txt"})
	if err != nil {
		t.Fatalf("GetObject dirA: %v", err)
	}

	// Hot-swap to dirB.
	router.Update(storage.Topology{
		Version: 2,
		Stores: map[string]storage.Endpoint{
			"blob_b": {
				ID:       "blob_b",
				Driver:   "local",
				Kind:     storage.KindBlob,
				Locality: storage.LocalityEmbeddedLocal,
				Path:     dirB,
			},
		},
		Bindings: storage.Bindings{Blob: "blob_b"},
	})
	// Old stream still reads cleanly and releases gen 1 upon Close.
	dataA, err := io.ReadAll(streamA.Body)
	if closeErr := streamA.Body.Close(); err != nil || closeErr != nil || string(dataA) != "from-a" {
		t.Fatalf("draining read failed: data=%q err=%v closeErr=%v", dataA, err, closeErr)
	}
	if _, err := ports.Store.HeadObject(t.Context(), "a.txt"); !errors.Is(err, objectstore.ErrNotFound) {
		t.Fatalf("expected dirB not to contain a.txt, got %v", err)
	}

	// Hot-swap to S3 mock server.
	router.Update(storage.Topology{
		Version: 3,
		Stores: map[string]storage.Endpoint{
			"blob_s3": {
				ID:       "blob_s3",
				Driver:   "s3",
				Kind:     storage.KindBlob,
				Locality: storage.LocalityNetworkShared,
				URI:      s3Srv.URL,
				Database: "media-bucket",
				Username: "ak",
				Password: "sk",
				Options:  map[string]string{"pathStyle": "true"},
			},
		},
		Bindings: storage.Bindings{Blob: "blob_s3"},
	})
	if ports.Store.DriverName() != "s3" {
		t.Fatalf("DriverName after S3 swap = %q, want s3", ports.Store.DriverName())
	}
	if _, err := ports.Store.PutObject(t.Context(), objectstore.PutInput{
		Key:  "clips/remote.txt",
		Body: strings.NewReader("hi"),
		Size: 2,
	}); err != nil {
		t.Fatalf("PutObject after S3 swap: %v", err)
	}
	if s3PutCount.Load() != 1 || s3HeadCount.Load() < 2 {
		t.Fatalf("unexpected S3 call counts: head=%d put=%d", s3HeadCount.Load(), s3PutCount.Load())
	}

	// Failed swap to missing S3 bucket must preserve active gen 3 and record LastSwapError.
	router.Update(storage.Topology{
		Version: 4,
		Stores: map[string]storage.Endpoint{
			"blob_broken": {
				ID:       "blob_broken",
				Driver:   "s3",
				Kind:     storage.KindBlob,
				Locality: storage.LocalityNetworkShared,
				URI:      s3Srv.URL,
				Database: "nonexistent-bucket",
				Username: "ak",
				Password: "sk",
				Options:  map[string]string{"pathStyle": "true"},
			},
		},
		Bindings: storage.Bindings{Blob: "blob_broken"},
	})
	statuses := rSink.reporters["objectstorage"].Report()
	if len(statuses) != 1 || statuses[0].StoreID != "blob_s3" || statuses[0].ActiveGeneration != 3 || statuses[0].LastSwapError == "" {
		t.Fatalf("unexpected status after failed swap: %+v", statuses)
	}
}
