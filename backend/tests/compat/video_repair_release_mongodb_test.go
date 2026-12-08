//go:build mongodb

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

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/videoindexworker"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestVideoIndexOperatorAndWorkerRecoverLegacyInventory(t *testing.T) {
	work := mongotest.PrivateDir(t)
	binary := filepath.Join(work, "video-index-ops")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-o", binary, "./cmd/video-index-ops")
	build.Dir = filepath.Join("..", "..")
	build.Env = testcheckout.BuildEnv()
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build operator: %v\n%s", err, out)
	}
	replica := mongotest.StartAuthReplica(t)
	db := replica.Admin.Database("video_repair_release")
	auth := func(user, role string) string {
		secret := rand.Text()
		if db.RunCommand(t.Context(), bson.D{{Key: "createUser", Value: user}, {Key: "pwd", Value: secret}, {Key: "roles", Value: bson.A{role}}}).Err() != nil {
			t.Fatal("fixture identity creation failed")
		}
		return replica.CredentialURI(db.Name(), user, secret)
	}
	reader, writer := auth("inspect", "read"), auth("repair", "readWrite")
	config := map[string]string{"DATA_DIR": filepath.Join(work, "data"), "DATABASE_NAME": db.Name(), "DATABASE_URI": writer,
		"VIDEO_INDEX_REPAIR_POLL": "40ms", "VIDEO_INDEX_REPAIR_HOLD": "100ms", "VIDEO_INDEX_REPAIR_LEASE": "4s", "VIDEO_INDEX_REPAIR_ATTEMPT_TIMEOUT": "2s", "VIDEO_INDEX_REPAIR_INVENTORY_INTERVAL": "80ms"}
	operator := func(uri, action string, wantOK bool) {
		t.Helper()
		child := exec.CommandContext(t.Context(), binary)
		child.Dir = work
		child.Env = append(testcheckout.RuntimeEnv(), "DATA_DIR="+filepath.Join(work, "data"), "DATABASE_URI="+uri, "DATABASE_NAME="+db.Name(), "VIDEO_INDEX_REPAIR_ACTION="+action)
		out, err := child.CombinedOutput()
		if (err == nil) != wantOK || bytes.Contains(out, []byte(uri)) || (wantOK && !json.Valid(bytes.TrimSpace(out))) {
			t.Fatalf("operator %s: success=%t, valid bounded report=%t", action, err == nil, json.Valid(bytes.TrimSpace(out)))
		}
	}
	names := func() int {
		rows, err := db.ListCollectionNames(t.Context(), bson.M{})
		if err != nil {
			t.Fatal("list collections")
		}
		return len(rows)
	}
	before := names()
	operator(reader, "status", true)
	if names() != before {
		t.Fatal("read-only status created collection")
	}
	for col, row := range map[string]bson.M{"videos": {"videoId": int32(41), "pendingReview": false, "title": "published"}, "removed-videos": {"videoId": int64(42)}} {
		if _, err := db.Collection(col).InsertOne(t.Context(), row); err != nil {
			t.Fatal("seed inventory")
		}
	}
	var published, archived atomic.Bool
	archived.Store(true)
	secret := rand.Text()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pwd, ok := r.BasicAuth(); !ok || pwd != secret {
			w.WriteHeader(403)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/" {
			_, _ = w.Write([]byte(`{"cluster_name":"fixture"}`))
			return
		}
		if r.URL.Query().Get("refresh") != "true" {
			w.WriteHeader(403)
			return
		}
		switch {
		case r.Method == "PUT" && r.URL.Path == "/fixture/_doc/41":
			var row struct {
				VideoID int    `json:"videoId"`
				Title   string `json:"title"`
			}
			if json.NewDecoder(r.Body).Decode(&row) != nil || row.VideoID != 41 || row.Title != "published" {
				w.WriteHeader(400)
				return
			}
			published.Store(true)
			_, _ = w.Write([]byte(`{"result":"updated"}`))
		case r.Method == "POST" && r.URL.Path == "/fixture/_delete_by_query":
			var filter struct {
				Query struct {
					Term struct {
						VideoID int `json:"videoId"`
					} `json:"term"`
				} `json:"query"`
			}
			if json.NewDecoder(r.Body).Decode(&filter) != nil || filter.Query.Term.VideoID != 42 {
				w.WriteHeader(400)
				return
			}
			archived.Store(false)
			_, _ = w.Write([]byte(`{"deleted":1}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	unhealthy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer unhealthy.Close()
	topologyWithSearch := func(searchURL string) string {
		raw, err := json.Marshal(map[string]any{
			"clusterMode": "single_node",
			"stores": map[string]any{
				"control_local": map[string]any{
					"driver": "sqlite",
					"path":   filepath.Join(work, "data", "control.db"),
				},
				"default_doc": map[string]any{
					"driver":   "mongodb",
					"uri":      writer,
					"database": db.Name(),
				},
				"search_es": map[string]any{
					"driver":   "elasticsearch",
					"uri":      searchURL,
					"database": "fixture",
					"username": "fixture",
					"password": secret,
				},
			},
			"bindings": map[string]any{
				"config":  "control_local",
				"default": "default_doc",
				"search":  "search_es",
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	cfg := func(_ context.Context, keys []string) (map[string]string, error) {
		selected := make(map[string]string, len(keys))
		for _, key := range keys {
			if value, ok := config[key]; ok {
				selected[key] = value
			}
		}
		return selected, nil
	}
	start := func() (*host.App, error) {
		plan, err := assemble.Build(t.Context(), videoindexworker.Catalog(), cfg)
		if err != nil {
			return nil, err
		}
		app, err := host.New(plan, host.Options{})
		if err == nil {
			err = app.Start(t.Context())
		}
		return app, err
	}
	config["STORAGE_TOPOLOGY_JSON"] = topologyWithSearch(unhealthy.URL)
	if _, err := start(); err == nil {
		t.Fatal("repair worker started against an unhealthy search writer")
	}
	config["STORAGE_TOPOLOGY_JSON"] = topologyWithSearch(upstream.URL)
	app, err := start()
	if err != nil {
		t.Fatalf("start repair profile: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if app.Stop(ctx) != nil {
			t.Error("worker failed to drain")
		}
	}()
	wait := func(round int) {
		t.Helper()
		end := time.Now().Add(22 * time.Second)
		for time.Now().Before(end) {
			if published.Load() && !archived.Load() {
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatalf("inventory round %d: public=%t archived=%t", round, published.Load(), archived.Load())
	}
	wait(1)
	// The remote system can apply an old request even after the sender stopped waiting.
	// No HTTP action or manual enrollment follows this deliberately late completion.
	archived.Store(true)
	published.Store(false)
	wait(2)
	operator(reader, "status", true)
}
