package topology_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/system/storage/internal/topology"
)

type sealedFakeAdmin struct {
	mu          sync.Mutex
	activeKeyID string
	schemas     []runtimecfg.SchemaSpec
	sealedDocs  map[string]runtimecfg.NamespaceRecord
	flags       map[string]runtimecfg.FeatureFlag
	snaps       map[string]*memRawSnapshot
	failRestore error
}

func newSealedFakeAdmin(activeKeyID string, extraSchemas ...runtimecfg.SchemaSpec) *sealedFakeAdmin {
	specs := []runtimecfg.SchemaSpec{
		topology.SchemaSpec(),
		topology.BackupPolicySchemaSpec(),
		topology.MigrationsSchemaSpec(),
	}
	specs = append(specs, extraSchemas...)
	return &sealedFakeAdmin{
		activeKeyID: activeKeyID,
		schemas:     specs,
		sealedDocs:  map[string]runtimecfg.NamespaceRecord{},
		flags:       map[string]runtimecfg.FeatureFlag{},
		snaps:       map[string]*memRawSnapshot{},
	}
}

func (a *sealedFakeAdmin) ListSchemas() []runtimecfg.SchemaSpec {
	return slices.Clone(a.schemas)
}

func (a *sealedFakeAdmin) LookupSchema(ns string) (runtimecfg.SchemaSpec, bool) {
	for _, s := range a.schemas {
		if s.Namespace == ns {
			return s, true
		}
	}
	return runtimecfg.SchemaSpec{}, false
}

func (a *sealedFakeAdmin) ClusterStatus() runtimecfg.ClusterStatus {
	return runtimecfg.ClusterStatus{StoreID: "control_local", Driver: "sqlite"}
}

func (a *sealedFakeAdmin) Reload(context.Context) (runtimecfg.ClusterStatus, error) {
	return a.ClusterStatus(), nil
}

func (a *sealedFakeAdmin) Evaluate(context.Context, string, runtimecfg.FlagSubject) (runtimecfg.FlagResult, error) {
	return runtimecfg.FlagResult{Reason: "not_found"}, nil
}

func (a *sealedFakeAdmin) SubscribeNamespace(namespace string) runtimecfg.RawSnapshot {
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.snaps[namespace]
	if !ok {
		s = newMemRawSnapshot()
		a.snaps[namespace] = s
	}
	return s
}

func (a *sealedFakeAdmin) GetRaw(_ context.Context, namespace string) ([]byte, int64, bool, error) {
	a.mu.Lock()
	rec, ok := a.sealedDocs[namespace]
	a.mu.Unlock()
	if !ok {
		return nil, 0, false, nil
	}
	spec, hasSpec := a.LookupSchema(namespace)
	vals := runtimecfg.CloneValues(rec.Values)
	if hasSpec {
		for _, f := range spec.Fields {
			if f.Sensitive {
				if s, ok := vals[f.Key].(string); ok && strings.HasPrefix(s, "enc:v1:"+a.activeKeyID+":") {
					vals[f.Key] = strings.TrimPrefix(s, "enc:v1:"+a.activeKeyID+":")
				}
			}
		}
	}
	raw, _ := json.Marshal(vals)
	return raw, rec.Version, true, nil
}

func (a *sealedFakeAdmin) GetNamespace(_ context.Context, namespace string) (runtimecfg.NamespaceRecord, bool, error) {
	a.mu.Lock()
	rec, ok := a.sealedDocs[namespace]
	a.mu.Unlock()
	if !ok {
		return runtimecfg.NamespaceRecord{}, false, nil
	}
	redacted := runtimecfg.CloneValues(rec.Values)
	if spec, hasSpec := a.LookupSchema(namespace); hasSpec {
		for _, f := range spec.Fields {
			if f.Sensitive {
				if s, isStr := redacted[f.Key].(string); isStr && s != "" {
					redacted[f.Key] = "********"
				}
			}
		}
	}
	raw, _ := json.Marshal(redacted)
	rec.Values = redacted
	rec.RawJSON = raw
	return rec, true, nil
}

func (a *sealedFakeAdmin) PutNamespace(_ context.Context, namespace string, values map[string]any, opts runtimecfg.PutNamespaceOptions) (runtimecfg.NamespaceRecord, error) {
	spec, ok := a.LookupSchema(namespace)
	if !ok {
		return runtimecfg.NamespaceRecord{}, runtimecfg.ErrNotFound
	}
	a.mu.Lock()
	cur, exists := a.sealedDocs[namespace]
	var curVer int64
	if exists {
		curVer = cur.Version
	}
	if opts.ExpectedVersion != nil && *opts.ExpectedVersion != curVer {
		a.mu.Unlock()
		return runtimecfg.NamespaceRecord{}, runtimecfg.ErrVersionConflict
	}
	sealed := runtimecfg.CloneValues(values)
	for _, f := range spec.Fields {
		if !f.Sensitive {
			continue
		}
		s, _ := sealed[f.Key].(string)
		if s == "********" {
			if exists {
				sealed[f.Key] = cur.Values[f.Key]
			} else {
				delete(sealed, f.Key)
			}
			continue
		}
		if s != "" && !strings.HasPrefix(s, "enc:v1:") {
			sealed[f.Key] = "enc:v1:" + a.activeKeyID + ":" + s
		}
	}
	raw, _ := json.Marshal(sealed)
	next := runtimecfg.NamespaceRecord{
		Namespace:  namespace,
		Version:    curVer + 1,
		Values:     sealed,
		RawJSON:    raw,
		UpdatedBy:  opts.ActorAccountID,
		ChangeNote: opts.ChangeNote,
	}
	a.sealedDocs[namespace] = next
	snap := a.snaps[namespace]
	a.mu.Unlock()

	if snap != nil {
		plainRaw, _, _, _ := a.GetRaw(context.Background(), namespace)
		snap.publish(plainRaw, next.Version)
	}
	outRec, _, _ := a.GetNamespace(context.Background(), namespace)
	return outRec, nil
}

