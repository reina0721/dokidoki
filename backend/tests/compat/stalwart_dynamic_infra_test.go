package compat_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverlite"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	_ "modernc.org/sqlite"
)

func seedRuntimeConfigAdmin(t *testing.T, ctx context.Context, store datastore.Store, uid int64) seededUser {
	t.Helper()
	now := time.Now().UnixMilli()
	roleName := fmt.Sprintf("infra_admin_%d", uid)
	if err := store.Collection("rbac-roles").InsertOne(ctx, datastore.Document{
		"roleUuid": fmt.Sprintf("0194a1b0-7c42-7000-8e00-%012d", uid),
		"roleName": roleName,
		"apiPathPermissions": []string{
			"admin.runtimeconfig.read",
			"admin.runtimeconfig.write",
			"admin.featureflags.read",
			"admin.featureflags.write",
		},
		"creatorUuid":    "system",
		"lastEditorUuid": "system",
		"createDateTime": now,
		"editDateTime":   now,
	}); err != nil {
		t.Fatalf("seed runtimeconfig admin role: %v", err)
	}
	return seedUserWithSession(t, ctx, store, uid, []string{roleName})
}

func doRawJSON(t *testing.T, srv *fixtures.Server, method, path, bearer string, payload any) (int, []byte, map[string]any) {
	t.Helper()
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, srv.URL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		fixtures.SetBearer(req, bearer)
	}
	client := *srv.Client()
	if method == http.MethodPost && path == "/api/v1/admin/runtime-config/migrations" {
		// The synchronous command includes DDL for the entire group.
		client.Timeout = 25 * time.Second
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &parsed)
	}
	return resp.StatusCode, raw, parsed
}

type topologyEnvelope struct {
	Data struct {
		Topology storage.TopologyView `json:"topology"`
		Cluster  struct {
			AppliedSeq      int64  `json:"appliedSeq"`
			RestartRequired bool   `json:"restartRequired"`
			StoreID         string `json:"storeId"`
			Driver          string `json:"driver"`
		} `json:"cluster"`
	} `json:"data"`
}

func fetchTopology(t *testing.T, srv *fixtures.Server, bearer string) (topologyEnvelope, []byte) {
	t.Helper()
	status, raw, _ := doRawJSON(t, srv, http.MethodGet, "/api/v1/admin/runtime-config/topology", bearer, nil)
	if status != http.StatusOK {
		t.Fatalf("GET /topology status=%d body=%s", status, raw)
	}
	var env topologyEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("decode topology envelope: %v (raw=%s)", err, raw)
	}
	return env, raw
}

func assertBlockKeywords(t *testing.T, srv *fixtures.Server, bearer string, wantValues ...string) {
	t.Helper()
	status, raw, parsed := doRawJSON(t, srv, http.MethodGet, "/api/v1/me/blocks?kind=keyword&page=1&pageSize=50", bearer, nil)
	if status != http.StatusOK {
		t.Fatalf("GET /api/v1/me/blocks status=%d body=%s", status, raw)
	}
	items, _ := parsed["data"].([]any)
	got := make([]string, 0, len(items))
	for _, it := range items {
		m, _ := it.(map[string]any)
		if v, ok := m["value"].(string); ok {
			got = append(got, v)
		}
	}
	for _, want := range wantValues {
		if !slices.Contains(got, want) {
			t.Fatalf("expected keyword %q in live GET /api/v1/me/blocks, got %v (raw=%s)", want, got, raw)
		}
	}
}

func assertProbeOK(t *testing.T, srv *fixtures.Server, path string) {
	t.Helper()
	status, raw, _ := doRawJSON(t, srv, http.MethodGet, path, "", nil)
	if status != http.StatusOK {
		t.Fatalf("GET %s status=%d body=%s", path, status, raw)
	}
}

func randomMasterKey(t *testing.T) string {
	t.Helper()
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b[:])
}

