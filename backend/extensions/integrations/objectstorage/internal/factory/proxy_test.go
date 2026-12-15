package factory_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/internal/factory"
)

type testTopologyRouter struct {
	mu       sync.RWMutex
	top      storage.Topology
	handlers map[int]func(storage.Topology)
	nextID   int
}

func newTestTopologyRouter(top storage.Topology) *testTopologyRouter {
	return &testTopologyRouter{
		top:      top.Clone(),
		handlers: make(map[int]func(storage.Topology)),
	}
}

func (r *testTopologyRouter) ClusterMode() storage.ClusterMode {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.top.ClusterMode != "" {
		return r.top.ClusterMode
	}
	return storage.ClusterSingleNode
}

func (r *testTopologyRouter) Snapshot() storage.Topology {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.top.Clone()
}

func (r *testTopologyRouter) ResolveRole(role string) (storage.Endpoint, bool) {
	return r.Snapshot().ResolveRole(role)
}

func (r *testTopologyRouter) ResolveExtension(manifestID, group string, supported ...storage.EngineKind) (storage.Endpoint, error) {
	return r.Snapshot().ResolveExtension(manifestID, group, supported...)
}

func (r *testTopologyRouter) StoresByKind(kind storage.EngineKind) []storage.Endpoint {
	return r.Snapshot().StoresByKind(kind)
}

func (r *testTopologyRouter) RedactedView() storage.TopologyView {
	return r.Snapshot().RedactedView()
}

func (r *testTopologyRouter) Subscribe(fn func(storage.Topology)) func() {
	r.mu.Lock()
	id := r.nextID
	r.nextID++
	r.handlers[id] = fn
	r.mu.Unlock()
	return func() {
		r.mu.Lock()
		delete(r.handlers, id)
		r.mu.Unlock()
	}
}

func (r *testTopologyRouter) Update(top storage.Topology) {
	r.mu.Lock()
	r.top = top.Clone()
	fns := make([]func(storage.Topology), 0, len(r.handlers))
	for _, fn := range r.handlers {
		fns = append(fns, fn)
	}
	r.mu.Unlock()
	for _, fn := range fns {
		fn(top.Clone())
	}
}

type captureLogHandler struct {
	mu      sync.Mutex
	records []slog.Record
}

func (h *captureLogHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h *captureLogHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	h.records = append(h.records, r.Clone())
	h.mu.Unlock()
	return nil
}
func (h *captureLogHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *captureLogHandler) WithGroup(string) slog.Handler      { return h }

func (h *captureLogHandler) messages() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]string, 0, len(h.records))
	for _, r := range h.records {
		out = append(out, r.Message)
	}
	return out
}

func TestProxyCutoverDualReadFallbackPrevents404AndLazyBackfills(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	srcRoot := filepath.Join(tmp, "blob-src")
	dstRoot := filepath.Join(tmp, "blob-dst")

	initialTop := storage.Topology{
		Stores: map[string]storage.Endpoint{
			"blob_src": {
				ID:     "blob_src",
				Kind:   storage.KindBlob,
				Driver: "local",
				Path:   srcRoot,
			},
			"blob_dst": {
				ID:     "blob_dst",
				Kind:   storage.KindBlob,
				Driver: "local",
				Path:   dstRoot,
			},
		},
		Bindings: storage.Bindings{
			Blob: "blob_src",
		},
	}
	router := newTestTopologyRouter(initialTop)
	proxy := factory.NewProxy(factory.ProxyOptions{
		Settings: config.Settings{
			Driver:        config.DriverLocal,
			LocalRoot:     srcRoot,
			SigningSecret: "0123456789abcdef0123456789abcdef",
		},
		Topology: router,
	})
	if err := proxy.Open(ctx); err != nil {
		t.Fatalf("proxy.Open: %v", err)
	}
	defer func() {
		if err := proxy.Close(ctx); err != nil {
			t.Errorf("proxy.Close: %v", err)
		}
	}()

	key := "video-cover/concurrent-during-copy.jpg"
	payload := []byte("late-upload-written-to-source-right-before-cutover")
	if _, err := proxy.Store().PutObject(ctx, objectstore.PutInput{
		Key:         key,
		Body:        bytes.NewReader(payload),
		Size:        int64(len(payload)),
		ContentType: "image/jpeg",
	}); err != nil {
		t.Fatalf("PutObject on blob_src: %v", err)
	}

	// Cut RoleBlob directly over to blob_dst without pre-copying the late upload.
	cutoverTop := initialTop.Clone()
	cutoverTop.Bindings.Blob = "blob_dst"
	router.Update(cutoverTop)

	// HeadObject must succeed via automatic previous-primary fallback (zero 404).
	headInfo, err := proxy.Store().HeadObject(ctx, key)
	if err != nil {
		t.Fatalf("HeadObject after cutover failed (expected automatic dual-read fallback): %v", err)
	}
	if headInfo.Size != int64(len(payload)) {
		t.Fatalf("HeadObject size = %d, want %d", headInfo.Size, len(payload))
	}

	// GetObject must return exact payload and lazy-backfill into blob_dst.
	getOut, err := proxy.Store().GetObject(ctx, objectstore.GetInput{Key: key})
	if err != nil {
		t.Fatalf("GetObject after cutover failed: %v", err)
	}
	gotBytes, err := io.ReadAll(getOut.Body)
	_ = getOut.Body.Close() // Close stream after verifying payload bytes.
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(gotBytes, payload) {
		t.Fatalf("GetObject payload = %q, want %q", gotBytes, payload)
	}

	// Verify lazy backfill wrote the object into blob_dst directly.
	dstBundle := factory.Build(config.Settings{
		Driver:        config.DriverLocal,
		LocalRoot:     dstRoot,
		SigningSecret: "0123456789abcdef0123456789abcdef",
	}, nil, nil, nil, nil)
	if err := dstBundle.Open(ctx); err != nil {
		t.Fatalf("dstBundle.Open: %v", err)
	}
	defer func() {
		_ = dstBundle.Close() // Cleanup direct inspection bundle.
	}()
	if _, err := dstBundle.Store.HeadObject(ctx, key); err != nil {
		t.Fatalf("expected lazy backfill into blob_dst, HeadObject err: %v", err)
	}
}

