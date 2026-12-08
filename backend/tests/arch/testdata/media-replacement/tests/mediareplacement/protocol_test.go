package mediareplacement_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/videoindexworker"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type reservation struct{ Length, Metadata string }
type projected struct {
	ID                                 int64
	Title, Description, Category, Tags string
}
type peer struct {
	mu            sync.Mutex
	reserves      []reservation
	searches      []string
	updates       map[int64]projected
	removed       map[int64]bool
	writeAttempts []int64
	withdrawals   []int64
}

// Disconnect after observing the remote side effect, before sending any acknowledgement.
func dropAck(t *testing.T, w http.ResponseWriter) {
	t.Helper()
	conn, _, err := w.(http.Hijacker).Hijack()
	if err != nil {
		t.Error(err)
		return
	}
	_ = conn.Close()
}

func newPeer(t *testing.T) (*peer, string) {
	t.Helper()
	p := &peer{updates: make(map[int64]projected), removed: make(map[int64]bool)}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		switch r.URL.Path {
		case "/reserve":
			var v reservation
			if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
				t.Error(err)
				return
			}
			p.reserves = append(p.reserves, v)
			if v.Length == "91" {
				dropAck(t, w)
				return
			}
			io.WriteString(w, `{"Location":"https://media.invalid/session/7"}`)
		case "/find":
			var v struct{ Keyword string }
			if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
				t.Error(err)
				return
			}
			p.searches = append(p.searches, v.Keyword)
			if v.Keyword == "unavailable" {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			io.WriteString(w, `{"IDs":[999,8,7,7]}`)
		case "/publish":
			var v projected
			if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
				t.Error(err)
				return
			}
			p.updates[v.ID] = v
			p.writeAttempts = append(p.writeAttempts, v.ID)
			if v.ID == 9 {
				dropAck(t, w)
				return
			}
		case "/withdraw":
			var id int64
			if err := json.NewDecoder(r.Body).Decode(&id); err != nil {
				t.Error(err)
				return
			}
			p.removed[id] = true
			p.withdrawals = append(p.withdrawals, id)
			delete(p.updates, id)
		default:
			t.Errorf("unexpected vendor protocol %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return p, srv.URL
}