// TestZeroConfigBootOnIsolatedSQLite verifies that both serverfull and zero-Mongo
// serverlite boot with empty environment on four physically isolated SQLite files
// (control.db, data.db, jobs.db, audit.db) plus 0600 master.key, pass /healthz and
// /readyz, and serve real business writes/reads and live topology inspection.
func TestZeroConfigBootOnIsolatedSQLite(t *testing.T) {
	// Confirm serverlite omits MongoDB driver from its compiled catalog selection.
	if slices.Contains(serverlite.Catalog().Profile.Selected, "integrations.datastore-mongo.driver") {
		t.Fatal("serverlite catalog must not select integrations.datastore-mongo.driver")
	}

	verifyRelease := func(t *testing.T, name string, srv *fixtures.Server) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()

		assertProbeOK(t, srv, "/healthz")
		assertProbeOK(t, srv, "/readyz")

		// Verify 4 physically isolated SQLite files + 0600 master.key exist under DATA_DIR.
		for _, filename := range []string{"control.db", "data.db", "jobs.db", "audit.db"} {
			p := filepath.Join(srv.DataDir, filename)
			info, err := os.Stat(p)
			if err != nil || info.IsDir() || info.Size() == 0 {
				t.Fatalf("%s: expected non-empty isolated SQLite file %s (err=%v, info=%v)", name, p, err, info)
			}
		}
		keyPath := filepath.Join(srv.DataDir, "master.key")
		keyInfo, err := os.Stat(keyPath)
		if err != nil || keyInfo.IsDir() || keyInfo.Size() == 0 {
			t.Fatalf("%s: expected generated master.key at %s (err=%v)", name, keyPath, err)
		}
		if runtime.GOOS != "windows" && keyInfo.Mode().Perm() != 0o600 {
			t.Fatalf("%s: master.key permissions = %#o, want 0600", name, keyInfo.Mode().Perm())
		}

		// Seed admin session and exercise real business HTTP writes + reads.
		store := srv.DataStore(t)
		admin := seedRuntimeConfigAdmin(t, ctx, store, 9001)
		videoUUID := seedPublishedVideo(t, ctx, store, admin, 9101, "Zero Config Video", time.Now().UnixMilli())

		st, raw, commentResp := doRawJSON(t, srv, http.MethodPost, "/api/v1/videos/9101/comments", admin.token, map[string]any{
			"text": "hello zero-config " + name,
		})
		if st != http.StatusCreated {
			t.Fatalf("%s: create comment status=%d body=%s", name, st, raw)
		}
		if data, _ := commentResp["data"].(map[string]any); data == nil || data["commentId"] == "" {
			t.Fatalf("%s: unexpected comment payload: %s", name, raw)
		}
		st, raw, listResp := doRawJSON(t, srv, http.MethodGet, "/api/v1/videos/9101/comments", admin.token, nil)
		if st != http.StatusOK {
			t.Fatalf("%s: list comments status=%d body=%s", name, st, raw)
		}
		if items, _ := listResp["data"].([]any); len(items) != 1 {
			t.Fatalf("%s: expected 1 comment for %s, got %s", name, videoUUID, raw)
		}

		// Inspect live topology via Console API.
		topEnv, topRaw := fetchTopology(t, srv, admin.token)
		view := topEnv.Data.Topology
		if view.ClusterMode != storage.ClusterSingleNode {
			t.Fatalf("%s: clusterMode = %q, want single_node", name, view.ClusterMode)
		}
		if len(view.Slots) == 0 {
			t.Fatalf("%s: expected live slot statuses in topology response: %s", name, topRaw)
		}
		byID := map[string]storage.StoreSummary{}
		for _, s := range view.Stores {
			byID[s.ID] = s
		}
		for id, wantFile := range map[string]string{
			"control_local": "control.db",
			"data_local":    "data.db",
			"jobs_local":    "jobs.db",
			"audit_local":   "audit.db",
		} {
			summary, ok := byID[id]
			if !ok {
				t.Fatalf("%s: topology missing isolated SQLite store %q: %s", name, id, topRaw)
			}
			if summary.Driver != "sqlite" || !strings.HasSuffix(filepath.ToSlash(summary.Target), "/"+wantFile) {
				t.Fatalf("%s: store %q = %+v, want sqlite targeting %s", name, id, summary, wantFile)
			}
		}
	}

	t.Run("serverfull", func(t *testing.T) {
		srv := fixtures.StartZeroConfig(t, "dev", nil)
		verifyRelease(t, "serverfull", srv)
	})
	t.Run("serverlite", func(t *testing.T) {
		srv := fixtures.StartLite(t, "dev", nil)
		verifyRelease(t, "serverlite", srv)
	})
}

