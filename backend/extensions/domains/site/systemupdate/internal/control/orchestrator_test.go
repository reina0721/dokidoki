package control

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

type testControlStore struct {
	mu      sync.Mutex
	cfg     SourceRecord
	hasCfg  bool
	targets map[string]TargetRecord
	ops     map[string]OperationRecord
}

func newTestControlStore() *testControlStore {
	return &testControlStore{
		targets: make(map[string]TargetRecord),
		ops:     make(map[string]OperationRecord),
	}
}

func (s *testControlStore) LoadConfig(context.Context) (SourceRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg, s.hasCfg, nil
}
func (s *testControlStore) SaveConfig(_ context.Context, rec SourceRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg = rec
	s.hasCfg = true
	return nil
}
func (s *testControlStore) AdvanceSequenceWatermark(_ context.Context, seq uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if seq > s.cfg.LastSequence {
		s.cfg.LastSequence = seq
	}
	return nil
}
func (s *testControlStore) ListTargets(context.Context) ([]TargetRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]TargetRecord, 0, len(s.targets))
	for _, t := range s.targets {
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b TargetRecord) int {
		return cmp.Or(cmp.Compare(a.BatchOrder, b.BatchOrder), cmp.Compare(a.TargetID, b.TargetID))
	})
	return out, nil
}
func (s *testControlStore) GetTarget(_ context.Context, id string) (TargetRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.targets[id]
	return rec, ok, nil
}
func (s *testControlStore) UpsertTarget(_ context.Context, target TargetRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.targets[target.TargetID] = target
	return nil
}
func (s *testControlStore) DeleteTarget(_ context.Context, id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.targets[id]; !ok {
		return false, nil
	}
	delete(s.targets, id)
	return true, nil
}
func (s *testControlStore) CreateOperation(_ context.Context, op OperationRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ops[op.OperationID] = cloneOperationRecord(op)
	return nil
}
func (s *testControlStore) GetOperation(_ context.Context, id string) (OperationRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	op, ok := s.ops[id]
	if !ok {
		return OperationRecord{}, false, nil
	}
	return cloneOperationRecord(op), true, nil
}
func (s *testControlStore) UpdateOperation(_ context.Context, op OperationRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ops[op.OperationID] = cloneOperationRecord(op)
	return nil
}
func (s *testControlStore) ListPendingOperations(context.Context) ([]OperationRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []OperationRecord
	for _, op := range s.ops {
		switch op.Status {
		case "running", "switching", "handover_restarting", "waiting_remote":
			out = append(out, cloneOperationRecord(op))
		}
	}
	return out, nil
}
func (s *testControlStore) ReconcilePendingOperations(context.Context, string, string, string, time.Time) error {
	return nil
}
func (s *testControlStore) ListOperations(context.Context, int, int) ([]OperationRecord, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []OperationRecord
	for _, op := range s.ops {
		out = append(out, cloneOperationRecord(op))
	}
	return out, int64(len(out)), nil
}

type noopAuditRecorder struct{}

func (noopAuditRecorder) Record(context.Context, audit.Event) error { return nil }

type staticRuntimeCfg struct {
	raw map[string]any
}

var _ runtimecfg.Reader = staticRuntimeCfg{}

func (r staticRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != "systemupdate" || len(r.raw) == 0 {
		return nil, 0, false, nil
	}
	b, err := json.Marshal(r.raw)
	if err != nil {
		return nil, 0, false, err
	}
	return b, 1, true, nil
}

type stubControlFeed struct {
	verified release.VerifiedIndex
}

