//go:build mongodb

package compat_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestDynamicMigrationSQLiteMongoRoundtrip(t *testing.T) {
	mongoURI := strings.TrimSpace(os.Getenv("DOKIDOKI_TEST_MONGODB_URI"))
	if mongoURI == "" {
		t.Fatal("DOKIDOKI_TEST_MONGODB_URI must be set when running -tags mongodb")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()

	srv := fixtures.StartZeroConfigFull(t, "dev", nil)
	ds := srv.DataStore(t)
	admin := seedRuntimeConfigAdmin(t, ctx, ds, 9211)
	if st, raw, _ := doRawJSON(t, srv, http.MethodPost, "/api/v1/me/blocks", admin.token, map[string]any{
		"kind":  "keyword",
		"value": "mig-mongo-alpha",
	}); st != http.StatusCreated {
		t.Fatalf("seed block failed: status=%d body=%s", st, raw)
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

	st, raw, probeBody := doRawJSON(t, srv, http.MethodPost, "/api/v1/admin/runtime-config/stores/probe", admin.token, map[string]any{
		"driver":   "mongodb",
		"uri":      mongoURI,
		"database": mongoDBName,
	})
	if st != http.StatusOK || probeBody["data"].(map[string]any)["reachable"] != true {
		t.Fatalf("POST /stores/probe mongodb failed: status=%d body=%s", st, raw)
	}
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

	runMig := func(targetStoreID string) storage.MigrationStatus {
		t.Helper()
		mst, mraw, _ := doRawJSON(t, srv, http.MethodPost, "/api/v1/admin/runtime-config/migrations", admin.token, map[string]any{
			"scopeKind":     "group",
			"scopeId":       "community",
			"targetStoreId": targetStoreID,
			"copyOnly":      false,
		})
		if mst != http.StatusAccepted {
			t.Fatalf("POST /migrations -> %s status=%d body=%s", targetStoreID, mst, mraw)
		}
		var startEnv struct {
			Data storage.MigrationStatus `json:"data"`
		}
		if err := json.Unmarshal(mraw, &startEnv); err != nil || startEnv.Data.ID == "" {
			t.Fatalf("decode migration start: %v raw=%s", err, mraw)
		}
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			gst, graw, _ := doRawJSON(t, srv, http.MethodGet, "/api/v1/admin/runtime-config/migrations/"+startEnv.Data.ID, admin.token, nil)
			if gst != http.StatusOK {
				t.Fatalf("GET /migrations/%s status=%d body=%s", startEnv.Data.ID, gst, graw)
			}
			var pollEnv struct {
				Data storage.MigrationStatus `json:"data"`
			}
			if err := json.Unmarshal(graw, &pollEnv); err != nil {
				t.Fatalf("decode poll: %v raw=%s", err, graw)
			}
			if pollEnv.Data.State == "completed" {
				return pollEnv.Data
			}
			if pollEnv.Data.State == "failed" {
				t.Fatalf("migration failed: %+v", pollEnv.Data)
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatalf("migration %s timed out", startEnv.Data.ID)
		return storage.MigrationStatus{}
	}

	runMig("mongo_community")
	if st, raw, _ := doRawJSON(t, srv, http.MethodPost, "/api/v1/me/blocks", admin.token, map[string]any{
		"kind":  "keyword",
		"value": "mig-mongo-beta",
	}); st != http.StatusCreated {
		t.Fatalf("write on MongoDB target failed: status=%d body=%s", st, raw)
	}
	assertBlockKeywords(t, srv, admin.token, "mig-mongo-alpha", "mig-mongo-beta")

	roundtripPath := filepath.Join(t.TempDir(), "community_roundtrip.db")
	st, raw, _ = doRawJSON(t, srv, http.MethodPut, "/api/v1/admin/runtime-config/stores/sqlite_roundtrip", admin.token, map[string]any{
		"endpoint":   map[string]any{"driver": "sqlite", "path": roundtripPath},
		"changeNote": "register sqlite roundtrip target",
	})
	if st != http.StatusOK {
		t.Fatalf("PUT sqlite_roundtrip status=%d body=%s", st, raw)
	}
	runMig("sqlite_roundtrip")
	assertBlockKeywords(t, srv, admin.token, "mig-mongo-alpha", "mig-mongo-beta")
}

func TestStatelessHAMongoRejectsEmbeddedLocalViaConsole(t *testing.T) {
	mongoURI := strings.TrimSpace(os.Getenv("DOKIDOKI_TEST_MONGODB_URI"))
	if mongoURI == "" {
		t.Fatal("DOKIDOKI_TEST_MONGODB_URI must be set when running -tags mongodb")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()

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
	haSrv := fixtures.StartZeroConfigFull(t, "dev", map[string]string{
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

	st, raw, errBody := doRawJSON(t, haSrv, http.MethodPut, "/api/v1/admin/runtime-config/stores/local_forbidden", haAdmin.token, map[string]any{
		"endpoint":   map[string]any{"driver": "sqlite", "path": filepath.Join(t.TempDir(), "forbidden_ha.db")},
		"changeNote": "attempt forbidden embedded_local store in stateless_ha",
	})
	if st != http.StatusUnprocessableEntity {
		t.Fatalf("PUT /stores/local_forbidden in stateless_ha: status=%d want 422, body=%s", st, raw)
	}
	if errObj, _ := errBody["error"].(map[string]any); errObj == nil || errObj["code"] != "runtimeconfig.cluster_local_store_forbidden" {
		t.Fatalf("expected runtimeconfig.cluster_local_store_forbidden, got %s", raw)
	}
}