// TestDynamicHotSwapAndProbeViaConsoleAPI verifies live endpoint probing, secret
// redaction on GET /topology, AES-256-GCM ciphertext-at-rest in control.db, non-empty
// binding migration guards (409), and zero-restart hot-swap onto a newly bound SQLite store.
func TestDynamicHotSwapAndProbeViaConsoleAPI(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()

	srv := fixtures.StartZeroConfig(t, "dev", nil)
	store := srv.DataStore(t)
	admin := seedRuntimeConfigAdmin(t, ctx, store, 9101)

	candidatePath := filepath.Join(t.TempDir(), "candidate_hot_community.db")

	// 1. Probe candidate SQLite endpoint before registering it.
	st, raw, probeBody := doRawJSON(t, srv, http.MethodPost, "/api/v1/admin/runtime-config/stores/probe", admin.token, map[string]any{
		"driver": "sqlite",
		"path":   candidatePath,
	})
	if st != http.StatusOK {
		t.Fatalf("POST /stores/probe status=%d body=%s", st, raw)
	}
	probeData, _ := probeBody["data"].(map[string]any)
	details, _ := probeData["details"].(map[string]any)
	if probeData["reachable"] != true || probeData["driver"] != "sqlite" || details["sqliteVersion"] == "" {
		t.Fatalf("unexpected probe result: %s", raw)
	}
	if lat, ok := probeData["latencyMs"].(float64); !ok || lat < 0 {
		t.Fatalf("expected non-negative latencyMs, got %s", raw)
	}

	// 2. Register candidate store with sensitive credentials and options.
	const (
		secretPassword = "super-secret-store-password-9911"
		secretOptToken = "super-secret-api-token-8822"
	)
	st, raw, _ = doRawJSON(t, srv, http.MethodPut, "/api/v1/admin/runtime-config/stores/sqlite_hot_community", admin.token, map[string]any{
		"endpoint": map[string]any{
			"driver":   "sqlite",
			"path":     candidatePath,
			"password": secretPassword,
			"options": map[string]string{
				"apiToken": secretOptToken,
				"region":   "local-test",
			},
		},
		"changeNote": "register isolated community sqlite store",
	})
	if st != http.StatusOK {
		t.Fatalf("PUT /stores/sqlite_hot_community status=%d body=%s", st, raw)
	}
	if bytes.Contains(raw, []byte(secretPassword)) || bytes.Contains(raw, []byte(secretOptToken)) {
		t.Fatalf("PUT /stores response leaked secret material: %s", raw)
	}

	// 3. Verify GET /topology redacts credentials AND raw control.db encrypts stores_json at rest.
	topEnv, topRaw := fetchTopology(t, srv, admin.token)
	if bytes.Contains(topRaw, []byte(secretPassword)) || bytes.Contains(topRaw, []byte(secretOptToken)) {
		t.Fatalf("GET /topology leaked secret material: %s", topRaw)
	}
	var foundHot *storage.StoreSummary
	for i := range topEnv.Data.Topology.Stores {
		if topEnv.Data.Topology.Stores[i].ID == "sqlite_hot_community" {
			foundHot = &topEnv.Data.Topology.Stores[i]
			break
		}
	}
	if foundHot == nil || !foundHot.HasSecret || foundHot.Options["apiToken"] != "********" || foundHot.Options["region"] != "local-test" {
		t.Fatalf("expected redacted sqlite_hot_community summary, got %+v", foundHot)
	}

	ctrlDB, err := sql.Open("sqlite", filepath.Join(srv.DataDir, "control.db"))
	if err != nil {
		t.Fatalf("open raw control.db: %v", err)
	}
	defer ctrlDB.Close()
	var rawStoredJSON string
	if err := ctrlDB.QueryRowContext(ctx, `SELECT raw_json FROM control_config_namespaces WHERE namespace = 'system.topology'`).Scan(&rawStoredJSON); err != nil {
		t.Fatalf("query raw system.topology row in control.db: %v", err)
	}
	if !strings.Contains(rawStoredJSON, "enc:v1:") {
		t.Fatalf("expected encrypted enc:v1: envelope in raw control.db row, got: %s", rawStoredJSON)
	}
	if strings.Contains(rawStoredJSON, secretPassword) || strings.Contains(rawStoredJSON, secretOptToken) {
		t.Fatalf("raw control.db row stored sensitive credentials in plaintext: %s", rawStoredJSON)
	}

	// 4. Rebinding non-empty identity group without forceNonEmpty must fail with 409 runtimeconfig.migration_required.
	nonEmptyBindings := topEnv.Data.Topology.Bindings.Clone()
	if nonEmptyBindings.Groups == nil {
		nonEmptyBindings.Groups = map[string]string{}
	}
	nonEmptyBindings.Groups["identity"] = "sqlite_hot_community"
	st, raw, errBody := doRawJSON(t, srv, http.MethodPut, "/api/v1/admin/runtime-config/bindings", admin.token, map[string]any{
		"bindings":   nonEmptyBindings,
		"changeNote": "attempt unmigrated rebind of non-empty identity group",
	})
	if st != http.StatusConflict {
		t.Fatalf("expected 409 rebinding non-empty identity group, got status=%d body=%s", st, raw)
	}
	if errObj, _ := errBody["error"].(map[string]any); errObj == nil || errObj["code"] != "runtimeconfig.migration_required" {
		t.Fatalf("expected error code runtimeconfig.migration_required, got %s", raw)
	}

	// 5. Rebind empty community group cleanly without restart and exercise live writes on the new store.
	cleanBindings := topEnv.Data.Topology.Bindings.Clone()
	if cleanBindings.Groups == nil {
		cleanBindings.Groups = map[string]string{}
	}
	cleanBindings.Groups["community"] = "sqlite_hot_community"
	st, raw, _ = doRawJSON(t, srv, http.MethodPut, "/api/v1/admin/runtime-config/bindings", admin.token, map[string]any{
		"bindings":   cleanBindings,
		"changeNote": "bind empty community group to sqlite_hot_community",
	})
	if st != http.StatusOK {
		t.Fatalf("PUT /bindings for empty community group status=%d body=%s", st, raw)
	}

	// Write a blocklist keyword via live HTTP (domains.blocking is in group "community").
	st, raw, _ = doRawJSON(t, srv, http.MethodPost, "/api/v1/me/blocks", admin.token, map[string]any{
		"kind":  "keyword",
		"value": "hotswap-live-canary",
	})
	if st != http.StatusCreated {
		t.Fatalf("POST /api/v1/me/blocks after hot-swap status=%d body=%s", st, raw)
	}
	assertBlockKeywords(t, srv, admin.token, "hotswap-live-canary")

	// Confirm record landed in candidatePath and NOT in original data.db.
	hotStore := datastoretest.OpenEndpoint(t, "test.hot.inspector", storage.Endpoint{
		ID:       "sqlite_hot_community",
		Driver:   "sqlite",
		Kind:     storage.KindRelational,
		Locality: storage.LocalityEmbeddedLocal,
		Path:     candidatePath,
	})
	hotCount, err := hotStore.Collection("blocklists").Count(ctx, datastore.Eq("value", "hotswap-live-canary"))
	if err != nil || hotCount != 1 {
		t.Fatalf("expected 1 hotswap-live-canary row in candidate SQLite file, got count=%d err=%v", hotCount, err)
	}
	origCount, err := store.Collection("blocklists").Count(ctx, datastore.Eq("value", "hotswap-live-canary"))
	if err != nil || origCount != 0 {
		t.Fatalf("expected 0 hotswap-live-canary rows in original data.db, got count=%d err=%v", origCount, err)
	}

	// Confirm topology slot status reflects the hot-swapped generation.
	afterEnv, afterRaw := fetchTopology(t, srv, admin.token)
	foundSlot := false
	for _, slot := range afterEnv.Data.Topology.Slots {
		if slot.Scope == "domains.blocking" {
			foundSlot = true
			if slot.StoreID != "sqlite_hot_community" || slot.ActiveGeneration < 2 {
				t.Fatalf("expected domains.blocking slot on sqlite_hot_community gen>=2, got %+v", slot)
			}
		}
	}
	if !foundSlot {
		t.Fatalf("missing domains.blocking slot status in topology: %s", afterRaw)
	}
}