func TestSiteConsumesNeutralMediaProtocols(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 90*time.Second)
	p, url := newPeer(t)
	add := func(name string, doc bson.M) {
		t.Helper()
		if _, err := db.Collection(name).InsertOne(ctx, doc); err != nil {
			t.Fatal(err)
		}
	}
	seedMediaSession(t, ctx, db)
	videoUUID := func(id int64) string { return fmt.Sprintf("0194a1b0-7c42-7000-8c30-%012d", id) }
	for id, title := range map[int64]string{7: "visible", 8: "pending", 9: "ack lost"} {
		row := bson.M{"videoId": id, "videoUuid": videoUUID(id), "title": title, "uploaderUUID": "actor", "uploaderId": int64(17), "status": "pending", "pendingReview": true, "visibility": "public", "uploadDate": time.Now().UnixMilli()}
		if id == 7 {
			row["pendingReview"] = false
			row["status"] = "published"
		}
		if id == 8 {
			row["description"] = nil
			row["tagIds"] = bson.A{}
		}
		add("videos", row)
	}
	site := fixtures.StartWithConfig(t, "dev", db, map[string]string{"MEDIA_FIXTURE_ENDPOINT": url})
	call := func(method, path, body string, wantStatus int) (*http.Response, []byte) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, site.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		fixtures.SetBearer(req, "local")
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := site.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != wantStatus {
			t.Fatalf("response %d %q %v", resp.StatusCode, data, err)
		}
		return resp, data
	}
	const upload = "/api/v1/videos/upload-sessions"
	for _, raw := range []string{"17bytes", "bad"} {
		resp, body := call("POST", upload, fmt.Sprintf(`{"fileSizeBytes":%q}`, raw), 400)
		assertMediaError(t, body, "http.bad_request")
		if resp.Header.Get("Location") != "" {
			t.Fatal("malformed size granted upload", resp.Header)
		}
	}
	_, invalid := call("POST", upload, `{"fileSizeBytes":0}`, 422)
	assertMediaError(t, invalid, "videos.invalid_input")
	for _, size := range []int{17, 18} {
		resp, body := call("POST", upload, fmt.Sprintf(`{"fileSizeBytes":%d,"metadata":"name c29uZw=="}`, size), 201)
		var grant struct {
			Data struct{ UploadURL, ExpiresAt string }
		}
		if err := json.Unmarshal(body, &grant); err != nil || grant.Data.UploadURL != "https://media.invalid/session/7" || resp.Header.Get("Location") != grant.Data.UploadURL || resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("upload grant: %s %v %v", body, resp.Header, err)
		}
		if expires, err := time.Parse(time.RFC3339, grant.Data.ExpiresAt); err != nil || !expires.After(time.Now()) {
			t.Fatal("upload expiry", grant.Data.ExpiresAt, err)
		}
	}
	_, result := call("GET", "/api/v1/videos?query=matrix", "", 200)
	var view struct {
		Data []struct{ VideoID int64 }
		Meta struct{ Page struct{ Total int64 } }
	}
	if err := json.Unmarshal(result, &view); err != nil || view.Meta.Page.Total != 1 || len(view.Data) != 1 || view.Data[0].VideoID != 7 {
		t.Fatal(string(result), err)
	}
	approve := func(id int64) {
		t.Helper()
		_, body := call("POST", "/api/v1/admin/videos/"+videoUUID(id)+"/approve", "", 200)
		var reply struct {
			Data struct {
				VideoID int64
				Status  string
			}
		}
		if err := json.Unmarshal(body, &reply); err != nil || reply.Data.VideoID != id || reply.Data.Status != "published" {
			t.Fatalf("approval %d: %s %v", id, body, err)
		}
		if n, err := db.Collection("videos").CountDocuments(ctx, bson.M{"videoId": id, "status": "published", "pendingReview": false}); err != nil || n != 1 {
			t.Fatal("missing publication", id, n, err)
		}
	}
	approve(8)
	failedTUS, body := call("POST", upload, `{"fileSizeBytes":91,"metadata":"name c29uZw=="}`, 503)
	assertMediaError(t, body, "videos.upload_unavailable")
	if failedTUS.Header.Get("Location") != "" {
		t.Fatal("unconfirmed upload", failedTUS.Header)
	}
	_, body = call("GET", "/api/v1/videos?query=unavailable", "", 503)
	assertMediaError(t, body, "videos.search_unavailable")
	// Publication commits before the external index write. An unconfirmed
	// update stays pending for repair until the next authoritative mutation.
	approve(9)
	if n, err := db.Collection("video-index-repairs").CountDocuments(ctx, bson.M{"_id": int64(9), "state": "waiting"}); err != nil || n != 1 {
		t.Fatal("missing durable repair after unconfirmed remote write", n, err)
	}
	p.mu.Lock()
	published, withdrawals := p.updates[9], len(p.withdrawals)
	p.mu.Unlock()
	if published.Title != `"ack lost"` || withdrawals != 0 {
		t.Fatal("unexpected publication or early withdrawal", published, withdrawals)
	}
	_, body = call("DELETE", "/api/v1/admin/videos/"+videoUUID(9), "", 204)
	if len(body) != 0 {
		t.Fatalf("delete body %s", body)
	}
	if n, err := db.Collection("video-index-repairs").CountDocuments(ctx, bson.M{"_id": int64(9), "state": "clean"}); err != nil || n != 1 {
		t.Fatal("missing repair confirmation", n, err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !slices.Equal(p.writeAttempts, []int64{8, 9}) || !slices.Equal(p.withdrawals, []int64{9}) || !p.removed[9] {
		t.Fatal("unexpected projection writes or withdrawals", p.writeAttempts, p.withdrawals)
	}
	if !slices.Equal(p.reserves, []reservation{{"17", "name c29uZw=="}, {"18", "name c29uZw=="}, {"91", "name c29uZw=="}}) || !slices.Equal(p.searches, []string{"matrix", "unavailable"}) {
		t.Fatal(p.reserves, p.searches)
	}
	if got := p.updates[8]; got != (projected{8, `"pending"`, `""`, `""`, "[]"}) {
		t.Fatalf("unexpected title, normalized description, category or tags: %#v", got)
	}
}

func TestWorkerRepairsThroughNeutralProjection(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, time.Minute)
	p, url := newPeer(t)
	for collection, row := range map[string]bson.M{"videos": {"videoId": int64(41), "videoUuid": "0194a1b0-7c42-7000-8c30-000000000041", "status": "published", "visibility": "public", "pendingReview": false, "title": "recovered"}, "removed-videos": {"videoId": int64(42), "videoUuid": "0194a1b0-7c42-7000-8c30-000000000042"}} {
		if _, err := db.Collection(collection).InsertOne(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	cfg := map[string]string{"DATA_DIR": t.TempDir(), "DATABASE_NAME": db.Name(), "DATABASE_URI": os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), "MEDIA_FIXTURE_ENDPOINT": url,
		"VIDEO_INDEX_REPAIR_POLL": "40ms", "VIDEO_INDEX_REPAIR_HOLD": "100ms", "VIDEO_INDEX_REPAIR_LEASE": "4s", "VIDEO_INDEX_REPAIR_ATTEMPT_TIMEOUT": "2s", "VIDEO_INDEX_REPAIR_INVENTORY_INTERVAL": "80ms"}
	plan, err := assemble.Build(ctx, videoindexworker.Catalog(), func(_ context.Context, keys []string) (map[string]string, error) {
		v := map[string]string{}
		for _, k := range keys {
			if s, ok := cfg[k]; ok {
				v[k] = s
			}
		}
		return v, nil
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
	defer func() {
		drain, done := context.WithTimeout(context.Background(), 8*time.Second)
		defer done()
		if err := app.Stop(drain); err != nil {
			t.Error(err)
		}
	}()
	deadline := time.Now().Add(22 * time.Second)
	for time.Now().Before(deadline) {
		p.mu.Lock()
		ok := p.updates[41].Title == `"recovered"` && p.removed[42]
		p.mu.Unlock()
		if ok {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("worker did not restore live and removed projections")
}