func (a *sealedFakeAdmin) ExportSealedNamespaces(_ context.Context) (string, []runtimecfg.SealedNamespaceSnapshot, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	keys := slices.Sorted(maps.Keys(a.sealedDocs))
	var out []runtimecfg.SealedNamespaceSnapshot
	for _, k := range keys {
		rec := a.sealedDocs[k]
		out = append(out, runtimecfg.SealedNamespaceSnapshot{
			Namespace:      rec.Namespace,
			Version:        rec.Version,
			RawSealedJSON:  slices.Clone(rec.RawJSON),
			UpdatedBy:      rec.UpdatedBy,
			ChangeNote:     rec.ChangeNote,
			UpdatedAtMilli: rec.UpdatedAtMilli,
		})
	}
	return a.activeKeyID, out, nil
}

func (a *sealedFakeAdmin) RestoreSealedNamespaces(_ context.Context, snapshots []runtimecfg.SealedNamespaceSnapshot, actor string) error {
	if a.failRestore != nil {
		return a.failRestore
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, snap := range snapshots {
		if _, ok := a.LookupSchema(snap.Namespace); !ok {
			continue
		}
		var vals map[string]any
		if err := json.Unmarshal(snap.RawSealedJSON, &vals); err != nil {
			return err
		}
		for _, v := range vals {
			if s, ok := v.(string); ok && strings.HasPrefix(s, "enc:v1:") && !strings.HasPrefix(s, "enc:v1:"+a.activeKeyID+":") {
				return errors.New("master key mismatch")
			}
		}
		curVer := a.sealedDocs[snap.Namespace].Version
		a.sealedDocs[snap.Namespace] = runtimecfg.NamespaceRecord{
			Namespace:  snap.Namespace,
			Version:    curVer + 1,
			Values:     vals,
			RawJSON:    slices.Clone(snap.RawSealedJSON),
			UpdatedBy:  actor,
			ChangeNote: "restored sealed snapshot",
		}
	}
	return nil
}

func (a *sealedFakeAdmin) ListNamespaceRevisions(context.Context, string, int, int) ([]runtimecfg.NamespaceRevision, int64, error) {
	return nil, 0, nil
}
func (a *sealedFakeAdmin) RollbackNamespace(context.Context, string, int64, string, string) (runtimecfg.NamespaceRecord, error) {
	return runtimecfg.NamespaceRecord{}, errors.New("unused")
}

func (a *sealedFakeAdmin) ListFlags(_ context.Context, page, pageSize int) ([]runtimecfg.FeatureFlag, int64, error) {
	if page < 1 {
		page = 1
	}
	// Mimic real controlconfig.Service.ListFlags pageSize clamp (1..100, else 20)!
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	a.mu.Lock()
	keys := slices.Sorted(maps.Keys(a.flags))
	all := make([]runtimecfg.FeatureFlag, 0, len(keys))
	for _, k := range keys {
		all = append(all, a.flags[k])
	}
	a.mu.Unlock()

	total := int64(len(all))
	start := (page - 1) * pageSize
	if start >= len(all) {
		return []runtimecfg.FeatureFlag{}, total, nil
	}
	end := min(start+pageSize, len(all))
	return all[start:end], total, nil
}

func (a *sealedFakeAdmin) GetFlag(_ context.Context, key string) (runtimecfg.FeatureFlag, bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	fl, ok := a.flags[key]
	return fl, ok, nil
}

func (a *sealedFakeAdmin) CreateFlag(_ context.Context, in runtimecfg.CreateFlagInput) (runtimecfg.FeatureFlag, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, exists := a.flags[in.Key]; exists {
		return runtimecfg.FeatureFlag{}, runtimecfg.ErrAlreadyExists
	}
	fl := runtimecfg.FeatureFlag{
		Key:            in.Key,
		Description:    in.Description,
		Enabled:        in.Enabled,
		KillSwitch:     in.KillSwitch,
		RolloutPercent: in.RolloutPercent,
		Variant:        in.Variant,
		Version:        1,
	}
	a.flags[in.Key] = fl
	return fl, nil
}

func (a *sealedFakeAdmin) UpdateFlag(_ context.Context, key string, in runtimecfg.PatchFlagInput) (runtimecfg.FeatureFlag, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	fl, exists := a.flags[key]
	if !exists {
		return runtimecfg.FeatureFlag{}, runtimecfg.ErrNotFound
	}
	if in.Description != nil {
		fl.Description = *in.Description
	}
	if in.Enabled != nil {
		fl.Enabled = *in.Enabled
	}
	if in.KillSwitch != nil {
		fl.KillSwitch = *in.KillSwitch
	}
	if in.RolloutPercent != nil {
		fl.RolloutPercent = *in.RolloutPercent
	}
	fl.Version++
	a.flags[key] = fl
	return fl, nil
}

func (a *sealedFakeAdmin) DeleteFlag(_ context.Context, key, _, _ string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.flags, key)
	return nil
}

