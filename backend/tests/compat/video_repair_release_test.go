package compat_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/asyncworker"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestVideoIndexOperatorAndWorkerOnSQLite(t *testing.T) {
	work := testcheckout.PrivateDir(t)
	binary := filepath.Join(work, "dokidoki-ops")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-o", binary, "./cmd/dokidoki-ops")
	build.Dir = filepath.Join("..", "..")
	build.Env = testcheckout.BuildEnv()
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build dokidoki-ops: %v\n%s", err, out)
	}

	dataDir := filepath.Join(work, "data")
	ds := datastoretest.OpenEndpoint(t, "domains.videos", storage.Endpoint{
		ID:       "data_local",
		Driver:   "sqlite",
		Kind:     storage.KindRelational,
		Locality: storage.LocalityEmbeddedLocal,
		Path:     filepath.Join(dataDir, "data.db"),
	}, datastore.SchemaSpec{
		ID: "videos",
		Collections: []datastore.CollectionSpec{
			{Name: "videos", PrimaryKey: "_id"},
			{Name: "removed-videos", PrimaryKey: "_id"},
		},
	})
	if err := ds.Collection("videos").InsertOne(t.Context(), datastore.Document{
		"_id": "v-41", "videoId": int64(41), "pendingReview": false, "title": "published",
	}); err != nil {
		t.Fatalf("seed video: %v", err)
	}
	if err := ds.Collection("removed-videos").InsertOne(t.Context(), datastore.Document{
		"_id": "r-42", "videoId": int64(42),
	}); err != nil {
		t.Fatalf("seed removed-video: %v", err)
	}

	operator := func(action string) string {
		t.Helper()
		child := exec.CommandContext(t.Context(), binary, "search-index", "--action", action)
		child.Dir = work
		child.Env = append(testcheckout.RuntimeEnv(), "DATA_DIR="+dataDir)
		out, err := child.CombinedOutput()
		if err != nil || !json.Valid(bytes.TrimSpace(out)) {
			t.Fatalf("operator %s failed: err=%v out=%s", action, err, out)
		}
		return string(bytes.TrimSpace(out))
	}
	_ = operator("status")

	var published, archived atomic.Bool
	archived.Store(true)
	secret := rand.Text()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pwd, ok := r.BasicAuth(); !ok || pwd != secret {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/" {
			_, _ = w.Write([]byte(`{"cluster_name":"fixture"}`))
			return
		}
		if r.URL.Query().Get("refresh") != "true" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/fixture/_doc/41":
			published.Store(true)
			_, _ = w.Write([]byte(`{"result":"updated"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/fixture/_delete_by_query":
			archived.Store(false)
			_, _ = w.Write([]byte(`{"deleted":1}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	rawTop, err := json.Marshal(map[string]any{
		"clusterMode": "single_node",
		"stores": map[string]any{
			"control_local": map[string]any{"driver": "sqlite", "path": filepath.Join(dataDir, "control.db")},
			"data_local":    map[string]any{"driver": "sqlite", "path": filepath.Join(dataDir, "data.db")},
			"search_es": map[string]any{
				"driver":   "elasticsearch",
				"uri":      upstream.URL,
				"database": "fixture",
				"username": "fixture",
				"password": secret,
			},
		},
		"bindings": map[string]any{
			"config":  "control_local",
			"default": "data_local",
			"search":  "search_es",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	cfgMap := map[string]string{
		"DATA_DIR":                             dataDir,
		"STORAGE_TOPOLOGY_JSON":                string(rawTop),
		"VIDEO_INDEX_REPAIR_POLL":              "40ms",
		"VIDEO_INDEX_REPAIR_HOLD":              "100ms",
		"VIDEO_INDEX_REPAIR_LEASE":             "4s",
		"VIDEO_INDEX_REPAIR_ATTEMPT_TIMEOUT":   "2s",
		"VIDEO_INDEX_REPAIR_INVENTORY_INTERVAL": "80ms",
	}
	plan, err := assemble.Build(t.Context(), asyncworker.Catalog(), func(_ context.Context, keys []string) (map[string]string, error) {
		out := make(map[string]string, len(keys))
		for _, k := range keys {
			if v, ok := cfgMap[k]; ok {
				out[k] = v
			}
		}
		return out, nil
	})
	if err != nil {
		t.Fatalf("assemble asyncworker: %v", err)
	}
	app, err := host.New(plan, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("start asyncworker: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := app.Stop(ctx); err != nil {
			t.Errorf("stop asyncworker: %v", err)
		}
	}()

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if published.Load() && !archived.Load() {
			_ = operator("status")
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("inventory recovery did not complete on SQLite: published=%t archived=%t status=%s", published.Load(), archived.Load(), operator("status"))
}
