package mediareplacement_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func seedMediaSession(t *testing.T, ctx context.Context, db *mongo.Database) {
	t.Helper()
	sessionHash := sha256.Sum256([]byte("local"))
	now := time.Now().UTC()
	for collection, doc := range map[string]bson.M{
		"rbac-roles":    {"roleName": "media", "roleUuid": "0194a1b0-7c42-7000-8d00-000000000001", "apiPathPermissions": bson.A{"admin.videos.moderate"}},
		"user-auths":    {"uid": int64(17), "UUID": "actor", "email": "actor@invalid.test", "emailLowerCase": "actor@invalid.test", "roles": bson.A{"media"}},
		"user-infos":    {"uid": int64(17), "UUID": "actor", "username": "actor"},
		"user_sessions": {"uid": int64(17), "sessionId": "media-session-id", "accountId": "actor", "tokenHash": hex.EncodeToString(sessionHash[:]), "createdAt": now.UnixMilli(), "lastSeenAt": now.UnixMilli(), "expiresAt": now.Add(time.Hour).UnixMilli(), "expiresAtDate": now.Add(time.Hour)},
	} {
		if _, err := db.Collection(collection).InsertOne(ctx, doc); err != nil {
			t.Fatal(err)
		}
	}
}

func assertMediaError(t *testing.T, body []byte, code string) {
	t.Helper()
	var reply struct {
		Error struct{ Code, Message, RequestID string }
		Data  json.RawMessage
	}
	if err := json.Unmarshal(body, &reply); err != nil || reply.Error.Code != code || reply.Error.Message == "" || reply.Error.RequestID == "" || reply.Data != nil {
		t.Fatalf("expected %s error, got %s (%v)", code, body, err)
	}
}

// This peer accepts a JSON grant request. Its wire format and filenames differ from Cloudflare's multipart interface.
func TestSiteReplacesImageGrantProviderAndCancels(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 90*time.Second)
	type request struct{ Kind, Planned string }
	var mu sync.Mutex
	var attempts []request
	var mode string
	entered, cancelled := make(chan struct{}), make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var message struct{ Name string }
		if r.Method != "POST" || r.URL.Path != "/grant-image" {
			t.Errorf("unexpected image protocol %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&message); err != nil {
			t.Error(err)
			return
		}
		kind := "avatar"
		if strings.HasPrefix(message.Name, "video-cover-") {
			kind = "video"
		} else if strings.HasPrefix(message.Name, "feed-group-cover-") {
			kind = "group"
		}
		q := request{kind, message.Name}
		mu.Lock()
		attempts = append(attempts, q)
		current := mode
		mu.Unlock()
		switch current {
		case "cancel":
			close(entered)
			select {
			case <-r.Context().Done():
				close(cancelled)
			case <-time.After(5 * time.Second):
				t.Error("client cancellation did not reach image service")
			}
		case "reject":
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			if current == "mismatch" {
				message.Name = "unrelated-name"
			}
			if err := json.NewEncoder(w).Encode(struct{ URL, Filename string }{"https://images.invalid/" + q.Kind, message.Name}); err != nil {
				t.Error(err)
			}
		}
	}))
	defer upstream.Close()
	seedMediaSession(t, ctx, db)
	site := fixtures.StartWithConfig(t, "dev", db, map[string]string{"IMAGE_FIXTURE_ENDPOINT": upstream.URL})
	call := func(ctx context.Context, route, token string) (*http.Response, error) {
		rq, err := http.NewRequestWithContext(ctx, "POST", site.URL+route, nil)
		if err != nil {
			return nil, err
		}
		fixtures.SetBearer(rq, token)
		return site.Client().Do(rq)
	}
	avatar := "/api/v1/avatars/upload-sessions"
	assertGrant := func(route, token string, status int, want string) {
		t.Helper()
		rs, err := call(ctx, route, token)
		if err != nil {
			t.Fatal(err)
		}
		defer rs.Body.Close()
		b, err := io.ReadAll(rs.Body)
		if err != nil || rs.StatusCode != status || rs.Header.Get("Content-Type") != "application/json; charset=utf-8" || rs.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: status=%d headers=%v bytes=%q: %v", route, rs.StatusCode, rs.Header, b, err)
		}
		if status != http.StatusCreated {
			assertMediaError(t, b, want)
			return
		}
		var reply map[string]map[string]string
		if err := json.Unmarshal(b, &reply); err != nil || len(reply) != 1 {
			t.Fatalf("invalid grant %s: %v", b, err)
		}
		mu.Lock()
		planned := attempts[len(attempts)-1].Planned
		mu.Unlock()
		expected := map[string]string{"uploadUrl": "https://images.invalid/" + want, "assetKey": planned}
		if route != avatar {
			expires := reply["data"]["expiresAt"]
			if expiry, err := time.Parse(time.RFC3339, expires); err != nil || !expiry.After(time.Now()) {
				t.Fatalf("invalid expiry %q: %v", expires, err)
			}
			expected["expiresAt"] = expires
		}
		if !maps.Equal(reply["data"], expected) {
			t.Fatalf("grant mismatch: %s, expected %v", b, expected)
		}
	}
	assertGrant(avatar, "expired", 401, "auth.unauthenticated")
	assertGrant(avatar, "local", 201, "avatar")
	assertGrant("/api/v1/videos/cover-upload-sessions", "local", 201, "video")
	assertGrant("/api/v1/feed-groups/cover-upload-sessions", "local", 201, "group")
	for _, next := range []string{"reject", "mismatch"} {
		mu.Lock()
		mode = next
		mu.Unlock()
		assertGrant(avatar, "local", 503, "avatars.signing_failed")
	}
	mu.Lock()
	mode = "cancel"
	mu.Unlock()
	reqCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	returned := make(chan error, 1)
	go func() {
		rs, err := call(reqCtx, avatar, "local")
		if rs != nil {
			rs.Body.Close()
		}
		returned <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("image grant never reached the peer")
	}
	cancel()
	select {
	case err := <-returned:
		if !errors.Is(err, context.Canceled) {
			t.Fatal("caller cancellation", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("caller remained blocked")
	}
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("image peer remained blocked")
	}
	mu.Lock()
	defer mu.Unlock()
	prefixes := []string{"avatar-17", "video-cover-17", "feed-group-cover-actor", "avatar-17", "avatar-17", "avatar-17"}
	if len(attempts) != len(prefixes) {
		t.Fatal("attempts", attempts)
	}
	seen := map[string]bool{}
	for n, req := range attempts {
		if seen[req.Planned] || !regexp.MustCompile("^"+prefixes[n]+"-[0-9a-f]{32}-[0-9]{13}$").MatchString(req.Planned) {
			t.Fatalf("unexpected or reused object %q", req.Planned)
		}
		seen[req.Planned] = true
	}
}
