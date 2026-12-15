package httpapi

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/internal/control"
)

type memStore struct {
	mu      sync.Mutex
	cfg     control.SourceRecord
	hasCfg  bool
	targets map[string]control.TargetRecord
	ops     []control.OperationRecord
}

func (m *memStore) LoadConfig(context.Context) (control.SourceRecord, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg, m.hasCfg, nil
}
func (m *memStore) SaveConfig(_ context.Context, rec control.SourceRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg = rec
	m.hasCfg = true
	return nil
}
func (m *memStore) AdvanceSequenceWatermark(_ context.Context, seq uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if seq > m.cfg.LastSequence {
		m.cfg.LastSequence = seq
	}
	return nil
}
func (m *memStore) ListTargets(context.Context) ([]control.TargetRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]control.TargetRecord, 0, len(m.targets))
	for _, t := range m.targets {
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b control.TargetRecord) int {
		return cmp.Or(cmp.Compare(a.BatchOrder, b.BatchOrder), cmp.Compare(a.TargetID, b.TargetID))
	})
	return out, nil
}
func (m *memStore) GetTarget(_ context.Context, id string) (control.TargetRecord, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.targets[id]
	return t, ok, nil
}
func (m *memStore) UpsertTarget(_ context.Context, target control.TargetRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.targets == nil {
		m.targets = map[string]control.TargetRecord{}
	}
	m.targets[target.TargetID] = target
	return nil
}
func (m *memStore) DeleteTarget(_ context.Context, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.targets[id]; !ok {
		return false, nil
	}
	delete(m.targets, id)
	return true, nil
}
func (m *memStore) CreateOperation(_ context.Context, op control.OperationRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ops = append([]control.OperationRecord{op}, m.ops...)
	return nil
}
func (m *memStore) GetOperation(_ context.Context, id string) (control.OperationRecord, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, op := range m.ops {
		if op.OperationID == id {
			return op, true, nil
		}
	}
	return control.OperationRecord{}, false, nil
}
func (m *memStore) UpdateOperation(_ context.Context, op control.OperationRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.ops {
		if m.ops[i].OperationID == op.OperationID {
			m.ops[i] = op
			return nil
		}
	}
	return nil
}
func (m *memStore) ListPendingOperations(context.Context) ([]control.OperationRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []control.OperationRecord
	for _, op := range m.ops {
		switch op.Status {
		case "running", "switching", "handover_restarting", "waiting_remote":
			out = append(out, op)
		}
	}
	return out, nil
}
func (m *memStore) ReconcilePendingOperations(_ context.Context, active, rolledBackFrom, reason string, ts time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.ops {
		if m.ops[i].Status != "switching" && m.ops[i].Status != "handover_restarting" {
			continue
		}
		if rolledBackFrom != "" && m.ops[i].TargetVersion == rolledBackFrom {
			m.ops[i].Status = "rolled_back"
			m.ops[i].FailureReason = reason
			m.ops[i].CompletedAt = &ts
		} else if active != "" && m.ops[i].TargetVersion == active {
			m.ops[i].Status = "succeeded"
			m.ops[i].CompletedAt = &ts
		}
	}
	return nil
}
func (m *memStore) ListOperations(_ context.Context, page, pageSize int) ([]control.OperationRecord, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	total := int64(len(m.ops))
	start := (page - 1) * pageSize
	if start >= len(m.ops) {
		return []control.OperationRecord{}, total, nil
	}
	end := start + pageSize
	if end > len(m.ops) {
		end = len(m.ops)
	}
	return slices.Clone(m.ops[start:end]), total, nil
}

type fakeFeed struct {
	mu         sync.Mutex
	defaultURL string
	keyIDs     []string
	verified   release.VerifiedIndex
	bundle     []byte
	err        error
	lastEp     release.Endpoint
}

func (f *fakeFeed) TrustedKeyIDs() []string { return f.keyIDs }
func (f *fakeFeed) DefaultFeedURL() string  { return f.defaultURL }
func (f *fakeFeed) FetchIndex(_ context.Context, ep release.Endpoint) (release.VerifiedIndex, error) {
	f.mu.Lock()
	f.lastEp = ep
	err := f.err
	v := f.verified
	f.mu.Unlock()
	if err != nil {
		return release.VerifiedIndex{}, err
	}
	return v, nil
}
func (f *fakeFeed) FetchText(_ context.Context, _ release.Endpoint, _, _, _ string, _ int64) (string, error) {
	return "", nil
}
func (f *fakeFeed) ResolveResourceURLs(_ context.Context, docURL, baseURL string, res release.ResourceSpec) ([]string, error) {
	return release.ResolveCandidateURIs(docURL, baseURL, res.URL, res.URLs, true)
}
func (f *fakeFeed) DownloadResource(_ context.Context, _ release.Endpoint, docURL, baseURL string, res release.ResourceSpec, dst io.Writer, onProgress release.TransferProgressFunc) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	urls, err := release.ResolveCandidateURIs(docURL, baseURL, res.URL, res.URLs, true)
	if err != nil {
		return "", err
	}
	if onProgress != nil {
		onProgress(int64(len(f.bundle)), int64(len(f.bundle)), urls[0])
	}
	_, err = dst.Write(f.bundle)
	return urls[0], err
}