func (a *sealedFakeAdmin) SetKillSwitch(context.Context, string, bool, string, string) (runtimecfg.FeatureFlag, error) {
	return runtimecfg.FeatureFlag{}, errors.New("unused")
}

type memBlobObj struct {
	data        []byte
	contentType string
}

type memBlobStore struct {
	mu   sync.Mutex
	objs map[string]memBlobObj
}

func newMemBlobStore() *memBlobStore {
	return &memBlobStore{objs: map[string]memBlobObj{}}
}

func (m *memBlobStore) DriverName() string { return "memblob" }

func (m *memBlobStore) PutObject(_ context.Context, in objectstore.PutInput) (objectstore.ObjectInfo, error) {
	raw, err := io.ReadAll(in.Body)
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	sum := sha256.Sum256(raw)
	m.mu.Lock()
	m.objs[in.Key] = memBlobObj{data: raw, contentType: in.ContentType}
	m.mu.Unlock()
	return objectstore.ObjectInfo{
		Key:         in.Key,
		Size:        int64(len(raw)),
		ContentType: in.ContentType,
		ETag:        hex.EncodeToString(sum[:8]),
	}, nil
}

func (m *memBlobStore) GetObject(_ context.Context, in objectstore.GetInput) (objectstore.GetOutput, error) {
	m.mu.Lock()
	obj, ok := m.objs[in.Key]
	m.mu.Unlock()
	if !ok {
		return objectstore.GetOutput{}, objectstore.ErrNotFound
	}
	cp := slices.Clone(obj.data)
	return objectstore.GetOutput{
		Body: io.NopCloser(bytes.NewReader(cp)),
		Info: objectstore.ObjectInfo{
			Key:         in.Key,
			Size:        int64(len(cp)),
			ContentType: obj.contentType,
		},
	}, nil
}

func (m *memBlobStore) HeadObject(_ context.Context, key string) (objectstore.ObjectInfo, error) {
	m.mu.Lock()
	obj, ok := m.objs[key]
	m.mu.Unlock()
	if !ok {
		return objectstore.ObjectInfo{}, objectstore.ErrNotFound
	}
	return objectstore.ObjectInfo{Key: key, Size: int64(len(obj.data)), ContentType: obj.contentType}, nil
}

func (m *memBlobStore) DeleteObject(_ context.Context, key string) error {
	m.mu.Lock()
	delete(m.objs, key)
	m.mu.Unlock()
	return nil
}

func (m *memBlobStore) ListPrefix(_ context.Context, prefix string, maxKeys int, contToken string) (objectstore.ListOutput, error) {
	m.mu.Lock()
	keys := slices.Sorted(maps.Keys(m.objs))
	var items []objectstore.ObjectInfo
	for _, k := range keys {
		if strings.HasPrefix(k, prefix) && (contToken == "" || k > contToken) {
			items = append(items, objectstore.ObjectInfo{
				Key:         k,
				Size:        int64(len(m.objs[k].data)),
				ContentType: m.objs[k].contentType,
			})
		}
	}
	m.mu.Unlock()
	if maxKeys <= 0 || maxKeys >= len(items) {
		return objectstore.ListOutput{Objects: items}, nil
	}
	return objectstore.ListOutput{
		Objects:               items[:maxKeys],
		Truncated:             true,
		NextContinuationToken: items[maxKeys-1].Key,
	}, nil
}

func (m *memBlobStore) PresignPut(context.Context, objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, objectstore.ErrUnavailable
}
func (m *memBlobStore) PresignGet(context.Context, objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, objectstore.ErrUnavailable
}
func (m *memBlobStore) InitMultipart(context.Context, string, string) (objectstore.MultipartInit, error) {
	return objectstore.MultipartInit{}, objectstore.ErrUnavailable
}
func (m *memBlobStore) PresignUploadPart(context.Context, string, string, int32, time.Duration) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, objectstore.ErrUnavailable
}
func (m *memBlobStore) CompleteMultipart(context.Context, string, string, []objectstore.CompletedPart) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, objectstore.ErrUnavailable
}
func (m *memBlobStore) AbortMultipart(context.Context, string, string) error {
	return objectstore.ErrUnavailable
}

