package compat_test

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/composition/state"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func fixtureConfig(uri, name string) assemble.LoadConfig {
	return func(context.Context, []string) (map[string]string, error) {
		return map[string]string{
			"SERVER_ENV": "stg", "SERVER_HOST": "127.0.0.1", "SERVER_TLS_MODE": "proxy",
			"CORS_ALLOWED_ORIGINS": "https://web.example", "MONGODB_NAME": name, "MONGODB_URI": uri,
			"MONGODB_MAX_POOL_SIZE": "10", "MONGODB_TIMEOUT": "8s",
			"GENERAL_EMAIL_VERIFICATION_CODE_DAILY_MAX_CREATE_ATTEMPTS":   "3",
			"GENERAL_EMAIL_VERIFICATION_CODE_DAILY_MAX_VERIFIER_ATTEMPTS": "5",
			"GENERAL_EMAIL_VERIFICATION_CODE_COOLINGDOWN_SECONDS":         "60",
			"GENERAL_EMAIL_VERIFICATION_CODE_TIMEOUT_MILLISECONDS":        "1800000",
		}, nil
	}
}

// Capture the real telemetry sink at construction. JSON is read after the
// synchronous Start returns and before requests emit access logs.
func captureLog(t *testing.T) func() []byte {
	t.Helper()
	file, err := os.Create(filepath.Join(t.TempDir(), "application.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stdout
	os.Stdout = file
	t.Cleanup(func() {
		os.Stdout = previous
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	})
	return func() []byte {
		t.Helper()
		b, err := os.ReadFile(file.Name())
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
}
func TestReverseProductOverHTTP(t *testing.T) {
	if !inFixture(t, true) {
		return
	}
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	const archiveID = int64(7612)
	if _, err := db.Collection("removed-videos").InsertOne(ctx, bson.M{"videoId": archiveID}); err != nil {
		t.Fatal(err)
	}
	events := captureLog(t)
	state.Mode = "reverse"
	catalog := serverfull.Catalog()
	forward, err := assemble.Resolve(catalog.Profile, catalog.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(catalog.Profile.Selected)
	slices.Reverse(catalog.Manifests)
	reverse, err := assemble.Resolve(catalog.Profile, catalog.Manifests)
	if err != nil || !slices.Equal(forward.Order, reverse.Order) || !slices.Equal(forward.Edges, reverse.Edges) {
		t.Fatal("reversed declarations changed the plan", err)
	}
	plan, err := assemble.Build(ctx, catalog, fixtureConfig(os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), db.Name()))
	if err != nil {
		t.Fatal(err)
	}
	product, err := host.New(plan, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := product.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stop, cancel := context.WithTimeout(context.Background(), 16*time.Second)
		defer cancel()
		if err := product.Stop(stop); err != nil {
			t.Error(err)
		}
	})

	// Ask the OS for a port only once. Read the bound endpoint from the product's
	// startup record before any requests start emitting access logs.
	var addr string
	logs := json.NewDecoder(bytes.NewReader(events()))
	for addr == "" {
		var event struct{ Address string }
		if err := logs.Decode(&event); err != nil {
			t.Fatalf("missing listener address: %v", err)
		}
		addr = event.Address
	}
	ip, port, err := net.SplitHostPort(addr)
	if err != nil || ip != "127.0.0.1" || port == "0" {
		t.Fatalf("unexpected bound address %q: %v", addr, err)
	}
	var seq struct {
		Value int64 `bson:"sequenceValue"`
	}
	if err := db.Collection("sequence-values").FindOne(ctx, bson.M{"_id": "video"}).Decode(&seq); err != nil || seq.Value != archiveID {
		t.Fatalf("video setup did not run before HTTP startup: sequence=%d, %v", seq.Value, err)
	}
	transport := &http.Transport{}
	client := &http.Client{Transport: transport, Timeout: 4 * time.Second}
	t.Cleanup(transport.CloseIdleConnections)
	get := func(path, uuid string) (int, http.Header, string) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", "https://web.example")
		if uuid != "" {
			fixtures.SetSession(req, uuid, "session-test")
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, resp.Header, string(data)
	}
	if status, h, body := get("/readyz", ""); status != 200 || h.Get("Cache-Control") != "no-store" || body != `{"status":"ready"}` {
		t.Fatalf("readiness: %d %q %q", status, h.Get("Cache-Control"), body)
	}
	if status, _, body := get("/?something=Beautiful", ""); status != 200 || body != "Hello Beautiful World" {
		t.Fatalf("hello: %d %q", status, body)
	}
	verifyOperation(t, get)
	verifySetupOrder(t, state.Setups)
	verifyRouteInventory(t, state.Routes)
	verifyMailRegistration(t, client, "http://"+addr, &state.Deliveries)
	const path = "/rbac/getRbacApiPath"
	if status, h, body := get(path, "unknown"); status != 403 || h.Get("Access-Control-Allow-Origin") != "" || !strings.Contains(body, "权限不足") {
		t.Fatalf("path denial: %d %q %q", status, h.Get("Access-Control-Allow-Origin"), body)
	}
	if _, err := db.Collection("user-auths").InsertOne(ctx, bson.M{"UUID": "member", "uid": int64(3), "token": "session-test", "roles": bson.A{"reader"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("rbac-roles").InsertOne(ctx, bson.M{"roleName": "reader", "roleUuid": "reader-test", "apiPathPermissions": bson.A{path}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("rbac-api-lists").InsertOne(ctx, bson.M{"apiPath": path, "apiPathUuid": "list-test"}); err != nil {
		t.Fatal(err)
	}
	status, h, body := get(path+"?page=1", "member")
	var listing struct {
		Success bool
		Count   int
		Result  []struct {
			APIPath        string
			IsAssignedOnce bool
		}
	}
	if err := json.Unmarshal([]byte(body), &listing); err != nil || status != 200 || h.Get("Access-Control-Allow-Origin") != "https://web.example" ||
		!listing.Success || listing.Count != 1 || len(listing.Result) != 1 || listing.Result[0].APIPath != path || !listing.Result[0].IsAssignedOnce {
		t.Fatalf("permitted path: %d %q %q", status, h.Get("Access-Control-Allow-Origin"), body)
	}
	signal, cancel := context.WithCancel(ctx)
	cancel()
	if err := product.Wait(signal); err != nil {
		t.Fatal(err)
	}
}