type fakeHost struct {
	mu          sync.Mutex
	status      release.HostStatus
	cached      map[string]release.GenerationRecord
	bundleDirs  map[string]string
	bundleVers  map[string]string
	scripts     []release.ScriptDescriptor
	intents     []release.SwitchIntent
	receiptLogs map[string][]release.PhaseReceipt
	tempRoot    string
}

func (h *fakeHost) Status(context.Context) (release.HostStatus, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.status, nil
}
func (h *fakeHost) HasCachedGeneration(_ context.Context, version string) (release.GenerationRecord, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.cached[version]
	return m, ok, nil
}
func (h *fakeHost) StageGeneration(_ context.Context, commit release.StageGenerationCommit, stream func(dst io.Writer) error) (release.GenerationRecord, error) {
	var discard bytes.Buffer
	if err := stream(&discard); err != nil {
		return release.GenerationRecord{}, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cached == nil {
		h.cached = map[string]release.GenerationRecord{}
	}
	rec := release.GenerationRecord{
		Format:             release.GenerationRecordFormat,
		Version:            commit.Version,
		Channel:            commit.Channel,
		MinUpgradeFrom:     commit.MinUpgradeFrom,
		MinRollbackVersion: commit.MinRollbackVersion,
		Binaries:           commit.Resource.Extract.Binaries,
	}
	h.cached[commit.Version] = rec
	if !slices.Contains(h.status.CachedVersions, commit.Version) {
		h.status.CachedVersions = append(h.status.CachedVersions, commit.Version)
	}
	return rec, nil
}
func (h *fakeHost) RequestSwitch(_ context.Context, intent release.SwitchIntent) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.status.Mode != release.ModeManaged {
		return release.NewError(release.ErrHostNotManaged, "not managed")
	}
	h.intents = append(h.intents, intent)
	return nil
}
func (h *fakeHost) ReadSwitchReceipts(_ context.Context, opID string) ([]release.PhaseReceipt, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.receiptLogs[opID]), nil
}
func (h *fakeHost) BundleStatus(_ context.Context, targetID string) (release.HostedBundleStatus, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ver := h.bundleVers[targetID]
	var cached []string
	if ver != "" {
		cached = []string{ver}
	}
	return release.HostedBundleStatus{
		TargetID:       targetID,
		ActiveVersion:  ver,
		ActiveDir:      h.bundleDirs[targetID],
		CachedVersions: cached,
	}, nil
}
func (h *fakeHost) StageHostedBundle(_ context.Context, targetID, version string, _ release.ResourceSpec, stream func(dst io.Writer) error) (string, error) {
	var discard bytes.Buffer
	if err := stream(&discard); err != nil {
		return "", err
	}
	dir := filepath.Join(h.tempRoot, targetID, version)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>DokiDoki SPA "+version+"</html>"), 0644); err != nil {
		return "", err
	}
	return dir, nil
}
func (h *fakeHost) ActivateHostedBundle(_ context.Context, targetID, version string, _ int) (string, string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.bundleDirs == nil {
		h.bundleDirs = map[string]string{}
		h.bundleVers = map[string]string{}
	}
	prev := h.bundleVers[targetID]
	dir := filepath.Join(h.tempRoot, targetID, version)
	h.bundleDirs[targetID] = dir
	h.bundleVers[targetID] = version
	return prev, dir, nil
}
func (h *fakeHost) RollbackHostedBundle(_ context.Context, targetID, targetVersion string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	dir := filepath.Join(h.tempRoot, targetID, targetVersion)
	h.bundleDirs[targetID] = dir
	h.bundleVers[targetID] = targetVersion
	return dir, nil
}
func (h *fakeHost) ResolveHostedBundleDir(targetID string) (string, string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	dir, ok := h.bundleDirs[targetID]
	return dir, h.bundleVers[targetID], ok && dir != ""
}
func (h *fakeHost) ListScripts(context.Context) ([]release.ScriptDescriptor, error) {
	return h.scripts, nil
}
func (h *fakeHost) ExecuteScript(_ context.Context, req release.ScriptExecRequest) (release.ScriptExecResult, error) {
	if req.OnPhaseReceipt != nil {
		req.OnPhaseReceipt(release.PhaseReceipt{
			Phase:           req.Phase,
			Status:          release.PhaseStatusRunning,
			Percent:         75,
			ObservedVersion: req.TargetVersion,
			Summary:         "script step OK",
		})
	}
	return release.ScriptExecResult{
		ExitCode:        0,
		DurationMs:      12,
		ObservedVersion: req.TargetVersion,
		Summary:         "script completed",
	}, nil
}