func TestDefaultBackupPolicySafePreUpdateAndPanoramicCleanNodeRestoreWithCASGC(t *testing.T) {
	ctx := t.Context()
	dataDir := t.TempDir()
	mailSchema := runtimecfg.SchemaSpec{
		Namespace: "integrations.maildelivery",
		Owner:     "integrations.maildelivery",
		Fields: []runtimecfg.FieldSpec{
			{Key: "smtpHost", Type: runtimecfg.TypeString, Default: "", HotReload: true, ReloadMode: runtimecfg.ReloadHot},
			{Key: "smtpPassword", Type: runtimecfg.TypeString, Default: "", Sensitive: true, HotReload: true, ReloadMode: runtimecfg.ReloadHot},
		},
	}

	srcAdmin := newSealedFakeAdmin("k1", mailSchema)
	srcObjects := newMemBlobStore()
	clk := newManualClock(time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC))
	srcRouter := topology.NewDynamicRouterWithDataDir(baseSingleNodeTopology(), dataDir)

	srcMgr, err := topology.NewManager(topology.ManagerOptions{
		Router:  srcRouter,
		Mutator: srcRouter,
		Admin:   srcAdmin,
		Objects: srcObjects,
		Clock:   clk,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	// 1. Default BackupPolicy must keep PreUpdateHook=true while defaulting IncludeBlobs=false.
	defPol, err := srcMgr.GetBackupPolicy(ctx)
	if err != nil {
		t.Fatalf("GetBackupPolicy: %v", err)
	}
	if !defPol.PreUpdateHook || defPol.IncludeBlobs {
		t.Fatalf("expected default BackupPolicy PreUpdateHook=true and IncludeBlobs=false, got %+v", defPol)
	}

	// 2. Seed sensitive namespace + 45 feature flags (> 20 default clamp) + blobs.
	if _, err := srcAdmin.PutNamespace(ctx, "integrations.maildelivery", map[string]any{
		"smtpHost":     "smtp.dokidoki.example",
		"smtpPassword": "smtp-super-secret-token",
	}, runtimecfg.PutNamespaceOptions{ActorAccountID: "admin-1"}); err != nil {
		t.Fatalf("PutNamespace maildelivery: %v", err)
	}
	for i := 1; i <= 45; i++ {
		if _, err := srcAdmin.CreateFlag(ctx, runtimecfg.CreateFlagInput{
			Key:            fmt.Sprintf("feature.flag.%02d", i),
			Description:    fmt.Sprintf("flag %d", i),
			Enabled:        i%2 == 1,
			RolloutPercent: 100,
		}); err != nil {
			t.Fatalf("CreateFlag %d: %v", i, err)
		}
	}

	blobShared := []byte("shared-blob-payload-across-backups")
	blobOldOnly := []byte("ephemeral-blob-only-in-backup-1")
	sumShared := sha256.Sum256(blobShared)
	sumOldOnly := sha256.Sum256(blobOldOnly)
	hashShared := hex.EncodeToString(sumShared[:])
	hashOldOnly := hex.EncodeToString(sumOldOnly[:])

	if _, err := srcObjects.PutObject(ctx, objectstore.PutInput{
		Key:         "avatar/shared.png",
		Body:        bytes.NewReader(blobShared),
		Size:        int64(len(blobShared)),
		ContentType: "image/png",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := srcObjects.PutObject(ctx, objectstore.PutInput{
		Key:         "avatar/old-only.png",
		Body:        bytes.NewReader(blobOldOnly),
		Size:        int64(len(blobOldOnly)),
		ContentType: "image/png",
	}); err != nil {
		t.Fatal(err)
	}

	// Configure RetainCount=1 so creating backup #2 prunes backup #1 and garbage-collects hashOldOnly!
	if _, err := srcMgr.UpdateBackupPolicy(ctx, storageport.BackupPolicy{
		Enabled:           false,
		CronSchedule:      "0 3 * * *",
		IncludeBlobs:      false,
		VerifyAfterBackup: true,
		RetainCount:       1,
		PreUpdateHook:     true,
	}, "admin-1", "retain 1"); err != nil {
		t.Fatalf("UpdateBackupPolicy: %v", err)
	}

	bkp1, err := srcMgr.CreateBackup(ctx, storageport.BackupRequest{
		Label:        "full-1",
		IncludeBlobs: true,
		Trigger:      "manual",
	}, "admin-1")
	if err != nil {
		t.Fatalf("CreateBackup #1: %v", err)
	}
	casDir := filepath.Join(dataDir, "backups", "_cas_blobs")
	if _, err := os.Stat(filepath.Join(casDir, hashShared+".blob")); err != nil {
		t.Fatalf("expected shared CAS blob on disk: %v", err)
	}
	if _, err := os.Stat(filepath.Join(casDir, hashOldOnly+".blob")); err != nil {
		t.Fatalf("expected old-only CAS blob on disk after backup #1: %v", err)
	}

	// Delete avatar/old-only.png and take backup #2 (with RetainCount=1 -> prunes bkp1 + GCs unreferenced hashOldOnly.blob).
	if err := srcObjects.DeleteObject(ctx, "avatar/old-only.png"); err != nil {
		t.Fatal(err)
	}
	clk.Set(clk.Now().Add(1 * time.Minute))
	bkp2, err := srcMgr.CreateBackup(ctx, storageport.BackupRequest{
		Label:        "full-2",
		IncludeBlobs: true,
		Trigger:      "manual",
	}, "admin-1")
	if err != nil {
		t.Fatalf("CreateBackup #2: %v", err)
	}
	if bkp2.ID == bkp1.ID {
		t.Fatal("expected distinct backup IDs")
	}

	if _, err := os.Stat(filepath.Join(casDir, hashOldOnly+".blob")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected unreferenced CAS blob %s.blob to be garbage-collected after pruning bkp1, stat err=%v", hashOldOnly, err)
	}
	if _, err := os.Stat(filepath.Join(casDir, hashShared+".blob")); err != nil {
		t.Fatalf("expected still-referenced CAS blob %s.blob to survive GC: %v", hashShared, err)
	}

	// 3. Clean-node restore onto brand-new empty control store + empty object store!
	cleanAdmin := newSealedFakeAdmin("k1", mailSchema)
	cleanObjects := newMemBlobStore()
	cleanRouter := topology.NewDynamicRouterWithDataDir(baseSingleNodeTopology(), dataDir)
	cleanMgr, err := topology.NewManager(topology.ManagerOptions{
		Router:  cleanRouter,
		Mutator: cleanRouter,
		Admin:   cleanAdmin,
		Objects: cleanObjects,
		Clock:   clk,
	})
	if err != nil {
		t.Fatalf("NewManager clean: %v", err)
	}

	// Verify restore errors are surfaced and never silently ignored!
	cleanAdmin.failRestore = errors.New("simulated master key mismatch")
	if _, err := cleanMgr.RestoreBackup(ctx, bkp2.ID, "restore-op"); err == nil {
		t.Fatal("expected RestoreBackup to surface control-plane restore error instead of ignoring it")
	}
	cleanAdmin.failRestore = nil

	if _, err := cleanMgr.RestoreBackup(ctx, bkp2.ID, "restore-op"); err != nil {
		t.Fatalf("RestoreBackup on clean node: %v", err)
	}

	// Secret must be preserved losslessly on clean node (NOT wiped or replaced with "********").
	rawMail, _, found, err := cleanAdmin.GetRaw(ctx, "integrations.maildelivery")
	if err != nil || !found || !strings.Contains(string(rawMail), "smtp-super-secret-token") {
		t.Fatalf("clean-node restore lost encrypted secret! found=%v raw=%s err=%v", found, string(rawMail), err)
	}

	// All 45 feature flags must be restored (not truncated at 20!).
	page1, totalFlags, err := cleanAdmin.ListFlags(ctx, 1, 100)
	if err != nil || totalFlags != 45 || len(page1) != 45 {
		t.Fatalf("expected all 45 feature flags restored on clean node, got len=%d total=%d err=%v", len(page1), totalFlags, err)
	}

	// Streamed CAS blob must be restored into clean object store.
	gotBlob, err := cleanObjects.GetObject(ctx, objectstore.GetInput{Key: "avatar/shared.png"})
	if err != nil {
		t.Fatalf("expected restored blob avatar/shared.png: %v", err)
	}
	gotData, _ := io.ReadAll(gotBlob.Body)
	_ = gotBlob.Body.Close()
	if !bytes.Equal(gotData, blobShared) {
		t.Fatalf("restored blob payload mismatch: got %q want %q", gotData, blobShared)
	}
}

type fencedTestDataGov struct {
	migrator       *fakeMigrator
	lastRollbackID string
	lastFenceID    string
	hadFreezeHook  bool
	freezeTokens   []string
}

func (g *fencedTestDataGov) NodeHealthStatuses() []storageport.NodeHealthView { return nil }
func (g *fencedTestDataGov) SetNodeCordon(string, bool) (storageport.NodeHealthView, bool) {
	return storageport.NodeHealthView{}, false
}
func (g *fencedTestDataGov) ExportPanoramicDatastores(context.Context, string) ([]string, int, int64, error) {
	return nil, 0, 0, nil
}
func (g *fencedTestDataGov) VerifyPanoramicDatastores(context.Context, string) error  { return nil }
func (g *fencedTestDataGov) RestorePanoramicDatastores(context.Context, string) error { return nil }
func (g *fencedTestDataGov) CloneToEndpoint(context.Context, storageport.CloneRequest) (int, int64, int64, error) {
	return 0, 0, 0, nil
}
func (g *fencedTestDataGov) ListExplorerCollections(context.Context) ([]storageport.ExplorerCollectionSummary, error) {
	return nil, nil
}
func (g *fencedTestDataGov) QueryExplorerRecords(context.Context, storageport.ExplorerQueryRequest) (storageport.ExplorerQueryResult, error) {
	return storageport.ExplorerQueryResult{}, nil
}

func (g *fencedTestDataGov) ControlMigration(
	ctx context.Context,
	id string,
	action storageport.MigrationAction,
	_ int64,
	actor string,
	onRollback func(ctx context.Context, mig storageport.MigrationStatus) error,
) (storageport.MigrationStatus, error) {
	return g.RollbackMigrationFenced(ctx, id, actor, "", nil, onRollback)
}

func (g *fencedTestDataGov) RollbackMigrationFenced(
	ctx context.Context,
	id, actor, clusterFenceID string,
	onFreeze func(ctx context.Context, freeze storageport.WriteFreeze) (func(context.Context), error),
	onRollback func(ctx context.Context, mig storageport.MigrationStatus) error,
) (storageport.MigrationStatus, error) {
	g.lastRollbackID = id
	g.lastFenceID = clusterFenceID
	g.hadFreezeHook = onFreeze != nil
	st, ok, _ := g.migrator.GetMigration(ctx, id)
	if !ok {
		return storageport.MigrationStatus{}, storageport.ErrMigrationNotFound
	}
	if onFreeze != nil {
		unfreeze, err := onFreeze(ctx, storageport.WriteFreeze{
			ScopeKind:     st.ScopeKind,
			Target:        st.Target,
			SourceStoreID: st.TargetStoreID,
		})
		if err != nil {
			return st, err
		}
		if unfreeze != nil {
			defer unfreeze(ctx)
		}
	}
	if err := onRollback(ctx, st); err != nil {
		return st, err
	}
	st.State = "rolled_back"
	st.CanRollback = false
	g.migrator.history[id] = st
	return st, nil
}

func TestManagerPoolMigrationFencedRollbackAndActiveWriteFreezeDrain(t *testing.T) {
	ctx := t.Context()
	haTop := storageport.Topology{
		ClusterMode: storageport.ClusterStatelessHA,
		Stores: map[string]storageport.Endpoint{
			"ctrl_pg": {
				ID: "ctrl_pg", Driver: "postgresql", Kind: storageport.KindRelational, Locality: storageport.LocalityNetworkShared, URI: "postgresql://pg:5432/ctrl",
			},
			"pg_src": {
				ID: "pg_src", Driver: "postgresql", Kind: storageport.KindRelational, Locality: storageport.LocalityNetworkShared, URI: "postgresql://pg:5432/src",
			},
			"pg_dst": {
				ID: "pg_dst", Driver: "postgresql", Kind: storageport.KindRelational, Locality: storageport.LocalityNetworkShared, URI: "postgresql://pg:5432/dst",
			},
		},
		Pools: map[string]storageport.StoragePool{
			"pool_src": {ID: "pool_src", Kind: storageport.KindRelational, Primary: "pg_src"},
			"pool_dst": {ID: "pool_dst", Kind: storageport.KindRelational, Primary: "pg_dst"},
		},
		Bindings: storageport.Bindings{
			Config:  "ctrl_pg",
			Default: "pool_src",
		},
	}

	admin := newSealedFakeAdmin("k1")
	router := topology.NewDynamicRouterWithDataDir(haTop, t.TempDir())
	clk := newManualClock(time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC))
	migrator := &fakeMigrator{}
	dsGov := &fencedTestDataGov{migrator: migrator}

	// Register an in-flight local write subscriber on router to verify active write-drain barrier!
	var drainedTokens []string
	var drainMu sync.Mutex
	_, unsubFreeze := router.SubscribeWriteFreeze(func(_ context.Context, freeze storageport.WriteFreeze) error {
		if freeze.Token != "" {
			time.Sleep(15 * time.Millisecond) // Simulate finishing an in-flight local SQL transaction.
			drainMu.Lock()
			drainedTokens = append(drainedTokens, freeze.Token)
			drainMu.Unlock()
		}
		return nil
	})
	defer unsubFreeze()

	propWait := 30 * time.Millisecond
	mgr, err := topology.NewManager(topology.ManagerOptions{
		Router:                router,
		Mutator:               router,
		Admin:                 admin,
		Migrator:              migrator,
		DataGovernance:        dsGov,
		Clock:                 clk,
		FreezePropagationWait: &propWait,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	// 1. StartMigration from pool_src -> pool_dst must resolve both pools without ErrStoreNotFound!
	migSt, err := mgr.StartMigration(ctx, storageport.MigrationRequest{
		ScopeKind:     "role",
		Target:        storageport.RoleDefault,
		TargetStoreID: "pool_dst",
	}, "admin-1")
	if err != nil {
		t.Fatalf("StartMigration pool_src -> pool_dst failed: %v", err)
	}
	if migSt.SourceStoreID != "pool_src" || migSt.TargetStoreID != "pool_dst" || router.Snapshot().Bindings.Default != "pool_dst" {
		t.Fatalf("unexpected migration outcome: mig=%+v default=%q", migSt, router.Snapshot().Bindings.Default)
	}

	// 2. Simulate a rival replica holding activeFenceId in system.migrations -> Rollback MUST fail with ErrMigrationConflict!
	if _, err := admin.PutNamespace(ctx, topology.NamespaceMigrations, map[string]any{
		"activeFenceId":  "fence-rival-replica",
		"fenceScope":     "role:default",
		"fenceExpiresAt": clk.Now().Add(10 * time.Minute).UnixMilli(),
	}, runtimecfg.PutNamespaceOptions{ActorAccountID: "replica-2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.ControlMigration(ctx, migSt.ID, storageport.MigrationRollback, 0, "admin-1"); !errors.Is(err, storageport.ErrMigrationConflict) {
		t.Fatalf("expected MigrationRollback to reject active cluster fence with ErrMigrationConflict, got %v", err)
	}

	// 3. Clear rival fence and run MigrationRollback -> must acquire real fence, pass real OnFreeze hook, drain local writes, and restore pool_src!
	if _, err := admin.PutNamespace(ctx, topology.NamespaceMigrations, map[string]any{
		"activeFenceId":  "",
		"fenceScope":     "",
		"fenceExpiresAt": int64(0),
	}, runtimecfg.PutNamespaceOptions{ActorAccountID: "replica-2"}); err != nil {
		t.Fatal(err)
	}

	rbSt, err := mgr.ControlMigration(ctx, migSt.ID, storageport.MigrationRollback, 0, "admin-1")
	if err != nil {
		t.Fatalf("MigrationRollback failed: %v", err)
	}
	if rbSt.State != "rolled_back" || router.Snapshot().Bindings.Default != "pool_src" {
		t.Fatalf("expected rollback to restore Bindings.Default=pool_src, got st=%+v binding=%q", rbSt, router.Snapshot().Bindings.Default)
	}
	if !strings.HasPrefix(dsGov.lastFenceID, "fence-") || !dsGov.hadFreezeHook {
		t.Fatalf("expected real cluster fence ID and non-nil OnFreeze hook on rollback, got fence=%q hadFreeze=%v", dsGov.lastFenceID, dsGov.hadFreezeHook)
	}
	drainMu.Lock()
	tokenCount := len(drainedTokens)
	drainMu.Unlock()
	if tokenCount < 1 {
		t.Fatalf("expected makeClusterWriteFreezeHook to execute active local write-drain barrier during rollback")
	}

	// Verify both activeFenceId and freezeToken are cleanly released after rollback completes.
	migRec, found, err := admin.GetNamespace(ctx, topology.NamespaceMigrations)
	if err != nil || !found || migRec.Values["activeFenceId"] != "" || migRec.Values["freezeToken"] != "" {
		t.Fatalf("expected cluster migration fence and freeze token cleared after rollback, got %+v", migRec.Values)
	}
}

func TestPersistedNodeCordonSurvivesRestartSyncsWorkersAndPromotesStandby(t *testing.T) {
	ctx := t.Context()
	baseTop := storageport.Topology{
		ClusterMode: storageport.ClusterStatelessHA,
		Stores: map[string]storageport.Endpoint{
			"ctrl_pg": {
				ID: "ctrl_pg", Driver: "postgresql", Kind: storageport.KindRelational, Locality: storageport.LocalityNetworkShared, URI: "postgresql://pg:5432/ctrl",
			},
			"pg_primary": {
				ID: "pg_primary", Driver: "postgresql", Kind: storageport.KindRelational, Locality: storageport.LocalityNetworkShared, URI: "postgresql://pg:5432/primary",
			},
			"pg_standby": {
				ID: "pg_standby", Driver: "postgresql", Kind: storageport.KindRelational, Locality: storageport.LocalityNetworkShared, URI: "postgresql://pg:5432/standby",
			},
			"pg_replica": {
				ID: "pg_replica", Driver: "postgresql", Kind: storageport.KindRelational, Locality: storageport.LocalityNetworkShared, URI: "postgresql://pg:5432/replica",
			},
		},
		Pools: map[string]storageport.StoragePool{
			"pool_ha": {
				ID:           "pool_ha",
				Kind:         storageport.KindRelational,
				Primary:      "pg_primary",
				Standbys:     []string{"pg_standby"},
				ReadReplicas: []string{"pg_replica"},
			},
		},
		Bindings: storageport.Bindings{
			Config:  "ctrl_pg",
			Default: "pool_ha",
		},
	}

	admin := newSealedFakeAdmin("k1")

	// Worker A: management node + Syncer.
	routerA := topology.NewDynamicRouterWithDataDir(baseTop, t.TempDir())
	syncerA := topology.NewSyncer(topology.SyncOptions{
		Router:  routerA,
		Mutator: routerA,
		Reader:  admin,
		Admin:   admin,
	})
	if err := syncerA.Init(ctx, nil, nil); err != nil {
		t.Fatalf("syncerA.Init: %v", err)
	}
	defer func() { _ = syncerA.Quiesce(ctx) }()

	mgrA, err := topology.NewManager(topology.ManagerOptions{
		Router:  routerA,
		Mutator: routerA,
		Admin:   admin,
	})
	if err != nil {
		t.Fatalf("NewManager A: %v", err)
	}

	// Worker B: sibling stateless worker watching controlconfig via Syncer.
	routerB := topology.NewDynamicRouterWithDataDir(baseTop, t.TempDir())
	syncerB := topology.NewSyncer(topology.SyncOptions{
		Router:  routerB,
		Mutator: routerB,
		Reader:  admin,
		Admin:   admin,
	})
	if err := syncerB.Init(ctx, nil, nil); err != nil {
		t.Fatalf("syncerB.Init: %v", err)
	}
	defer func() { _ = syncerB.Quiesce(ctx) }()

	if ep, ok := routerA.ResolveRole(storageport.RoleDefault); !ok || ep.ID != "pg_primary" {
		t.Fatalf("expected initial primary pg_primary on Worker A, got %+v", ep)
	}
	if ep, ok := routerB.ResolveRole(storageport.RoleDefault); !ok || ep.ID != "pg_primary" {
		t.Fatalf("expected initial primary pg_primary on Worker B, got %+v", ep)
	}

	// 1. Cordon pg_primary on Worker A -> must persist to system.topology, promote pg_standby on A & B, and survive restart!
	healthView, err := mgrA.SetNodeCordon(ctx, "pg_primary", true, "sre-oncall", "drain primary for OS patching")
	if err != nil {
		t.Fatalf("SetNodeCordon(pg_primary, true): %v", err)
	}
	if healthView.State != storageport.NodeCordoned || !healthView.ManualCordon {
		t.Fatalf("unexpected NodeHealthView after cordon: %+v", healthView)
	}
	if !routerA.Snapshot().IsCordoned("pg_primary") {
		t.Fatalf("expected routerA snapshot to persist pg_primary in CordonedStores, got %+v", routerA.Snapshot().CordonedStores)
	}
	if ep, ok := routerA.ResolveRole(storageport.RoleDefault); !ok || ep.ID != "pg_standby" {
		t.Fatalf("expected Worker A to promote standby pg_standby after cordoning pg_primary, got %+v", ep)
	}
	if !routerB.Snapshot().IsCordoned("pg_primary") {
		t.Fatalf("expected sibling Worker B to receive synced CordonedStores, got %+v", routerB.Snapshot().CordonedStores)
	}
	if ep, ok := routerB.ResolveRole(storageport.RoleDefault); !ok || ep.ID != "pg_standby" {
		t.Fatalf("expected sibling Worker B to promote standby pg_standby, got %+v", ep)
	}

	// 2. Also cordon pg_replica and verify cold-booted Worker C hydrates both cordons from controlconfig!
	if _, err := mgrA.SetNodeCordon(ctx, "pg_replica", true, "sre-oncall", "cordon replica"); err != nil {
		t.Fatalf("SetNodeCordon(pg_replica, true): %v", err)
	}

	routerC := topology.NewDynamicRouterWithDataDir(baseTop, t.TempDir())
	syncerC := topology.NewSyncer(topology.SyncOptions{
		Router:  routerC,
		Mutator: routerC,
		Reader:  admin,
	})
	if err := syncerC.Init(ctx, nil, nil); err != nil {
		t.Fatalf("syncerC.Init (cold restart): %v", err)
	}
	defer func() { _ = syncerC.Quiesce(ctx) }()

	snapC := routerC.Snapshot()
	if !snapC.IsCordoned("pg_primary") || !snapC.IsCordoned("pg_replica") {
		t.Fatalf("expected cold-restarted Worker C to hydrate CordonedStores=[pg_primary, pg_replica], got %v", snapC.CordonedStores)
	}
	resolvedC, ok := snapC.ResolveRolePool(storageport.RoleDefault)
	if !ok || resolvedC.Primary.ID != "pg_standby" || len(resolvedC.ReadReplicas) != 0 {
		t.Fatalf("expected cold-restarted Worker C to promote pg_standby and exclude cordoned pg_replica, got %+v", resolvedC)
	}
	mgrC, err := topology.NewManager(topology.ManagerOptions{
		Router:  routerC,
		Mutator: routerC,
		Admin:   admin,
	})
	if err != nil {
		t.Fatal(err)
	}
	foundCordonedHealth := false
	for _, nh := range mgrC.NodeHealthStatuses() {
		if nh.StoreID == "pg_primary" && nh.State == storageport.NodeCordoned && nh.ManualCordon {
			foundCordonedHealth = true
		}
	}
	if !foundCordonedHealth {
		t.Fatalf("expected cold-restarted Manager.NodeHealthStatuses to report pg_primary as cordoned, got %+v", mgrC.NodeHealthStatuses())
	}

	// 3. Uncordon pg_primary -> restores primary routing across all workers!
	if _, err := mgrA.SetNodeCordon(ctx, "pg_primary", false, "sre-oncall", "restore primary"); err != nil {
		t.Fatalf("SetNodeCordon(pg_primary, false): %v", err)
	}
	if ep, ok := routerB.ResolveRole(storageport.RoleDefault); !ok || ep.ID != "pg_primary" {
		t.Fatalf("expected Worker B to restore pg_primary after uncordon, got %+v", ep)
	}
}