// TestLiveCrossEngineMigrationSQLiteAndMongo exercises controlled live domain-group
// migrations via Console POST /migrations and GET /migrations/{id} across isolated
// SQLite files (and live SQLite -> MongoDB 8.0 -> SQLite roundtrip when
// DOKIDOKI_TEST_MONGODB_URI is configured).
func TestLiveCrossEngineMigrationSQLiteAndMongo(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()

	srv := fixtures.StartZeroConfig(t, "dev", nil)
	store := srv.DataStore(t)
	admin := seedRuntimeConfigAdmin(t, ctx, store, 9201)
	peer := seedUserWithSession(t, ctx, store, 9202, nil)

	const sequence = "playgrounds_ach:archived"
	source := srv.DataStoreFor(t, "domains.playgrounds")
	if _, err := source.EnsureSequenceAtLeast(ctx, sequence, 192); err != nil {
		t.Fatal(err)
	}
	checkSequence := func(ds datastore.Store, want int64) {
		t.Helper()
		n, err := ds.NextSequence(ctx, sequence, 1)
		if err != nil || n != want {
			t.Fatalf("sequence after migration = %d, want %d: %v", n, want, err)
		}
	}

	// Seed real community-group records via live HTTP before migrating.
	for _, kw := range []string{"mig-alpha", "mig-beta"} {
		st, raw, _ := doRawJSON(t, srv, http.MethodPost, "/api/v1/me/blocks", admin.token, map[string]any{
			"kind":  "keyword",
			"value": kw,
		})
		if st != http.StatusCreated {
			t.Fatalf("seed keyword %q status=%d body=%s", kw, st, raw)
		}
	}
	if st, raw, _ := doRawJSON(t, srv, http.MethodPut, fmt.Sprintf("/api/v1/me/following/%d", peer.uid), admin.token, nil); st != http.StatusOK && st != http.StatusNoContent {
		t.Fatalf("seed following status=%d body=%s", st, raw)
	}

	runGroupMigration := func(targetStoreID string, copyOnly bool) storage.MigrationStatus {
		t.Helper()
		st, raw, _ := doRawJSON(t, srv, http.MethodPost, "/api/v1/admin/runtime-config/migrations", admin.token, map[string]any{
			"scopeKind":     "group",
			"target":        "community",
			"targetStoreId": targetStoreID,
			"copyOnly":      copyOnly,
		})
		if st != http.StatusOK {
			t.Fatalf("POST /migrations -> %s status=%d body=%s", targetStoreID, st, raw)
		}
		var startEnv struct {
			Data storage.MigrationStatus `json:"data"`
		}
		if err := json.Unmarshal(raw, &startEnv); err != nil || startEnv.Data.ID == "" {
			t.Fatalf("decode migration start response: %v raw=%s", err, raw)
		}

		// Poll GET /migrations/{id} until terminal state.
		deadline := time.Now().Add(20 * time.Second)
		var last storage.MigrationStatus
		for time.Now().Before(deadline) {
			gst, graw, _ := doRawJSON(t, srv, http.MethodGet, "/api/v1/admin/runtime-config/migrations/"+startEnv.Data.ID, admin.token, nil)
			if gst != http.StatusOK {
				t.Fatalf("GET /migrations/%s status=%d body=%s", startEnv.Data.ID, gst, graw)
			}
			var pollEnv struct {
				Data storage.MigrationStatus `json:"data"`
			}
			if err := json.Unmarshal(graw, &pollEnv); err != nil {
				t.Fatalf("decode migration poll response: %v raw=%s", err, graw)
			}
			last = pollEnv.Data
			if last.State == "completed" {
				break
			}
			if last.State == "failed" {
				t.Fatalf("migration %s -> %s failed: %+v", last.ID, targetStoreID, last)
			}
			time.Sleep(25 * time.Millisecond)
		}
		if last.State != "completed" {
			t.Fatalf("migration %s did not complete in time: %+v", startEnv.Data.ID, last)
		}
		if last.CopyOnly != copyOnly || (copyOnly && last.VerifiedChecksum != "") || (!copyOnly && len(last.VerifiedChecksum) != 64) || last.CopiedDocuments < 3 {
			t.Fatalf("unexpected migration verification metadata: %+v", last)
		}
		return last
	}

	// Stage 1: SQLite (data_local) -> second isolated SQLite store.
	sqliteTargetPath := filepath.Join(t.TempDir(), "community_isolated.db")
	st, raw, _ := doRawJSON(t, srv, http.MethodPut, "/api/v1/admin/runtime-config/stores/sqlite_isolated_domain", admin.token, map[string]any{
		"endpoint": map[string]any{
			"driver": "sqlite",
			"path":   sqliteTargetPath,
		},
		"changeNote": "add isolated sqlite target",
	})
	if st != http.StatusOK {
		t.Fatalf("PUT sqlite_isolated_domain status=%d body=%s", st, raw)
	}

	sqliteTarget := storage.Endpoint{
		ID:       "sqlite_isolated_domain",
		Driver:   "sqlite",
		Kind:     storage.KindRelational,
		Locality: storage.LocalityEmbeddedLocal,
		Path:     sqliteTargetPath,
	}
	copyTarget := datastoretest.OpenEndpoint(t, "domains.playgrounds", sqliteTarget, datastore.SchemaSpec{ID: "block", Collections: []datastore.CollectionSpec{{Name: "blocklists", PrimaryKey: "_id"}}})

	targetOnly := datastore.NewID()
	blocks := copyTarget.Collection("blocklists")
	if err := blocks.InsertOne(ctx, datastore.Document{"_id": targetOnly, "ruleId": targetOnly, "type": "keyword", "operatorUUID": admin.accountID, "value": "target-only"}); err != nil {
		t.Fatal(err)
	}
	checkTargetOnly := func(want int64) {
		t.Helper()
		if n, err := blocks.Count(ctx, datastore.Eq("value", "target-only")); err != nil || n != want {
			t.Fatalf("target-only rules = %d, want %d: %v", n, want, err)
		}
	}
	runGroupMigration("sqlite_isolated_domain", true)
	checkTargetOnly(1)
	if n, err := blocks.Count(ctx, datastore.Eq("operatorUUID", admin.accountID)); err != nil || n != 3 {
		t.Fatalf("copy-only rules = %d, want 3: %v", n, err)
	}
	if n, err := copyTarget.EnsureSequenceAtLeast(ctx, sequence, 1); err != nil || n != 192 {
		t.Fatalf("copy-only sequence = %d, want 192: %v", n, err)
	}
	assertBlockKeywords(t, srv, admin.token, "mig-alpha", "mig-beta")

	mig1 := runGroupMigration("sqlite_isolated_domain", false)
	t.Logf("SQLite->SQLite migration completed: id=%s docs=%d sha256=%s", mig1.ID, mig1.CopiedDocuments, mig1.VerifiedChecksum)

	// Confirm GET /migrations lists mig1.
	st, raw, _ = doRawJSON(t, srv, http.MethodGet, "/api/v1/admin/runtime-config/migrations?limit=10", admin.token, nil)
	if st != http.StatusOK || !bytes.Contains(raw, []byte(mig1.ID)) {
		t.Fatalf("GET /migrations did not include %s: status=%d body=%s", mig1.ID, st, raw)
	}

	// Confirm records physically exist in target SQLite file and live HTTP reads/writes hit it.
	checkTargetOnly(0)
	targetSQLiteStore := datastoretest.OpenEndpoint(t, "domains.playgrounds", sqliteTarget)
	checkSequence(targetSQLiteStore, 193)
	cnt, err := targetSQLiteStore.Collection("blocklists").Count(ctx, datastore.Eq("operatorUUID", admin.accountID))
	if err != nil || cnt != 2 {
		t.Fatalf("expected 2 migrated blocklist docs in target SQLite file, got count=%d err=%v", cnt, err)
	}
	followCnt, err := targetSQLiteStore.Collection("followings").Count(ctx, datastore.And(
		datastore.Eq("followerUuid", admin.accountID),
		datastore.Eq("followingUuid", peer.accountID),
	))
	if err != nil || followCnt != 1 {
		t.Fatalf("expected 1 migrated following doc in target SQLite file, got count=%d err=%v", followCnt, err)
	}
	assertBlockKeywords(t, srv, admin.token, "mig-alpha", "mig-beta")

	// Live post-migration write on sqlite_isolated_domain.
	if st, raw, _ := doRawJSON(t, srv, http.MethodPost, "/api/v1/me/blocks", admin.token, map[string]any{
		"kind":  "keyword",
		"value": "mig-gamma-sqlite",
	}); st != http.StatusCreated {
		t.Fatalf("post-migration write failed: status=%d body=%s", st, raw)
	}
	assertBlockKeywords(t, srv, admin.token, "mig-alpha", "mig-beta", "mig-gamma-sqlite")

	// Stage 2 (when local MongoDB 8.0 replica set is configured): SQLite -> MongoDB 8.0 -> SQLite roundtrip.
	mongoURI := strings.TrimSpace(os.Getenv("DOKIDOKI_TEST_MONGODB_URI"))
	if mongoURI == "" {
		return
	}
	mongoDBName := "dk_compat_mig_" + datastore.NewID()[:12]
	t.Cleanup(func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer dropCancel()
		if cli, err := mongo.Connect(options.Client().ApplyURI(mongoURI).SetServerSelectionTimeout(5 * time.Second)); err == nil {
			_ = cli.Database(mongoDBName).Drop(dropCtx)
			_ = cli.Disconnect(dropCtx)
		}
	})

	// Probe MongoDB candidate via Console API.
	st, raw, probeBody := doRawJSON(t, srv, http.MethodPost, "/api/v1/admin/runtime-config/stores/probe", admin.token, map[string]any{
		"driver":   "mongodb",
		"uri":      mongoURI,
		"database": mongoDBName,
	})
	if st != http.StatusOK || probeBody["data"].(map[string]any)["reachable"] != true {
		t.Fatalf("POST /stores/probe mongodb failed: status=%d body=%s", st, raw)
	}

	// Register MongoDB target store and migrate SQLite -> MongoDB 8.0.
	st, raw, _ = doRawJSON(t, srv, http.MethodPut, "/api/v1/admin/runtime-config/stores/mongo_community", admin.token, map[string]any{
		"endpoint": map[string]any{
			"driver":   "mongodb",
			"uri":      mongoURI,
			"database": mongoDBName,
		},
		"changeNote": "register mongodb community target",
	})
	if st != http.StatusOK {
		t.Fatalf("PUT mongo_community status=%d body=%s", st, raw)
	}
	mig2 := runGroupMigration("mongo_community", false)
	t.Logf("SQLite->MongoDB migration completed: id=%s docs=%d sha256=%s", mig2.ID, mig2.CopiedDocuments, mig2.VerifiedChecksum)

	assertBlockKeywords(t, srv, admin.token, "mig-alpha", "mig-beta", "mig-gamma-sqlite")
	if st, raw, _ := doRawJSON(t, srv, http.MethodPost, "/api/v1/me/blocks", admin.token, map[string]any{
		"kind":  "keyword",
		"value": "mig-delta-mongo",
	}); st != http.StatusCreated {
		t.Fatalf("live write on MongoDB target failed: status=%d body=%s", st, raw)
	}
	assertBlockKeywords(t, srv, admin.token, "mig-alpha", "mig-beta", "mig-gamma-sqlite", "mig-delta-mongo")

	mongoInspector := datastoretest.OpenEndpoint(t, "domains.playgrounds", storage.Endpoint{
		ID:       "mongo_community",
		Driver:   "mongodb",
		Kind:     storage.KindDocument,
		Locality: storage.LocalityNetworkShared,
		URI:      mongoURI,
		Database: mongoDBName,
	})
	checkSequence(mongoInspector, 194)
	mongoCnt, err := mongoInspector.Collection("blocklists").Count(ctx, datastore.Eq("value", "mig-delta-mongo"))
	if err != nil || mongoCnt != 1 {
		t.Fatalf("expected mig-delta-mongo persisted in MongoDB, got count=%d err=%v", mongoCnt, err)
	}

	// Migrate back MongoDB 8.0 -> fresh SQLite file.
	roundtripPath := filepath.Join(t.TempDir(), "community_roundtrip.db")
	st, raw, _ = doRawJSON(t, srv, http.MethodPut, "/api/v1/admin/runtime-config/stores/sqlite_roundtrip", admin.token, map[string]any{
		"endpoint": map[string]any{
			"driver": "sqlite",
			"path":   roundtripPath,
		},
		"changeNote": "register sqlite roundtrip target",
	})
	if st != http.StatusOK {
		t.Fatalf("PUT sqlite_roundtrip status=%d body=%s", st, raw)
	}
	mig3 := runGroupMigration("sqlite_roundtrip", false)
	t.Logf("MongoDB->SQLite roundtrip completed: id=%s docs=%d sha256=%s", mig3.ID, mig3.CopiedDocuments, mig3.VerifiedChecksum)

	assertBlockKeywords(t, srv, admin.token, "mig-alpha", "mig-beta", "mig-gamma-sqlite", "mig-delta-mongo")
	roundtripStore := datastoretest.OpenEndpoint(t, "domains.playgrounds", storage.Endpoint{
		ID:       "sqlite_roundtrip",
		Driver:   "sqlite",
		Kind:     storage.KindRelational,
		Locality: storage.LocalityEmbeddedLocal,
		Path:     roundtripPath,
	})
	checkSequence(roundtripStore, 195)
	rtCnt, err := roundtripStore.Collection("blocklists").Count(ctx, datastore.Eq("operatorUUID", admin.accountID))
	if err != nil || rtCnt != 4 {
		t.Fatalf("expected all 4 blocklist docs after MongoDB->SQLite roundtrip, got count=%d err=%v", rtCnt, err)
	}
}