func TestProxySoftQuotaTrackingEmitsWarningsAndReportsStatus(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	blobRoot := filepath.Join(tmp, "blob-quota")

	top := storage.Topology{
		Stores: map[string]storage.Endpoint{
			"blob_quota": {
				ID:     "blob_quota",
				Kind:   storage.KindBlob,
				Driver: "local",
				Path:   blobRoot,
				Options: map[string]string{
					"softQuotaBytes": "1000",
				},
			},
		},
		Bindings: storage.Bindings{
			Blob: "blob_quota",
		},
	}
	logSink := &captureLogHandler{}
	proxy := factory.NewProxy(factory.ProxyOptions{
		Settings: config.Settings{
			Driver:        config.DriverLocal,
			LocalRoot:     blobRoot,
			SigningSecret: "0123456789abcdef0123456789abcdef",
		},
		Logger:   slog.New(logSink),
		Topology: newTestTopologyRouter(top),
	})
	if err := proxy.Open(ctx); err != nil {
		t.Fatalf("proxy.Open: %v", err)
	}
	defer func() {
		_ = proxy.Close(ctx) // Close proxy after test assertions.
	}()

	reporter, ok := proxy.Store().(storage.BlobQuotaReporter)
	if !ok {
		t.Fatalf("proxy.Store() does not implement storage.BlobQuotaReporter")
	}

	// Write 920 bytes -> crosses 90% warning threshold.
	chunk920 := bytes.Repeat([]byte("a"), 920)
	if _, err := proxy.Store().PutObject(ctx, objectstore.PutInput{
		Key:  "avatar/u1.bin",
		Body: bytes.NewReader(chunk920),
		Size: int64(len(chunk920)),
	}); err != nil {
		t.Fatalf("PutObject 920B: %v", err)
	}

	statuses := reporter.BlobQuotaStatuses()
	if len(statuses) != 1 {
		t.Fatalf("BlobQuotaStatuses len = %d, want 1", len(statuses))
	}
	if statuses[0].UsedBytes != 920 || statuses[0].SoftQuotaBytes != 1000 || statuses[0].FreeBytes != 80 || statuses[0].Exceeded {
		t.Fatalf("unexpected 92%% quota status: %+v", statuses[0])
	}

	// Write another 150 bytes (total 1070 bytes) -> crosses 100% soft quota threshold.
	chunk150 := bytes.Repeat([]byte("b"), 150)
	if _, err := proxy.Store().PutObject(ctx, objectstore.PutInput{
		Key:  "avatar/u2.bin",
		Body: bytes.NewReader(chunk150),
		Size: int64(len(chunk150)),
	}); err != nil {
		t.Fatalf("PutObject 150B: %v", err)
	}

	statuses = reporter.BlobQuotaStatuses()
	if statuses[0].UsedBytes != 1070 || !statuses[0].Exceeded || statuses[0].FreeBytes != 0 {
		t.Fatalf("expected Exceeded=true at 1070/1000 bytes, got %+v", statuses[0])
	}

	msgs := strings.Join(logSink.messages(), " | ")
	if !strings.Contains(msgs, "approaching soft quota") {
		t.Fatalf("expected 90%% soft quota warning log, got %q", msgs)
	}
	if !strings.Contains(msgs, "soft quota exceeded") {
		t.Fatalf("expected 100%% soft quota exceeded log, got %q", msgs)
	}

	// Delete 920B object -> usage drops to 150B and Exceeded clears.
	if err := proxy.Store().DeleteObject(ctx, "avatar/u1.bin"); err != nil {
		t.Fatalf("DeleteObject: %v", err)
	}
	statuses = reporter.BlobQuotaStatuses()
	if statuses[0].UsedBytes != 150 || statuses[0].Exceeded || statuses[0].FreeBytes != 850 {
		t.Fatalf("expected usage to drop to 150B after delete, got %+v", statuses[0])
	}
}