func (f *stubControlFeed) TrustedKeyIDs() []string { return []string{"key1"} }
func (f *stubControlFeed) DefaultFeedURL() string  { return "https://ota.example.org/index.json" }
func (f *stubControlFeed) FetchIndex(context.Context, release.Endpoint) (release.VerifiedIndex, error) {
	return f.verified, nil
}
func (f *stubControlFeed) FetchText(context.Context, release.Endpoint, string, string, string, int64) (string, error) {
	return "", nil
}
func (f *stubControlFeed) ResolveResourceURLs(_ context.Context, docURL, baseURL string, res release.ResourceSpec) ([]string, error) {
	return release.ResolveCandidateURIs(docURL, baseURL, res.URL, res.URLs, true)
}
func (f *stubControlFeed) DownloadResource(_ context.Context, _ release.Endpoint, docURL, baseURL string, res release.ResourceSpec, dst io.Writer, _ release.TransferProgressFunc) (string, error) {
	urls, err := release.ResolveCandidateURIs(docURL, baseURL, res.URL, res.URLs, true)
	if err != nil {
		return "", err
	}
	_, err = dst.Write([]byte("bundle"))
	return urls[0], err
}

type stubControlHost struct {
	mu         sync.Mutex
	status     release.HostStatus
	bundleDirs map[string]string
	bundleVers map[string]string
	tempRoot   string
}

func (h *stubControlHost) Status(context.Context) (release.HostStatus, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.status, nil
}
func (h *stubControlHost) HasCachedGeneration(context.Context, string) (release.GenerationRecord, bool, error) {
	return release.GenerationRecord{}, false, nil
}
func (h *stubControlHost) StageGeneration(context.Context, release.StageGenerationCommit, func(io.Writer) error) (release.GenerationRecord, error) {
	return release.GenerationRecord{}, nil
}
func (h *stubControlHost) RequestSwitch(context.Context, release.SwitchIntent) error { return nil }
func (h *stubControlHost) ReadSwitchReceipts(context.Context, string) ([]release.PhaseReceipt, error) {
	return nil, nil
}
func (h *stubControlHost) BundleStatus(_ context.Context, targetID string) (release.HostedBundleStatus, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return release.HostedBundleStatus{
		TargetID:      targetID,
		ActiveVersion: h.bundleVers[targetID],
		ActiveDir:     h.bundleDirs[targetID],
	}, nil
}
func (h *stubControlHost) StageHostedBundle(_ context.Context, targetID, version string, _ release.ResourceSpec, stream func(io.Writer) error) (string, error) {
	if err := stream(io.Discard); err != nil {
		return "", err
	}
	dir := filepath.Join(h.tempRoot, targetID, version)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	return dir, nil
}
func (h *stubControlHost) ActivateHostedBundle(_ context.Context, targetID, version string, _ int) (string, string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.bundleVers == nil {
		h.bundleVers = make(map[string]string)
		h.bundleDirs = make(map[string]string)
	}
	prev := h.bundleVers[targetID]
	dir := filepath.Join(h.tempRoot, targetID, version)
	h.bundleVers[targetID] = version
	h.bundleDirs[targetID] = dir
	return prev, dir, nil
}
func (h *stubControlHost) RollbackHostedBundle(_ context.Context, targetID, version string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	dir := filepath.Join(h.tempRoot, targetID, version)
	h.bundleVers[targetID] = version
	h.bundleDirs[targetID] = dir
	return dir, nil
}
func (h *stubControlHost) ResolveHostedBundleDir(targetID string) (string, string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	d := h.bundleDirs[targetID]
	return d, h.bundleVers[targetID], d != ""
}
func (h *stubControlHost) ListScripts(context.Context) ([]release.ScriptDescriptor, error) {
	return nil, nil
}
func (h *stubControlHost) ExecuteScript(context.Context, release.ScriptExecRequest) (release.ScriptExecResult, error) {
	return release.ScriptExecResult{}, nil
}