// TestStatelessClusterSyncAndSplitBrainGuard verifies:
//  1. CLUSTER_MODE=stateless_ha rejects embedded_local endpoints fail-closed at startup/topology
//     validation and rejects missing CONFIG_MASTER_KEY;
//  2. When MongoDB is available, a live stateless_ha node rejects embedded_local stores/bindings
//     via Console API with 422 runtimeconfig.cluster_local_store_forbidden;
//  3. Two live serverfull instances sharing one ConfigStore automatically synchronize topology
//     mutations and Revision updates across nodes within a bounded wait.
func TestStatelessClusterSyncAndSplitBrainGuard(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()

	// 1. Fail-closed startup guard: stateless_ha MUST reject embedded_local SQLite stores.
	t.Run("startup_rejects_embedded_local_in_stateless_ha", func(t *testing.T) {
		dataDir := t.TempDir()
		buildInputs := map[string]string{
			"SERVER_ENV":        "dev",
			"SERVER_TLS_MODE":   "proxy",
			"CLUSTER_MODE":      "stateless_ha",
			"DATA_DIR":          dataDir,
			"CONFIG_MASTER_KEY": randomMasterKey(t),
		}
		_, err := assemble.Build(ctx, serverfull.Catalog(), func(_ context.Context, keys []string) (map[string]string, error) {
			out := make(map[string]string, len(keys))
			for _, k := range keys {
				if v, ok := buildInputs[k]; ok {
					out[k] = v
				}
			}
			return out, nil
		})
		if err == nil {
			t.Fatal("expected assemble.Build to fail closed for CLUSTER_MODE=stateless_ha with embedded SQLite default")
		}

		// Explicit STORAGE_TOPOLOGY_JSON with embedded_local default store also fails closed.
		rawTop, _ := json.Marshal(map[string]any{
			"clusterMode": "stateless_ha",
			"stores": map[string]any{
				"ctrl_mongo": map[string]any{"driver": "mongodb", "uri": "mongodb://127.0.0.1:1/", "database": "ctrl"},
				"bad_sqlite": map[string]any{"driver": "sqlite", "path": filepath.Join(dataDir, "bad.db")},
			},
			"bindings": map[string]any{
				"config":  "ctrl_mongo",
				"default": "bad_sqlite",
			},
		})
		buildInputs["STORAGE_TOPOLOGY_JSON"] = string(rawTop)
		_, err = assemble.Build(ctx, serverfull.Catalog(), func(_ context.Context, keys []string) (map[string]string, error) {
			out := make(map[string]string, len(keys))
			for _, k := range keys {
				if v, ok := buildInputs[k]; ok {
					out[k] = v
				}
			}
			return out, nil
		})
		if err == nil {
			t.Fatal("expected assemble.Build to reject embedded_local default store in stateless_ha topology")
		}

		// Valid network_shared stateless_ha topology WITHOUT CONFIG_MASTER_KEY must fail closed.
		sharedTop, _ := json.Marshal(map[string]any{
			"clusterMode": "stateless_ha",
			"stores": map[string]any{
				"ctrl_mongo": map[string]any{"driver": "mongodb", "uri": "mongodb://127.0.0.1:1/", "database": "ctrl"},
				"app_mongo":  map[string]any{"driver": "mongodb", "uri": "mongodb://127.0.0.1:1/", "database": "app"},
			},
			"bindings": map[string]any{
				"config":  "ctrl_mongo",
				"default": "app_mongo",
			},
		})
		noKeyInputs := map[string]string{
			"SERVER_ENV":            "dev",
			"SERVER_TLS_MODE":       "proxy",
			"CLUSTER_MODE":          "stateless_ha",
			"DATA_DIR":              dataDir,
			"STORAGE_TOPOLOGY_JSON": string(sharedTop),
		}
		plan, err := assemble.Build(ctx, serverfull.Catalog(), func(_ context.Context, keys []string) (map[string]string, error) {
			out := make(map[string]string, len(keys))
			for _, k := range keys {
				if v, ok := noKeyInputs[k]; ok {
					out[k] = v
				}
			}
			return out, nil
		})
		if err == nil {
			app, hostErr := host.New(plan, host.Options{})
			if hostErr == nil {
				startErr := app.Start(ctx)
				if startErr == nil {
					_ = app.Stop(context.Background())
					t.Fatal("expected stateless_ha without CONFIG_MASTER_KEY to fail closed")
				}
			}
		}
	})

	// 2. Live Console API split-brain guard in CLUSTER_MODE=stateless_ha (when MongoDB is available).
	if mongoURI := strings.TrimSpace(os.Getenv("DOKIDOKI_TEST_MONGODB_URI")); mongoURI != "" {
		t.Run("console_api_rejects_embedded_local_in_stateless_ha", func(t *testing.T) {
			ctrlDB := "dk_ha_ctrl_" + datastore.NewID()[:12]
			appDB := "dk_ha_app_" + datastore.NewID()[:12]
			t.Cleanup(func() {
				dropCtx, dropCancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer dropCancel()
				if cli, err := mongo.Connect(options.Client().ApplyURI(mongoURI).SetServerSelectionTimeout(5 * time.Second)); err == nil {
					_ = cli.Database(ctrlDB).Drop(dropCtx)
					_ = cli.Database(appDB).Drop(dropCtx)
					_ = cli.Disconnect(dropCtx)
				}
			})

			haTopRaw, _ := json.Marshal(map[string]any{
				"clusterMode": "stateless_ha",
				"stores": map[string]any{
					"ctrl_mongo": map[string]any{"driver": "mongodb", "uri": mongoURI, "database": ctrlDB},
					"app_mongo":  map[string]any{"driver": "mongodb", "uri": mongoURI, "database": appDB},
				},
				"bindings": map[string]any{
					"config":  "ctrl_mongo",
					"default": "app_mongo",
					"jobs":    "app_mongo",
					"audit":   "app_mongo",
				},
			})
			haSrv := fixtures.StartZeroConfig(t, "dev", map[string]string{
				"CLUSTER_MODE":              "stateless_ha",
				"CONFIG_MASTER_KEY":         randomMasterKey(t),
				"STORAGE_TOPOLOGY_JSON":     string(haTopRaw),
				"OBJECT_STORAGE_LOCAL_ROOT": filepath.Join(t.TempDir(), "blobs"),
			})
			haStore := datastoretest.OpenEndpoint(t, "test.ha.seed", storage.Endpoint{
				ID:       "app_mongo",
				Driver:   "mongodb",
				Kind:     storage.KindDocument,
				Locality: storage.LocalityNetworkShared,
				URI:      mongoURI,
				Database: appDB,
			})
			haAdmin := seedRuntimeConfigAdmin(t, ctx, haStore, 9301)

			// Attempting to register an embedded_local SQLite store via PUT /stores/{id} in stateless_ha MUST fail with 422.
			badSQLitePath := filepath.Join(t.TempDir(), "forbidden_ha.db")
			st, raw, errBody := doRawJSON(t, haSrv, http.MethodPut, "/api/v1/admin/runtime-config/stores/local_forbidden", haAdmin.token, map[string]any{
				"endpoint": map[string]any{
					"driver": "sqlite",
					"path":   badSQLitePath,
				},
				"changeNote": "attempt forbidden embedded_local store in stateless_ha",
			})
			if st != http.StatusUnprocessableEntity {
				t.Fatalf("PUT /stores/local_forbidden in stateless_ha: status=%d want 422, body=%s", st, raw)
			}
			if errObj, _ := errBody["error"].(map[string]any); errObj == nil || errObj["code"] != "runtimeconfig.cluster_local_store_forbidden" {
				t.Fatalf("expected runtimeconfig.cluster_local_store_forbidden, got %s", raw)
			}
		})
	}

	// 3. Two live serverfull instances sharing one ConfigStore auto-sync topology Revision & stores.
	t.Run("two_node_shared_config_store_live_sync", func(t *testing.T) {
		sharedDir := t.TempDir()
		controlPath := filepath.Join(sharedDir, "control.db")
		masterKey := randomMasterKey(t)

		node1Cfg := map[string]string{
			"DATA_DIR":             sharedDir,
			"CONTROL_STORE_DRIVER": "sqlite",
			"CONTROL_STORE_PATH":   controlPath,
			"CONFIG_MASTER_KEY":    masterKey,
			"CONFIG_SYNC_INTERVAL": "100ms",
		}
		node1 := fixtures.StartZeroConfig(t, "dev", node1Cfg)
		admin := seedRuntimeConfigAdmin(t, ctx, node1.DataStore(t), 9401)

		node2Cfg := map[string]string{
			"DATA_DIR":             t.TempDir(),
			"CONTROL_STORE_DRIVER": "sqlite",
			"CONTROL_STORE_PATH":   controlPath,
			"CONFIG_MASTER_KEY":    masterKey,
			"CONFIG_SYNC_INTERVAL": "100ms",
		}
		node2 := fixtures.StartZeroConfig(t, "dev", node2Cfg)

		before1, _ := fetchTopology(t, node1, admin.token)
		before2, _ := fetchTopology(t, node2, admin.token)
		if before2.Data.Topology.Version != before1.Data.Topology.Version {
			t.Fatalf("initial topology version mismatch: node1=%d node2=%d", before1.Data.Topology.Version, before2.Data.Topology.Version)
		}

		// Mutate topology via Console API on Node 1 (register a new isolated SQLite store).
		syncedStorePath := filepath.Join(t.TempDir(), "synced_community.db")
		st, raw, _ := doRawJSON(t, node1, http.MethodPut, "/api/v1/admin/runtime-config/stores/synced_community", admin.token, map[string]any{
			"endpoint": map[string]any{
				"driver": "sqlite",
				"path":   syncedStorePath,
			},
			"changeNote": "cluster sync test upsert store",
		})
		if st != http.StatusOK {
			t.Fatalf("node1 PUT /stores/synced_community status=%d body=%s", st, raw)
		}

		after1, _ := fetchTopology(t, node1, admin.token)
		wantVersion := after1.Data.Topology.Version
		if wantVersion <= before1.Data.Topology.Version {
			t.Fatalf("expected node1 version to advance beyond %d, got %d", before1.Data.Topology.Version, wantVersion)
		}

		// Also bind empty community group on Node 1 so Node 2 must observe both store & binding revision.
		nextBindings := after1.Data.Topology.Bindings.Clone()
		if nextBindings.Groups == nil {
			nextBindings.Groups = map[string]string{}
		}
		nextBindings.Groups["community"] = "synced_community"
		st, raw, _ = doRawJSON(t, node1, http.MethodPut, "/api/v1/admin/runtime-config/bindings", admin.token, map[string]any{
			"bindings":   nextBindings,
			"changeNote": "cluster sync test bind community",
		})
		if st != http.StatusOK {
			t.Fatalf("node1 PUT /bindings status=%d body=%s", st, raw)
		}
		final1, _ := fetchTopology(t, node1, admin.token)
		targetVersion := final1.Data.Topology.Version

		// Bounded poll on Node 2 until it observes Node 1's new revision automatically via ConfigStore sync.
		deadline := time.Now().Add(5 * time.Second)
		var synced2 topologyEnvelope
		for time.Now().Before(deadline) {
			synced2, _ = fetchTopology(t, node2, admin.token)
			if synced2.Data.Topology.Version >= targetVersion &&
				synced2.Data.Topology.Bindings.Groups["community"] == "synced_community" {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if synced2.Data.Topology.Version < targetVersion {
			t.Fatalf("node2 did not sync topology version >= %d within 5s (got version=%d, appliedSeq=%d)",
				targetVersion, synced2.Data.Topology.Version, synced2.Data.Cluster.AppliedSeq)
		}
		if synced2.Data.Topology.Bindings.Groups["community"] != "synced_community" {
			t.Fatalf("node2 did not observe synced community binding: %+v", synced2.Data.Topology.Bindings)
		}
		foundStore := false
		for _, s := range synced2.Data.Topology.Stores {
			if s.ID == "synced_community" {
				foundStore = true
				break
			}
		}
		if !foundStore {
			t.Fatalf("node2 topology stores missing synced_community: %+v", synced2.Data.Topology.Stores)
		}
	})
}
