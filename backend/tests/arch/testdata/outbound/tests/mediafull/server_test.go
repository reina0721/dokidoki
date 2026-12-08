package mediafull_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestServerfullMediaRoutes(t *testing.T) {
	if os.Getenv("DOKIDOKI_TEST_MONGODB_URI") == "" {
		t.Fatal("missing test replica set")
	}
	c := serverfull.Catalog()
	selected, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	required := []struct{ consumer, capability, provider string }{
		{"domains.assets.avatars", "media.image-upload@1", "integrations.imageupload.sign"},
		{"domains.assets.covers", "media.image-upload@1", "integrations.imageupload.sign"},
		{"domains.assets.streams", "media.resumable-upload@2", "integrations.videoupload.create"},
		{"domains.avatars.http", "assets.avatar@1", "domains.assets.avatars"},
		{"domains.feedgroups.http", "assets.group-cover@1", "domains.assets.covers"},
		{"domains.videos.http", "assets.video-cover@1", "domains.assets.covers"},
		{"domains.videos.http", "assets.video-stream@2", "domains.assets.streams"},
		{"domains.videos.http", "video-search.candidates@1", "integrations.videosearch.index"},
		{"domains.videos.store", "video-search.projection@1", "integrations.videosearch.index"},
	}
	observed := map[string]map[string]string{}
	for _, edge := range required {
		provider := selected.Providers[edge.consumer][edge.capability]
		if provider != edge.provider {
			t.Fatalf("%s requires %s from %s, resolved %q", edge.consumer, edge.capability, edge.provider, provider)
		}
		if observed[edge.consumer] == nil {
			observed[edge.consumer] = map[string]string{}
		}
		observed[edge.consumer][edge.capability] = provider
		if observed[provider] == nil {
			observed[provider] = map[string]string{"outboundhttp.client@1": selected.Providers[provider]["outboundhttp.client@1"]}
		}
	}
	b, err := json.Marshal(observed)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println("media-bindings", string(b))
	ctx, db := mongotest.MongoDatabase(t, 90*time.Second)
	if _, err = db.Collection("user-auths").InsertOne(ctx, bson.M{"uid": int64(17), "UUID": "actor", "email": "actor@invalid.test", "emailLowerCase": "actor@invalid.test", "roles": bson.A{"user"}}); err != nil {
		t.Fatal(err)
	}
	sessionHash := sha256.Sum256([]byte("media-session"))
	now := time.Now().UTC()
	if _, err = db.Collection("user_sessions").InsertOne(ctx, bson.M{"uid": int64(17), "sessionId": "media-session-id", "accountId": "actor", "tokenHash": hex.EncodeToString(sessionHash[:]), "createdAt": now.UnixMilli(), "lastSeenAt": now.UnixMilli(), "expiresAt": now.Add(time.Hour).UnixMilli(), "expiresAtDate": now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var received []string
	var redirect atomic.Bool
	var redirected, rejectedRequests atomic.Int32
	otherOrigin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		rejectedRequests.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer otherOrigin.Close()
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if redirect.Load() && (r.URL.Path == "/images" || r.URL.Path == "/stream") {
			redirected.Add(1)
			http.Redirect(w, r, otherOrigin.URL, http.StatusTemporaryRedirect)
			return
		}
		switch r.URL.Path {
		case "/images":
			if err := r.ParseMultipartForm(4096); err != nil {
				t.Error(err)
				return
			}
			defer r.MultipartForm.RemoveAll()
			if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer synthetic" {
				t.Error("invalid images request")
			}
			name := r.FormValue("id")
			if len(name) < 47 {
				t.Error("missing generated image id")
				return
			}
			received = append(received, name[:len(name)-47])
			fmt.Fprint(w, `{"success":true,"result":{"uploadURL":"https://upload.example/signed"}}`)
		case "/stream":
			if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer synthetic" || r.Header.Get("Tus-Resumable") != "1.0.0" || r.ContentLength != 0 || r.Header.Get("Upload-Length") != "17" || r.Header.Get("Upload-Metadata") != "name ZmlsZQ==" {
				t.Error("invalid TUS request")
			}
			received = append(received, "stream")
			w.Header().Set("Location", "https://upload.example/tus")
			w.WriteHeader(201)
		case "/catalog/_search":
			if u, p, ok := r.BasicAuth(); !ok || u != "index" || p != "synthetic" || r.Method != "POST" {
				t.Error("invalid ES request")
			}
			received = append(received, "search")
			fmt.Fprint(w, `{"hits":{"hits":[]}}`)
		default:
			t.Error("unexpected upstream path", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer peer.Close()
	// Explicit topology leaves search unbound so the video adapter uses
	// its configured remote index instead of the zero-config embedded index.
	server := fixtures.StartWithConfig(t, "dev", db, map[string]string{
		"STORAGE_TOPOLOGY_JSON":        "{}",
		"OBJECT_STORAGE_LOCAL_ROOT":    t.TempDir(),
		"IMAGE_UPLOAD_ENDPOINT":        peer.URL + "/images",
		"IMAGE_UPLOAD_BEARER_TOKEN":    "synthetic",
		"VIDEO_UPLOAD_ENDPOINT":        peer.URL + "/stream",
		"VIDEO_UPLOAD_BEARER_TOKEN":    "synthetic",
		"VIDEO_SEARCH_ENDPOINTS":       peer.URL,
		"VIDEO_SEARCH_SHARED_USER":     "index",
		"VIDEO_SEARCH_SHARED_PASSWORD": "synthetic",
		"VIDEO_SEARCH_TARGET":          "catalog",
	})
	type route struct{ path, prefix string }
	routes := []route{
		{"/api/v1/avatars/upload-sessions", "avatar-17"},
		{"/api/v1/feed-groups/cover-upload-sessions", "feed-group-cover-actor"},
		{"/api/v1/videos/cover-upload-sessions", "video-cover-17"},
		{"/api/v1/videos/upload-sessions", "stream"},
		{"/api/v1/videos?query=matrix", "search"},
	}
	call := func(action route) (*http.Response, []byte) {
		t.Helper()
		method := http.MethodPost
		var body io.Reader
		if action.prefix == "search" {
			method = http.MethodGet
		}
		if action.prefix == "stream" {
			body = strings.NewReader(`{"fileSizeBytes":17,"metadata":"name ZmlsZQ=="}`)
		}
		req, err := http.NewRequestWithContext(ctx, method, server.URL+action.path, body)
		if err != nil {
			t.Fatal(err)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		fixtures.SetBearer(req, "media-session")
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res, data
	}
	for _, action := range routes {
		res, body := call(action)
		if action.prefix == "search" {
			var reply struct {
				Data []json.RawMessage
				Meta struct{ Page struct{ Total int64 } }
			}
			if res.StatusCode != http.StatusOK || json.Unmarshal(body, &reply) != nil || reply.Data == nil || len(reply.Data) != 0 || reply.Meta.Page.Total != 0 {
				t.Fatalf("empty keyword result: status=%d %s", res.StatusCode, body)
			}
			continue
		}
		var reply struct {
			Data struct{ AssetKey, UploadURL, ExpiresAt string }
		}
		if res.StatusCode != http.StatusCreated || json.Unmarshal(body, &reply) != nil || res.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s status=%d body=%s", action.path, res.StatusCode, body)
		}
		if action.prefix != "avatar-17" {
			expires, err := time.Parse(time.RFC3339, reply.Data.ExpiresAt)
			if err != nil || !expires.After(now) {
				t.Fatalf("%s expiry=%q", action.path, reply.Data.ExpiresAt)
			}
		}
		if action.prefix == "stream" {
			if reply.Data.UploadURL != "https://upload.example/tus" || res.Header.Get("Location") != reply.Data.UploadURL {
				t.Fatalf("TUS grant %s", body)
			}
			continue
		}
		if !strings.HasPrefix(reply.Data.AssetKey, action.prefix+"-") || reply.Data.UploadURL != "https://upload.example/signed" {
			t.Fatalf("%s grant=%s", action.path, body)
		}
	}
	// The browser may receive a cross-origin grant. Upstream redirects
	// must never carry the provider token to a second origin.
	redirect.Store(true)
	for _, tc := range []struct {
		action route
		code   string
	}{{routes[0], "avatars.signing_failed"}, {routes[3], "videos.upload_unavailable"}} {
		response, body := call(tc.action)
		var reply struct{ Error struct{ Code string } }
		if response.StatusCode != http.StatusServiceUnavailable || response.Header.Get("Location") != "" || json.Unmarshal(body, &reply) != nil || reply.Error.Code != tc.code {
			t.Fatalf("rejected redirect %s status=%d body=%s", tc.action.path, response.StatusCode, body)
		}
	}
	if redirected.Load() != 2 || rejectedRequests.Load() != 0 {
		t.Fatal("unexpected number of initial or redirected creations", redirected.Load(), rejectedRequests.Load())
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(received, []string{"avatar-17", "feed-group-cover-actor", "video-cover-17", "stream", "search"}) {
		t.Fatal("actual upstream calls", received)
	}
	fmt.Println("media-routes", strings.Join(received, ","))
}