type fakeSafeHTTP struct {
	mu   sync.Mutex
	urls []string
}

func (f *fakeSafeHTTP) post(_ context.Context, targetURL string, _ map[string]string, _ []byte, _ time.Duration) (int, error) {
	f.mu.Lock()
	f.urls = append(f.urls, targetURL)
	f.mu.Unlock()
	return http.StatusAccepted, nil
}

func (f *fakeSafeHTTP) get(_ context.Context, targetURL string, _ int64, _ time.Duration) (int, []byte, error) {
	f.mu.Lock()
	f.urls = append(f.urls, targetURL)
	f.mu.Unlock()
	return http.StatusOK, []byte(`{"version":"1.4.0"}`), nil
}

type fakeAudit struct {
	mu     sync.Mutex
	events []audit.Event
}

func (a *fakeAudit) Record(_ context.Context, e audit.Event) error {
	a.mu.Lock()
	a.events = append(a.events, e)
	a.mu.Unlock()
	return nil
}

type routeMap map[string]transport.Route

func (m routeMap) AddRoute(rt transport.Route) error {
	m[rt.ID] = rt
	return nil
}

type testGuard struct {
	principal access.Principal
}

func (g testGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.principal) }
}
func (g testGuard) RequireBearerOnly(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.principal) }
}

type testResponder struct{}

