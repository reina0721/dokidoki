package compat_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestCanceledVideoApprovalRetainsRequestCorrelation(t *testing.T) {
	if !inFixture(t, true) {
		return
	}
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	const path = "/video/pending/approved"
	const private = "test-private-review-token"
	for name, row := range map[string]bson.M{
		"user-auths": {"UUID": "reviewer", "uid": int64(6), "token": private, "roles": bson.A{"reviewer"}},
		"user-infos": {"UUID": "reviewer", "uid": int64(6), "username": "reviewer"},
		"rbac-roles": {"roleName": "reviewer", "apiPathPermissions": bson.A{path}},
		"videos":     {"videoId": int64(7), "uploaderUUID": "reviewer", "title": "title", "pendingReview": true},
	} {
		if _, err := db.Collection(name).InsertOne(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	requestCtx, disconnect := context.WithCancel(ctx)
	defer disconnect()
	var writes, repairs atomic.Int32
	repairAttempted := make(chan struct{}, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		switch {
		case r.Method == "PUT" && r.URL.Path == "/videos/_doc/7":
			writes.Add(1)
			disconnect()
			select {
			case <-r.Context().Done():
			case <-ctx.Done():
			}
		case r.Method == "POST" && r.URL.Path == "/videos/_delete_by_query":
			repairs.Add(1)
			select {
			case repairAttempted <- struct{}{}:
			default:
			}
			http.Error(w, private, http.StatusServiceUnavailable)
		default:
			t.Error("unexpected index operation")
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	events := captureLog(t)
	base := fixtureConfig(os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), db.Name())
	plan, err := assemble.Build(ctx, serverfull.Catalog(), func(c context.Context, keys []string) (map[string]string, error) {
		values, err := base(c, keys)
		values["ELASTICSEARCH_CLUSTER_HOST"] = upstream.URL
		values["ELASTICSEARCH_ADMIN_USERNAME"] = "fixture"
		values["ELASTICSEARCH_ADMIN_PASSWORD"] = private
		values["ELASTICSEARCH_VIDEO_INDEX"] = "videos"
		return values, err
	})
	if err != nil {
		t.Fatal(err)
	}
	app, err := host.New(plan, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err = app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	})
	var address string
	decoder := json.NewDecoder(bytes.NewReader(events()))
	for address == "" {
		var record struct{ Address string }
		if err := decoder.Decode(&record); err != nil {
			t.Fatal("missing startup address", err)
		}
		address = record.Address
	}
	req, err := http.NewRequestWithContext(requestCtx, "POST", "http://"+address+path, strings.NewReader(`{"videoId":7}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", "uuid=reviewer; uid=6; token="+private)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	response, err := client.Do(req)
	if response != nil {
		response.Body.Close()
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatal("the upstream write did not interrupt the actual client request", err)
	}
	select {
	case <-repairAttempted:
	case <-ctx.Done():
		t.Fatal("detached reconciliation never reached the index")
	}
	// Wait for the admitted handler to finish and emit its completion record.
	if err = app.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if writes.Load() != 1 || repairs.Load() != 1 {
		t.Fatal("unexpected number of index operations", writes.Load(), repairs.Load())
	}
	if err = db.Collection("videos").FindOne(ctx, bson.M{"videoId": 7, "pendingReview": true, "_reviewIndexLock": bson.M{"$exists": false}}).Err(); err != nil {
		t.Fatal("approval should have rolled back", err)
	}
	raw := events()
	if bytes.Contains(raw, []byte(private)) {
		t.Fatal("private request or upstream data appeared in the logs")
	}
	ids := map[string]string{}
	decoder = json.NewDecoder(bytes.NewReader(raw))
	for decoder.More() {
		var record struct {
			Msg, Owner, Operation string
			ID                    string `json:"correlation_id"`
		}
		if err := decoder.Decode(&record); err != nil {
			t.Fatal(err)
		}
		if record.Msg != "http request" && record.Msg != "video search index reconciliation failed" {
			continue
		}
		if record.Owner != "video-management" || record.Operation != "POST "+path || record.ID == "" || ids[record.Msg] != "" {
			t.Fatal("invalid or duplicate operation record", record.Msg)
		}
		ids[record.Msg] = record.ID
	}
	if len(ids) != 2 || ids["http request"] != ids["video search index reconciliation failed"] {
		t.Fatal("completion and final reconciliation failure lack a common request identity")
	}
}
