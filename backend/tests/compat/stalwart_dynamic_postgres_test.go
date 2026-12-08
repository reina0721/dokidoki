//go:build postgres

package compat_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func isolatedPostgresSchemaURI(t *testing.T, prefix string) string {
	t.Helper()
	uri := strings.TrimSpace(os.Getenv("DOKIDOKI_TEST_POSTGRES_URI"))
	if uri == "" {
		t.Fatal("DOKIDOKI_TEST_POSTGRES_URI must be set when running -tags postgres")
	}
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatalf("parse DOKIDOKI_TEST_POSTGRES_URI: %v", err)
	}
	conn, err := pgx.Connect(t.Context(), uri)
	if err != nil {
		t.Fatalf("connect PostgreSQL: %v", err)
	}
	schema := prefix + "_" + strings.ToLower(datastore.NewID()[:12])
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		defer conn.Close(ctx)
		if _, err := conn.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
			t.Errorf("drop schema %s: %v", schema, err)
		}
	})
	if _, err := conn.Exec(t.Context(), "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema %s: %v", schema, err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}

func TestDynamicMigrationSQLitePostgresRoundtrip(t *testing.T) {
	pgURI := isolatedPostgresSchemaURI(t, "dk_compat_mig")
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()

	srv := fixtures.StartLite(t, "dev", nil)
	ds := srv.DataStore(t)
	admin := seedRuntimeConfigAdmin(t, ctx, ds, 9221)
	if st, raw, _ := doRawJSON(t, srv, http.MethodPost, "/api/v1/me/blocks", admin.token, map[string]any{
		"kind":  "keyword",
		"value": "mig-pg-alpha",
	}); st != http.StatusCreated {
		t.Fatalf("seed block failed: status=%d body=%s", st, raw)
	}

	st, raw, probeBody := doRawJSON(t, srv, http.MethodPost, "/api/v1/admin/runtime-config/stores/probe", admin.token, map[string]any{
		"driver": "postgresql",
		"uri":    pgURI,
	})
	if st != http.StatusOK || probeBody["data"].(map[string]any)["reachable"] != true {
		t.Fatalf("POST /stores/probe postgresql failed: status=%d body=%s", st, raw)
	}
	st, raw, _ = doRawJSON(t, srv, http.MethodPut, "/api/v1/admin/runtime-config/stores/pg_community", admin.token, map[string]any{
		"endpoint":   map[string]any{"driver": "postgresql", "uri": pgURI},
		"changeNote": "register postgres community target",
	})
	if st != http.StatusOK {
		t.Fatalf("PUT pg_community status=%d body=%s", st, raw)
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

	runMig("pg_community")
	if st, raw, _ := doRawJSON(t, srv, http.MethodPost, "/api/v1/me/blocks", admin.token, map[string]any{
		"kind":  "keyword",
		"value": "mig-pg-beta",
	}); st != http.StatusCreated {
		t.Fatalf("write on PostgreSQL target failed: status=%d body=%s", st, raw)
	}
	assertBlockKeywords(t, srv, admin.token, "mig-pg-alpha", "mig-pg-beta")

	roundtripPath := filepath.Join(t.TempDir(), "community_pg_roundtrip.db")
	st, raw, _ = doRawJSON(t, srv, http.MethodPut, "/api/v1/admin/runtime-config/stores/sqlite_roundtrip", admin.token, map[string]any{
		"endpoint":   map[string]any{"driver": "sqlite", "path": roundtripPath},
		"changeNote": "register sqlite roundtrip target",
	})
	if st != http.StatusOK {
		t.Fatalf("PUT sqlite_roundtrip status=%d body=%s", st, raw)
	}
	runMig("sqlite_roundtrip")
	assertBlockKeywords(t, srv, admin.token, "mig-pg-alpha", "mig-pg-beta")
}

func TestStatelessHAPostgresRejectsEmbeddedLocalViaConsole(t *testing.T) {
	ctrlURI := isolatedPostgresSchemaURI(t, "dk_ha_ctrl")
	appURI := isolatedPostgresSchemaURI(t, "dk_ha_app")
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()

	haTopRaw, _ := json.Marshal(map[string]any{
		"clusterMode": "stateless_ha",
		"stores": map[string]any{
			"ctrl_pg": map[string]any{"driver": "postgresql", "uri": ctrlURI},
			"app_pg":  map[string]any{"driver": "postgresql", "uri": appURI},
		},
		"bindings": map[string]any{
			"config":  "ctrl_pg",
			"default": "app_pg",
			"jobs":    "app_pg",
			"audit":   "app_pg",
		},
	})
	haSrv := fixtures.StartLite(t, "dev", map[string]string{
		"CLUSTER_MODE":              "stateless_ha",
		"CONFIG_MASTER_KEY":         randomMasterKey(t),
		"STORAGE_TOPOLOGY_JSON":     string(haTopRaw),
		"OBJECT_STORAGE_LOCAL_ROOT": filepath.Join(t.TempDir(), "blobs"),
	})
	haStore := datastoretest.OpenEndpoint(t, "test.ha.seed", storage.Endpoint{
		ID:       "app_pg",
		Driver:   "postgresql",
		Kind:     storage.KindRelational,
		Locality: storage.LocalityNetworkShared,
		URI:      appURI,
	})
	haAdmin := seedRuntimeConfigAdmin(t, ctx, haStore, 9321)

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
