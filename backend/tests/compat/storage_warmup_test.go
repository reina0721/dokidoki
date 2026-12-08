package compat_test

import (
	"database/sql"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
)

func TestConsoleWarmFailurePreservesDurableTopologyAndPool(t *testing.T) {
	dir := t.TempDir()
	srv := fixtures.StartZeroConfig(t, "dev", nil)
	source := srv.DataStore(t)
	admin := seedRuntimeConfigAdmin(t, t.Context(), source, 9283)
	const prefix = "/api/v1/admin/runtime-config/"
	register := func(path string) {
		t.Helper()
		status, body, _ := doRawJSON(t, srv, http.MethodPut, prefix+"stores/warm_candidate", admin.token, map[string]any{"endpoint": map[string]any{"driver": "sqlite", "path": path}})
		if status != http.StatusOK {
			t.Fatalf("register candidate: %d %s", status, body)
		}
	}
	// A directory cannot be opened as a SQLite database file on any platform.
	register(dir)
	before, _ := fetchTopology(t, srv, admin.token)
	previous := before.Data.Topology
	bindings := previous.Bindings.Clone()
	if bindings.Extensions == nil {
		bindings.Extensions = map[string]string{}
	}
	bindings.Extensions["domains.blocking"] = "warm_candidate"
	status, body, _ := doRawJSON(t, srv, http.MethodPut, prefix+"bindings", admin.token, map[string]any{"bindings": bindings, "expectedVersion": previous.Version, "forceNonEmpty": true})
	if status != http.StatusServiceUnavailable {
		t.Fatalf("unusable target accepted: status=%d", status)
	}
	db, err := sql.Open("sqlite", filepath.Join(srv.DataDir, "control.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version int64
	if err := db.QueryRowContext(t.Context(), `SELECT version FROM control_config_namespaces WHERE namespace='system.topology'`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	after, _ := fetchTopology(t, srv, admin.token)
	if version != previous.Version || after.Data.Topology.Version != version || after.Data.Topology.Bindings.Extensions["domains.blocking"] != previous.Bindings.Extensions["domains.blocking"] {
		t.Fatalf("failed warmup changed topology: previous=%d durable=%d live=%d", previous.Version, version, after.Data.Topology.Version)
	}
	find := func(top storage.TopologyView) storage.SlotStatus {
		t.Helper()
		for _, slot := range top.Slots {
			if slot.Scope == "domains.blocking" {
				return slot
			}
		}
		t.Fatal("missing blocking pool")
		return storage.SlotStatus{}
	}
	old, live := find(previous), find(after.Data.Topology)
	if old.ActiveGeneration != live.ActiveGeneration || old.StoreID != live.StoreID || live.LastSwapError == "" {
		t.Fatalf("failed warmup changed pool or lost diagnostics: %+v", live)
	}
	status, body, _ = doRawJSON(t, srv, http.MethodPost, "/api/v1/me/blocks", admin.token, map[string]any{"kind": "keyword", "value": "warm-retry"})
	if status != http.StatusCreated {
		t.Fatalf("source write: %d %s", status, body)
	}
	if n, err := source.Collection("blocklists").Count(t.Context(), datastore.Eq("value", "warm-retry")); err != nil || n != 1 {
		t.Fatalf("source rows=%d err=%v", n, err)
	}
	register(filepath.Join(dir, "target.db"))
	status, body, _ = doRawJSON(t, srv, http.MethodPost, prefix+"migrations", admin.token, map[string]any{"scopeKind": "extension", "target": "domains.blocking", "targetStoreId": "warm_candidate"})
	if status != http.StatusOK {
		t.Fatalf("migration retry: %d %s", status, body)
	}
	final, _ := fetchTopology(t, srv, admin.token)
	slot := find(final.Data.Topology)
	if slot.StoreID != "warm_candidate" || slot.LastSwapError != "" || final.Data.Topology.Bindings.Extensions["domains.blocking"] != slot.StoreID {
		t.Fatalf("retry failed to switch pool: %+v", slot)
	}
	assertBlockKeywords(t, srv, admin.token, "warm-retry")
}