func (testResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}
func (testResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}
func (testResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (testResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Language", spec.Locale)
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{
		Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message, Params: spec.Params},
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

func TestUniversalSchemaMultiTargetOrchestrationAndLifecycleFeedback(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	hash := strings.Repeat("b", 64)
	exp := now.Add(24 * time.Hour)

	feed := &fakeFeed{
		keyIDs: []string{"0123456789abcdef"},
		bundle: []byte("bundle"),
		verified: release.VerifiedIndex{
			Channel:         "stable",
			LatestVersion:   "1.4.0",
			EffectiveDocURL: "https://mirror.example.org/ota/index?tenant=acme",
			EffectiveBase:   "https://cdn.example.org/dokidoki/",
			MatchedKeyID:    "0123456789abcdef",
			Index: release.UpdateIndex{
				SchemaVersion: 2,
				Product:       "dokidoki",
				Sequence:      12,
				GeneratedAt:   now,
				ExpiresAt:     &exp,
			},
			Releases: []release.ReleaseEntry{
				{
					Version:     "1.4.0",
					PublishedAt: now,
					Notes:       map[string]string{"zh-Hans": "全新万能更新架构", "en": "Universal update v2"},
					Policy: release.ReleasePolicy{
						Urgency: "recommended",
						Constraints: release.TransitionConstraints{
							MinRollbackVersion: "1.3.0",
						},
					},
					Resources: []release.ResourceSpec{
						{
							ID:              "srv-bin",
							Component:       "dokidoki-server",
							Kind:            "executable",
							CompatiblePeers: map[string]string{"dokidoki-web": ">=1.4.0 <2.0.0"},
							Match:           release.ResourceSelector{OS: runtime.GOOS, Arch: runtime.GOARCH},
							URL:             "v1.4.0/server.tar.zst",
							Size:            6,
							Digest:          "sha256:" + hash,
							Format:          "tar.zst",
							Extract: release.ExtractSpec{
								Mode:     "multi_binary",
								Binaries: []release.BinarySpec{{Command: "server", File: "dokidoki", SHA256: hash, Bytes: 6}},
							},
						},
						{
							ID:        "web-spa",
							Component: "dokidoki-web",
							Kind:      "bundle",
							Match:     release.ResourceSelector{OS: "*", Arch: "*"},
							URL:       "https://assets.example.net/spa-1.4.0.tar.zst",
							Size:      6,
							Digest:    "sha256:" + hash,
							Format:    "tar.zst",
							Extract:   release.ExtractSpec{Mode: "directory"},
						},
					},
				},
				{
					Version:     "1.2.0",
					PublishedAt: now.Add(-48 * time.Hour),
					Resources: []release.ResourceSpec{
						{
							ID:        "srv-old",
							Component: "dokidoki-server",
							Kind:      "executable",
							Match:     release.ResourceSelector{OS: runtime.GOOS, Arch: runtime.GOARCH},
							URL:       "v1.2.0/server.tar.zst",
							Size:      6,
							Digest:    "sha256:" + hash,
							Format:    "tar.zst",
							Extract: release.ExtractSpec{
								Mode:     "multi_binary",
								Binaries: []release.BinarySpec{{Command: "server", File: "dokidoki", SHA256: hash, Bytes: 6}},
							},
						},
					},
				},
			},
		},
	}

	host := &fakeHost{
		tempRoot: t.TempDir(),
		status: release.HostStatus{
			Mode:               release.ModeManaged,
			ActiveVersion:      "1.3.0",
			ActiveMinRollback:  "1.3.0",
			Phase:              release.PhaseIdle,
			CachedVersions:     []string{"1.3.0", "1.2.0"},
			BundleHostingReady: true,
			ScriptsAvailable:   1,
		},
		cached: map[string]release.GenerationRecord{
			"1.2.0": {Version: "1.2.0"},
		},
		scripts: []release.ScriptDescriptor{
			{ID: "smoke-check.sh", Filename: "smoke-check.sh", SizeBytes: 256, UpdatedAt: now},
		},
	}
	store := &memStore{}
	aud := &fakeAudit{}
	safeHTTP := &fakeSafeHTTP{}
	svc := &control.Service{
		Store:        store,
		Feed:         feed,
		Host:         host,
		OutboundPost: safeHTTP.post,
		OutboundGet:  safeHTTP.get,
		Audit:        aud,
		Random:       rand.Reader,
	}

	routes := routeMap{}
	guard := testGuard{principal: access.Principal{AccountID: "0194f000-0000-7000-8000-000000000099", UID: 1, AuthMethod: access.AuthBearer}}
	if err := Register(routes, svc, guard, testResponder{}); err != nil {
		t.Fatal(err)
	}

	// 1. Configure arbitrary query-param gateway URL with private bearer token; verify token redaction and cross-origin hijack block.
	putReq := httptest.NewRequest(http.MethodPut, "/api/v1/admin/system-update/source", strings.NewReader(
		`{"mode":"custom","customFeedUrl":"https://mirror.example.org/ota/index?tenant=acme","channel":"stable","authMode":"bearer","bearerToken":"top-secret-token"}`,
	))
	putW := httptest.NewRecorder()
	routes["PUT /api/v1/admin/system-update/source"].Handle.ServeHTTP(putW, putReq)
	if putW.Code != http.StatusOK || strings.Contains(putW.Body.String(), "top-secret-token") || !strings.Contains(putW.Body.String(), `"hasCredentials":true`) {
		t.Fatalf("PUT /source failed or leaked token: code=%d body=%s", putW.Code, putW.Body.String())
	}

	hijackReq := httptest.NewRequest(http.MethodPut, "/api/v1/admin/system-update/source", strings.NewReader(
		`{"mode":"custom","customFeedUrl":"https://other-mirror.example.net/ota","channel":"stable","authMode":"bearer","bearerToken":""}`,
	))
	hijackW := httptest.NewRecorder()
	routes["PUT /api/v1/admin/system-update/source"].Handle.ServeHTTP(hijackW, hijackReq)
	if hijackW.Code != http.StatusUnprocessableEntity || !strings.Contains(hijackW.Body.String(), `"systemupdate.invalid_source"`) {
		t.Fatalf("expected cross-origin token reuse rejection, got %d %s", hijackW.Code, hijackW.Body.String())
	}

	// 2. Negative control: unprovisioned or traversal scriptId in target hook MUST be rejected with 422 systemupdate.script_not_allowed.
	badHookReq := httptest.NewRequest(http.MethodPut, "/api/v1/admin/system-update/targets/web-ui", strings.NewReader(
		`{"displayName":"Web","component":"dokidoki-web","driver":"custom_script","batchOrder":1,"hooks":{"apply":{"scriptId":"../evil.sh"}}}`,
	))
	badHookReq.SetPathValue("targetId", "web-ui")
	badHookW := httptest.NewRecorder()
	routes["PUT /api/v1/admin/system-update/targets/{targetId}"].Handle.ServeHTTP(badHookW, badHookReq)
	if badHookW.Code != http.StatusUnprocessableEntity || !strings.Contains(badHookW.Body.String(), `"systemupdate.script_not_allowed"`) {
		t.Fatalf("expected script_not_allowed 422, got %d %s", badHookW.Code, badHookW.Body.String())
	}

	// 3. Peer compatibility negative control: register primary-server (managed_daemon) + web-ui (disabled on 1.2.0).
	srvTargetReq := httptest.NewRequest(http.MethodPut, "/api/v1/admin/system-update/targets/primary-server", strings.NewReader(
		`{"displayName":"Server","component":"dokidoki-server","driver":"managed_daemon","batchOrder":0,"currentVersion":"1.3.0"}`,
	))
	srvTargetReq.SetPathValue("targetId", "primary-server")
	srvTargetW := httptest.NewRecorder()
	routes["PUT /api/v1/admin/system-update/targets/{targetId}"].Handle.ServeHTTP(srvTargetW, srvTargetReq)
	if srvTargetW.Code != http.StatusOK {
		t.Fatalf("PUT primary-server target: %d %s", srvTargetW.Code, srvTargetW.Body.String())
	}

	disWebReq := httptest.NewRequest(http.MethodPut, "/api/v1/admin/system-update/targets/web-ui", strings.NewReader(
		`{"displayName":"Web","component":"dokidoki-web","driver":"disabled","batchOrder":10,"currentVersion":"1.2.0"}`,
	))
	disWebReq.SetPathValue("targetId", "web-ui")
	disWebW := httptest.NewRecorder()
	routes["PUT /api/v1/admin/system-update/targets/{targetId}"].Handle.ServeHTTP(disWebW, disWebReq)
	if disWebW.Code != http.StatusOK {
		t.Fatalf("PUT disabled web-ui target: %d %s", disWebW.Code, disWebW.Body.String())
	}

	peerBlockedApply := httptest.NewRequest(http.MethodPost, "/api/v1/admin/system-update/apply", strings.NewReader(`{"action":"upgrade","version":"1.4.0"}`))
	peerBlockedW := httptest.NewRecorder()
	routes["POST /api/v1/admin/system-update/apply"].Handle.ServeHTTP(peerBlockedW, peerBlockedReqWithLocale(peerBlockedApply))
	if peerBlockedW.Code != http.StatusConflict || !strings.Contains(peerBlockedW.Body.String(), `"systemupdate.incompatible_peer"`) {
		t.Fatalf("expected incompatible_peer 409 when disabled web-ui is on 1.2.0, got %d %s", peerBlockedW.Code, peerBlockedW.Body.String())
	}

	// 4. Switch web-ui to hosted_directory (serveStatic + spaFallback) and run targeted web-ui upgrade first!
	hostedWebReq := httptest.NewRequest(http.MethodPut, "/api/v1/admin/system-update/targets/web-ui", strings.NewReader(
		`{"displayName":"Web","component":"dokidoki-web","driver":"hosted_directory","batchOrder":10,"currentVersion":"1.4.0","serveStatic":true,"spaFallback":true,"reloadHint":"soft_navigation","hooks":{"validateService":{"scriptId":"smoke-check.sh"}}}`,
	))
	hostedWebReq.SetPathValue("targetId", "web-ui")
	hostedWebW := httptest.NewRecorder()
	routes["PUT /api/v1/admin/system-update/targets/{targetId}"].Handle.ServeHTTP(hostedWebW, hostedWebReq)
	if hostedWebW.Code != http.StatusOK {
		t.Fatalf("PUT hosted_directory web-ui: %d %s", hostedWebW.Code, hostedWebW.Body.String())
	}

	// Apply targeted web-ui bundle switch and verify /hosted-ui/web-ui serves SPA fallback with X-DokiDoki-Bundle-Version!
	webApplyReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/system-update/apply", strings.NewReader(`{"action":"upgrade","version":"1.4.0","targetIds":["web-ui"]}`))
	webApplyW := httptest.NewRecorder()
	routes["POST /api/v1/admin/system-update/apply"].Handle.ServeHTTP(webApplyW, webApplyReq)
	if webApplyW.Code != http.StatusCreated {
		t.Fatalf("POST /apply web-ui: %d %s", webApplyW.Code, webApplyW.Body.String())
	}
	var webApplyEnv struct {
		Data operationPayload `json:"data"`
	}
	_ = json.Unmarshal(webApplyW.Body.Bytes(), &webApplyEnv)

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		op, ok, _ := store.GetOperation(t.Context(), webApplyEnv.Data.OperationID)
		if ok && op.Status == "succeeded" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	uiReq := httptest.NewRequest(http.MethodGet, "/hosted-ui/web-ui?path=/dashboard/overview", nil)
	uiReq.SetPathValue("targetId", "web-ui")
	uiW := httptest.NewRecorder()
	routes["GET /hosted-ui/{targetId}"].Handle.ServeHTTP(uiW, uiReq)
	if uiW.Code != http.StatusOK || uiW.Header().Get("X-DokiDoki-Bundle-Version") != "1.4.0" || !strings.Contains(uiW.Body.String(), "DokiDoki SPA 1.4.0") {
		t.Fatalf("GET /hosted-ui/web-ui failed: code=%d ver=%q body=%s", uiW.Code, uiW.Header().Get("X-DokiDoki-Bundle-Version"), uiW.Body.String())
	}

	// 5. Verify remote_webhook HMAC-SHA256 feedback authentication (negative 401 + positive 200 convergence).
	remReq := httptest.NewRequest(http.MethodPut, "/api/v1/admin/system-update/targets/edge-cdn", strings.NewReader(
		`{"displayName":"Edge CDN","component":"dokidoki-web","driver":"remote_webhook","batchOrder":20,"currentVersion":"1.4.0","remote":{"applyWebhookUrl":"https://edge-hook.example.com/deploy","authMode":"hmac_secret","hmacSecret":"edge-shared-secret"}}`,
	))
	remReq.SetPathValue("targetId", "edge-cdn")
	remW := httptest.NewRecorder()
	routes["PUT /api/v1/admin/system-update/targets/{targetId}"].Handle.ServeHTTP(remW, remReq)
	if remW.Code != http.StatusOK || strings.Contains(remW.Body.String(), "edge-shared-secret") {
		t.Fatalf("PUT remote_webhook edge-cdn failed or leaked secret: %d %s", remW.Code, remW.Body.String())
	}

	remApplyReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/system-update/apply", strings.NewReader(`{"action":"upgrade","version":"1.4.0","targetIds":["edge-cdn"]}`))
	remApplyW := httptest.NewRecorder()
	routes["POST /api/v1/admin/system-update/apply"].Handle.ServeHTTP(remApplyW, remApplyReq)
	if remApplyW.Code != http.StatusCreated {
		t.Fatalf("POST /apply edge-cdn: %d %s", remApplyW.Code, remApplyW.Body.String())
	}
	var remApplyEnv struct {
		Data operationPayload `json:"data"`
	}
	_ = json.Unmarshal(remApplyW.Body.Bytes(), &remApplyEnv)
	remOpID := remApplyEnv.Data.OperationID
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		op, ok, _ := store.GetOperation(t.Context(), remOpID)
		if ok && (op.Status == "waiting_remote" || op.Status == "succeeded" || op.Status == "failed") {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	// Forged HMAC signature MUST return 401 systemupdate.unauthorized_callback.
	fbPayload := `{"targetId":"edge-cdn","seq":1,"phase":"post_switch","status":"succeeded","percent":100,"observedVersion":"1.4.0"}`
	badFbReq := httptest.NewRequest(http.MethodPost, "/api/v1/system-update/hooks/"+remOpID+"/feedback", strings.NewReader(fbPayload))
	badFbReq.SetPathValue("operationId", remOpID)
	badFbReq.Header.Set("X-DokiDoki-Timestamp", strconv.FormatInt(time.Now().UTC().Unix(), 10))
	badFbReq.Header.Set("X-DokiDoki-Signature", "sha256=deadbeef")
	badFbW := httptest.NewRecorder()
	routes["POST /api/v1/system-update/hooks/{operationId}/feedback"].Handle.ServeHTTP(badFbW, badFbReq)
	if badFbW.Code != http.StatusUnauthorized || !strings.Contains(badFbW.Body.String(), `"systemupdate.unauthorized_callback"`) {
		t.Fatalf("expected 401 unauthorized_callback, got %d %s", badFbW.Code, badFbW.Body.String())
	}

	// Valid HMAC signature converges remote operation to succeeded!
	tsStr := strconv.FormatInt(time.Now().UTC().Unix(), 10)
	goodSig := control.ComputeWebhookHMAC("edge-shared-secret", tsStr, []byte(fbPayload))
	goodFbReq := httptest.NewRequest(http.MethodPost, "/api/v1/system-update/hooks/"+remOpID+"/feedback", strings.NewReader(fbPayload))
	goodFbReq.SetPathValue("operationId", remOpID)
	goodFbReq.Header.Set("X-DokiDoki-Timestamp", tsStr)
	goodFbReq.Header.Set("X-DokiDoki-Signature", goodSig)
	goodFbW := httptest.NewRecorder()
	routes["POST /api/v1/system-update/hooks/{operationId}/feedback"].Handle.ServeHTTP(goodFbW, goodFbReq)
	if goodFbW.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on valid feedback HMAC, got %d %s", goodFbW.Code, goodFbW.Body.String())
	}

	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		op, ok, _ := store.GetOperation(t.Context(), remOpID)
		if ok && op.Status == "succeeded" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	// Stream SSE events for completed operation and verify snapshot + phase_receipt frames!
	sseReq := httptest.NewRequest(http.MethodGet, "/api/v1/admin/system-update/operations/"+remOpID+"/events", nil)
	sseReq.SetPathValue("operationId", remOpID)
	sseW := httptest.NewRecorder()
	routes["GET /api/v1/admin/system-update/operations/{operationId}/events"].Handle.ServeHTTP(sseW, sseReq)
	if sseW.Code != http.StatusOK || !strings.Contains(sseW.Body.String(), "event: snapshot") || !strings.Contains(sseW.Body.String(), "event: phase_receipt") {
		t.Fatalf("GET /events SSE output unexpected: code=%d body=%s", sseW.Code, sseW.Body.String())
	}

	// 6. Verify rollback schema floor guard (409) and managed_daemon handover + rollback reconciliation.
	rbBlockedReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/system-update/apply", strings.NewReader(`{"action":"rollback","version":"1.2.0","targetIds":["primary-server"]}`))
	rbBlockedW := httptest.NewRecorder()
	routes["POST /api/v1/admin/system-update/apply"].Handle.ServeHTTP(rbBlockedW, peerBlockedReqWithLocale(rbBlockedReq))
	if rbBlockedW.Code != http.StatusConflict || !strings.Contains(rbBlockedW.Body.String(), `"systemupdate.rollback_blocked_by_schema"`) {
		t.Fatalf("expected rollback schema guard 409, got %d %s", rbBlockedW.Code, rbBlockedW.Body.String())
	}

	srvApplyReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/system-update/apply", strings.NewReader(`{"action":"upgrade","version":"1.4.0","targetIds":["primary-server"]}`))
	srvApplyW := httptest.NewRecorder()
	routes["POST /api/v1/admin/system-update/apply"].Handle.ServeHTTP(srvApplyW, srvApplyReq)
	if srvApplyW.Code != http.StatusCreated {
		t.Fatalf("POST /apply primary-server failed: code=%d body=%s", srvApplyW.Code, srvApplyW.Body.String())
	}
	var gotIntents []release.SwitchIntent
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		host.mu.Lock()
		gotIntents = slices.Clone(host.intents)
		host.mu.Unlock()
		if len(gotIntents) == 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if len(gotIntents) != 1 || gotIntents[0].TargetVersion != "1.4.0" {
		t.Fatalf("POST /apply primary-server intents=%+v, want 1 intent targeting 1.4.0", gotIntents)
	}

	// Public lifecycle endpoint exposes sanitized restarting state without leaking feed URLs or tokens.
	pubReq := httptest.NewRequest(http.MethodGet, "/api/v1/system-update/lifecycle", nil)
	pubW := httptest.NewRecorder()
	routes["GET /api/v1/system-update/lifecycle"].Handle.ServeHTTP(pubW, pubReq)
	if pubW.Code != http.StatusOK || !strings.Contains(pubW.Body.String(), `"state":"restarting"`) || strings.Contains(pubW.Body.String(), "mirror.example.org") {
		t.Fatalf("GET /system-update/lifecycle failed: code=%d body=%s", pubW.Code, pubW.Body.String())
	}

	// Simulate host supervisor reporting automatic rollback from 1.4.0 -> GET /operations reconciles status to rolled_back!
	ts := now.Add(20 * time.Second)
	host.mu.Lock()
	host.status.Phase = release.PhaseRolledBack
	host.status.LastRolledBackFrom = "1.4.0"
	host.status.LastFailureReason = "readiness_probe_timeout"
	host.status.LastTransitionAt = &ts
	host.mu.Unlock()

	opsReq := httptest.NewRequest(http.MethodGet, "/api/v1/admin/system-update/operations?page=1&pageSize=10", nil)
	opsW := httptest.NewRecorder()
	routes["GET /api/v1/admin/system-update/operations"].Handle.ServeHTTP(opsW, opsReq)
	if opsW.Code != http.StatusOK || !strings.Contains(opsW.Body.String(), `"status":"rolled_back"`) || !strings.Contains(opsW.Body.String(), `"readiness_probe_timeout"`) {
		t.Fatalf("GET /operations reconciliation failed: code=%d body=%s", opsW.Code, opsW.Body.String())
	}
}

func peerBlockedReqWithLocale(r *http.Request) *http.Request {
	return r.WithContext(transport.WithAcceptedLocales(r.Context(), []string{"zh-Hans"}))
}

type failingPreUpdateBackuper struct {
	calls int
}

func (f *failingPreUpdateBackuper) GetBackupPolicy(context.Context) (storageport.BackupPolicy, error) {
	return storageport.BackupPolicy{PreUpdateHook: true}, nil
}

func (f *failingPreUpdateBackuper) CreateBackup(context.Context, storageport.BackupRequest, string) (storageport.BackupRecord, error) {
	f.calls++
	return storageport.BackupRecord{}, io.ErrUnexpectedEOF
}

func TestPreUpdateBackupFailClosedAndEmergencyBypass(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	hash := strings.Repeat("c", 64)
	exp := now.Add(24 * time.Hour)

	feed := &fakeFeed{
		keyIDs: []string{"0123456789abcdef"},
		bundle: []byte("bundle"),
		verified: release.VerifiedIndex{
			Channel:         "stable",
			LatestVersion:   "1.4.0",
			EffectiveDocURL: "https://mirror.example.org/ota/index",
			EffectiveBase:   "https://cdn.example.org/dokidoki/",
			MatchedKeyID:    "0123456789abcdef",
			Index: release.UpdateIndex{
				SchemaVersion: 2,
				Product:       "dokidoki",
				Sequence:      1,
				GeneratedAt:   now,
				ExpiresAt:     &exp,
			},
			Releases: []release.ReleaseEntry{
				{
					Version:     "1.4.0",
					PublishedAt: now,
					Resources: []release.ResourceSpec{
						{
							ID:        "srv-bin",
							Component: "server",
							Kind:      "executable",
							Match:     release.ResourceSelector{OS: runtime.GOOS, Arch: runtime.GOARCH},
							URL:       "v1.4.0/server.tar.zst",
							Size:      6,
							Digest:    "sha256:" + hash,
							Format:    "tar.zst",
							Extract: release.ExtractSpec{
								Mode:     "multi_binary",
								Binaries: []release.BinarySpec{{Command: "server", File: "dokidoki", SHA256: hash, Bytes: 6}},
							},
						},
					},
				},
			},
		},
	}
	host := &fakeHost{
		tempRoot: t.TempDir(),
		status: release.HostStatus{
			Mode:           release.ModeManaged,
			ActiveVersion:  "1.3.0",
			Phase:          release.PhaseIdle,
			CachedVersions: []string{"1.3.0", "1.4.0"},
		},
		cached: map[string]release.GenerationRecord{
			"1.4.0": {Version: "1.4.0"},
		},
	}
	store := &memStore{
		hasCfg: true,
		cfg: control.SourceRecord{
			Mode:          "custom",
			CustomFeedURL: "https://mirror.example.org/ota/index",
			Channel:       "stable",
			AuthMode:      "none",
		},
	}
	backuper := &failingPreUpdateBackuper{}
	svc := &control.Service{
		Store:      store,
		Feed:       feed,
		Host:       host,
		StorageGov: backuper,
		Audit:      &fakeAudit{},
		Random:     rand.Reader,
	}

	routes := routeMap{}
	guard := testGuard{principal: access.Principal{AccountID: "0194f000-0000-7000-8000-000000000099", UID: 1, AuthMethod: access.AuthBearer}}
	if err := Register(routes, svc, guard, testResponder{}); err != nil {
		t.Fatal(err)
	}

	// 1. Default upgrade apply MUST fail closed with 409 systemupdate.pre_update_backup_failed when backup fails.
	reqFail := httptest.NewRequest(http.MethodPost, "/api/v1/admin/system-update/apply", strings.NewReader(
		`{"action":"upgrade","version":"1.4.0"}`,
	))
	wFail := httptest.NewRecorder()
	routes["POST /api/v1/admin/system-update/apply"].Handle.ServeHTTP(wFail, reqFail)
	if wFail.Code != http.StatusConflict || !strings.Contains(wFail.Body.String(), `"systemupdate.pre_update_backup_failed"`) {
		t.Fatalf("expected 409 systemupdate.pre_update_backup_failed, got code=%d body=%s", wFail.Code, wFail.Body.String())
	}
	if backuper.calls != 1 || len(host.intents) != 0 {
		t.Fatalf("expected 1 failed backup call and 0 host switch intents, got calls=%d intents=%d", backuper.calls, len(host.intents))
	}

	// 2. Explicit skipPreUpdateBackup=true emergency override allows upgrade to proceed.
	reqBypass := httptest.NewRequest(http.MethodPost, "/api/v1/admin/system-update/apply", strings.NewReader(
		`{"action":"upgrade","version":"1.4.0","skipPreUpdateBackup":true}`,
	))
	wBypass := httptest.NewRecorder()
	routes["POST /api/v1/admin/system-update/apply"].Handle.ServeHTTP(wBypass, reqBypass)
	if wBypass.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created with skipPreUpdateBackup=true, got code=%d body=%s", wBypass.Code, wBypass.Body.String())
	}
}