func makeVerifiedMultiTargetFeed(now time.Time) release.VerifiedIndex {
	hash := strings.Repeat("a", 64)
	return release.VerifiedIndex{
		Channel:         "stable",
		LatestVersion:   "1.4.0",
		EffectiveDocURL: "https://ota.example.org/index.json",
		EffectiveBase:   "https://ota.example.org/",
		MatchedKeyID:    "key1",
		Index: release.UpdateIndex{
			SchemaVersion: 2,
			Product:       "dokidoki",
			Sequence:      10,
			GeneratedAt:   now,
		},
		Releases: []release.ReleaseEntry{
			{
				Version:     "1.4.0",
				PublishedAt: now,
				Resources: []release.ResourceSpec{
					{
						ID:        "srv-bin",
						Component: "dokidoki-server",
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
					{
						ID:        "edge-bundle",
						Component: "dokidoki-edge",
						Kind:      "bundle",
						Match:     release.ResourceSelector{OS: "*", Arch: "*"},
						URL:       "v1.4.0/edge.tar.zst",
						Size:      6,
						Digest:    "sha256:" + hash,
						Format:    "tar.zst",
						Extract:   release.ExtractSpec{Mode: "directory"},
					},
				},
			},
		},
	}
}

func TestRemoteRollbackVerifiesConvergenceAndReportsFailureHonestly(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

	t.Run("rollback webhook dispatch failure marks operation manual_intervention_required instead of fake succeeded", func(t *testing.T) {
		store := newTestControlStore()
		_ = store.UpsertTarget(t.Context(), TargetRecord{
			TargetID:       "edge-a",
			DisplayName:    "Edge A",
			Component:      "dokidoki-edge",
			Driver:         release.DriverRemoteWebhook,
			BatchOrder:     0,
			CurrentVersion: "1.3.0",
			Remote: &RemoteWebhookConfig{
				ApplyWebhookURL:    "http://10.0.0.10:9000/apply",
				RollbackWebhookURL: "http://10.0.0.10:9000/rollback",
				VersionProbeURL:    "http://10.0.0.10:9000/version",
				AuthMode:           "hmac_secret",
				HMACSecret:         "cluster-secret-a",
			},
		})
		_ = store.UpsertTarget(t.Context(), TargetRecord{
			TargetID:       "edge-b",
			DisplayName:    "Edge B",
			Component:      "dokidoki-edge",
			Driver:         release.DriverRemoteWebhook,
			BatchOrder:     1,
			CurrentVersion: "1.3.0",
			Remote: &RemoteWebhookConfig{
				ApplyWebhookURL: "http://10.0.0.11:9000/apply",
				AuthMode:        "none",
			},
		})

		var edgeAVerMu sync.Mutex
		edgeAVer := "1.3.0"

		svc := &Service{
			Store: store,
			Feed:  &stubControlFeed{verified: makeVerifiedMultiTargetFeed(now)},
			Host: &stubControlHost{
				tempRoot: t.TempDir(),
				status:   release.HostStatus{Mode: release.ModeManaged, ActiveVersion: "1.3.0", Phase: release.PhaseIdle},
			},
			RuntimeCfg: staticRuntimeCfg{raw: map[string]any{
				"convergencePollIntervalSeconds": 1,
				"convergenceTimeoutSeconds":      10,
			}},
			Audit:  noopAuditRecorder{},
			Random: rand.Reader,
			OutboundPost: func(_ context.Context, targetURL string, headers map[string]string, body []byte, _ time.Duration) (int, error) {
				switch targetURL {
				case "http://10.0.0.10:9000/apply":
					// Verify HMAC secret was preserved for execution (not wiped by read sanitizer)!
					if !VerifyWebhookHMAC("cluster-secret-a", headers[webhookTimestampHeader], headers[webhookSignatureHeader], body, time.Now().UTC()) {
						return http.StatusUnauthorized, nil
					}
					edgeAVerMu.Lock()
					edgeAVer = "1.4.0"
					edgeAVerMu.Unlock()
					return http.StatusAccepted, nil
				case "http://10.0.0.11:9000/apply":
					return http.StatusBadGateway, nil
				case "http://10.0.0.10:9000/rollback":
					return 0, errors.New("rollback connection refused")
				default:
					return http.StatusNotFound, nil
				}
			},
			OutboundGet: func(_ context.Context, targetURL string, _ int64, _ time.Duration) (int, []byte, error) {
				if targetURL == "http://10.0.0.10:9000/version" {
					edgeAVerMu.Lock()
					v := edgeAVer
					edgeAVerMu.Unlock()
					return http.StatusOK, []byte(`{"version":"` + v + `"}`), nil
				}
				return http.StatusNotFound, nil, nil
			},
		}

		res := svc.ApplyRelease(t.Context(), "0194f000-0000-7000-8000-000000000001", ApplyInput{
			Action:  "upgrade",
			Version: "1.4.0",
		})
		if res.Outcome != OutcomeOK {
			t.Fatalf("ApplyRelease outcome=%v err=%v", res.Outcome, res.Err)
		}

		var finalOp OperationRecord
		deadline := time.Now().Add(6 * time.Second)
		for time.Now().Before(deadline) {
			op, ok, _ := store.GetOperation(t.Context(), res.Value.OperationID)
			if ok && op.CompletedAt != nil {
				finalOp = op
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if finalOp.CompletedAt == nil {
			t.Fatalf("operation did not reach terminal state; last=%+v", finalOp)
		}
		if finalOp.Status != "manual_intervention_required" {
			t.Fatalf("expected status manual_intervention_required when remote rollback fails, got %q", finalOp.Status)
		}
		foundFailedVerify := false
		for _, rc := range finalOp.Receipts {
			if rc.TargetID == "edge-a" && rc.Phase == release.ExecPhaseVerifyingRollback {
				if rc.Status == release.PhaseStatusSucceeded {
					t.Fatalf("must not emit fake verifying_rollback succeeded when rollback dispatch failed: %+v", rc)
				}
				if rc.Status == release.PhaseStatusFailed && rc.ReasonCode == "remote_rollback_dispatch_failed" {
					foundFailedVerify = true
				}
			}
		}
		if !foundFailedVerify {
			t.Fatalf("expected verifying_rollback failed receipt with remote_rollback_dispatch_failed, got %+v", finalOp.Receipts)
		}
	})

	t.Run("rollback webhook awaits remote convergence back to previous version before marking rolled_back", func(t *testing.T) {
		store := newTestControlStore()
		_ = store.UpsertTarget(t.Context(), TargetRecord{
			TargetID:       "edge-a",
			DisplayName:    "Edge A",
			Component:      "dokidoki-edge",
			Driver:         release.DriverRemoteWebhook,
			BatchOrder:     0,
			CurrentVersion: "1.3.0",
			Remote: &RemoteWebhookConfig{
				ApplyWebhookURL:    "http://10.0.0.10:9000/apply",
				RollbackWebhookURL: "http://10.0.0.10:9000/rollback",
				VersionProbeURL:    "http://10.0.0.10:9000/version",
				AuthMode:           "hmac_secret",
				HMACSecret:         "cluster-secret-a",
			},
		})
		_ = store.UpsertTarget(t.Context(), TargetRecord{
			TargetID:       "edge-b",
			DisplayName:    "Edge B",
			Component:      "dokidoki-edge",
			Driver:         release.DriverRemoteWebhook,
			BatchOrder:     1,
			CurrentVersion: "1.3.0",
			Remote: &RemoteWebhookConfig{
				ApplyWebhookURL: "http://10.0.0.11:9000/apply",
				AuthMode:        "none",
			},
		})

		var edgeAVerMu sync.Mutex
		edgeAVer := "1.3.0"
		var rollbackPayload remoteDispatchPayload

		svc := &Service{
			Store: store,
			Feed:  &stubControlFeed{verified: makeVerifiedMultiTargetFeed(now)},
			Host: &stubControlHost{
				tempRoot: t.TempDir(),
				status:   release.HostStatus{Mode: release.ModeManaged, ActiveVersion: "1.3.0", Phase: release.PhaseIdle},
			},
			RuntimeCfg: staticRuntimeCfg{raw: map[string]any{
				"convergencePollIntervalSeconds": 1,
				"convergenceTimeoutSeconds":      10,
			}},
			Audit:  noopAuditRecorder{},
			Random: rand.Reader,
			OutboundPost: func(_ context.Context, targetURL string, headers map[string]string, body []byte, _ time.Duration) (int, error) {
				switch targetURL {
				case "http://10.0.0.10:9000/apply":
					edgeAVerMu.Lock()
					edgeAVer = "1.4.0"
					edgeAVerMu.Unlock()
					return http.StatusAccepted, nil
				case "http://10.0.0.11:9000/apply":
					return http.StatusInternalServerError, nil
				case "http://10.0.0.10:9000/rollback":
					if !VerifyWebhookHMAC("cluster-secret-a", headers[webhookTimestampHeader], headers[webhookSignatureHeader], body, time.Now().UTC()) {
						return http.StatusUnauthorized, nil
					}
					_ = json.Unmarshal(body, &rollbackPayload)
					edgeAVerMu.Lock()
					edgeAVer = "1.3.0"
					edgeAVerMu.Unlock()
					return http.StatusAccepted, nil
				default:
					return http.StatusNotFound, nil
				}
			},
			OutboundGet: func(_ context.Context, targetURL string, _ int64, _ time.Duration) (int, []byte, error) {
				if targetURL == "http://10.0.0.10:9000/version" {
					edgeAVerMu.Lock()
					v := edgeAVer
					edgeAVerMu.Unlock()
					return http.StatusOK, []byte(`{"version":"` + v + `"}`), nil
				}
				return http.StatusNotFound, nil, nil
			},
		}

		res := svc.ApplyRelease(t.Context(), "0194f000-0000-7000-8000-000000000001", ApplyInput{
			Action:  "upgrade",
			Version: "1.4.0",
		})
		if res.Outcome != OutcomeOK {
			t.Fatalf("ApplyRelease outcome=%v err=%v", res.Outcome, res.Err)
		}

		var finalOp OperationRecord
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) {
			op, ok, _ := store.GetOperation(t.Context(), res.Value.OperationID)
			if ok && op.CompletedAt != nil {
				finalOp = op
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if finalOp.Status != "rolled_back" {
			t.Fatalf("expected rolled_back after verified remote rollback convergence, got %q (%+v)", finalOp.Status, finalOp)
		}
		if rollbackPayload.TargetVersion != "1.3.0" || rollbackPayload.FromVersion != "1.4.0" {
			t.Fatalf("unexpected rollback payload: %+v", rollbackPayload)
		}
		persistedEdgeA, _, _ := store.GetTarget(t.Context(), "edge-a")
		if persistedEdgeA.CurrentVersion != "1.3.0" {
			t.Fatalf("expected edge-a CurrentVersion reverted to 1.3.0, got %q", persistedEdgeA.CurrentVersion)
		}
	})
}

func TestMultiBatchPostRestartRehydratesPriorUndosAndReportsPartialFleetHonestly(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	store := newTestControlStore()
	host := &stubControlHost{
		tempRoot: t.TempDir(),
		status: release.HostStatus{
			Mode:          release.ModeManaged,
			ActiveVersion: "1.4.0", // Batch 0 daemon already upgraded and restarted on 1.4.0!
			Phase:         release.PhaseSucceeded,
		},
		bundleVers: map[string]string{"web-spa": "1.4.0"},
		bundleDirs: map[string]string{"web-spa": "/tmp/web-spa-1.4.0"},
	}

	_ = store.UpsertTarget(t.Context(), TargetRecord{
		TargetID:       "primary-server",
		DisplayName:    "Primary Server",
		Component:      "dokidoki-server",
		Driver:         release.DriverManagedDaemon,
		BatchOrder:     0,
		CurrentVersion: "1.4.0",
	})
	_ = store.UpsertTarget(t.Context(), TargetRecord{
		TargetID:       "web-spa",
		DisplayName:    "Web SPA",
		Component:      "dokidoki-edge",
		Driver:         release.DriverHostedDirectory,
		BatchOrder:     0,
		CurrentVersion: "1.4.0",
	})
	_ = store.UpsertTarget(t.Context(), TargetRecord{
		TargetID:       "edge-remote",
		DisplayName:    "Edge Remote",
		Component:      "dokidoki-edge",
		Driver:         release.DriverRemoteWebhook,
		BatchOrder:     1,
		CurrentVersion: "1.3.0",
		Remote: &RemoteWebhookConfig{
			ApplyWebhookURL: "http://10.0.0.50:9000/apply",
			AuthMode:        "none",
		},
	})

	// Persist a pending operation as it exists right after Batch 0 daemon restart (Batch 0 web-spa succeeded, server handover_restarting -> succeeded, Batch 1 pending).
	opID := "0194f000-0000-7000-8000-000000000777"
	_ = store.CreateOperation(t.Context(), OperationRecord{
		OperationID:    opID,
		Action:         "upgrade",
		Channel:        "stable",
		FromVersion:    "1.3.0",
		TargetVersion:  "1.4.0",
		Status:         "handover_restarting",
		CurrentBatch:   0,
		TotalBatches:   2,
		Percent:        60,
		ActorAccountID: "0194f000-0000-7000-8000-000000000001",
		Targets: []TargetProgressSnapshot{
			{
				TargetID:      "web-spa",
				Component:     "dokidoki-edge",
				Driver:        release.DriverHostedDirectory,
				BatchIndex:    0,
				FromVersion:   "1.3.0",
				TargetVersion: "1.4.0",
				Phase:         release.ExecPhasePostSwitch,
				Status:        "succeeded",
				Percent:       100,
				UpdatedAt:     now,
			},
			{
				TargetID:      "primary-server",
				Component:     "dokidoki-server",
				Driver:        release.DriverManagedDaemon,
				BatchIndex:    0,
				FromVersion:   "1.3.0",
				TargetVersion: "1.4.0",
				Phase:         release.ExecPhaseDraining,
				Status:        "handover_restarting",
				Percent:       60,
				UpdatedAt:     now,
			},
			{
				TargetID:      "edge-remote",
				Component:     "dokidoki-edge",
				Driver:        release.DriverRemoteWebhook,
				BatchIndex:    1,
				FromVersion:   "1.3.0",
				TargetVersion: "1.4.0",
				Phase:         release.ExecPhasePreflight,
				Status:        "pending",
				Percent:       8,
				UpdatedAt:     now,
			},
		},
		CreatedAt: now,
	})

	svc := &Service{
		Store:  store,
		Feed:   &stubControlFeed{verified: makeVerifiedMultiTargetFeed(now)},
		Host:   host,
		Audit:  noopAuditRecorder{},
		Random: rand.Reader,
		OutboundPost: func(context.Context, string, map[string]string, []byte, time.Duration) (int, error) {
			// Batch 1 remote target fails!
			return http.StatusServiceUnavailable, nil
		},
	}

	// Simulate post-restart lifecycle boot!
	svc.reconcileAndResumeOperations(t.Context())

	var finalOp OperationRecord
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		op, ok, _ := store.GetOperation(t.Context(), opID)
		if ok && op.CompletedAt != nil {
			finalOp = op
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if finalOp.CompletedAt == nil {
		t.Fatalf("resumed multi-batch operation did not complete; last=%+v", finalOp)
	}
	// 1. Rehydrated Batch 0 non-daemon target (web-spa) MUST be rolled back to 1.3.0!
	if _, activeVer, _ := host.ResolveHostedBundleDir("web-spa"); activeVer != "1.3.0" {
		t.Fatalf("expected rehydrated Batch 0 web-spa bundle rolled back to 1.3.0, got %q", activeVer)
	}
	// 2. Because Batch 0 managed_daemon already committed 1.4.0 across restart and cannot auto-rollback without supervisor intent,
	// operation status MUST honestly report manual_intervention_required (partial fleet), NEVER fake rolled_back!
	if finalOp.Status != "manual_intervention_required" {
		t.Fatalf("expected manual_intervention_required for partial-fleet post-restart failure, got %q", finalOp.Status)
	}
}
