package httpapi_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
)

func TestAvatarImagesContract(t *testing.T) {
	var id string
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer images-test" {
			t.Error("wrong provider request")
		}
		if err := r.ParseMultipartForm(2048); err != nil {
			t.Error(err)
			return
		}
		id = r.FormValue("id")
		exp, err := time.Parse(time.RFC3339, r.FormValue("expiry"))
		if err != nil || time.Until(exp) < 657*time.Second || time.Until(exp) > 661*time.Second {
			t.Error("wrong expiry")
		}
		fmt.Fprint(w, `{"success":true,"result":{"uploadURL":"https://upload.example.test/once"}}`)
	}))
	defer provider.Close()
	ctx := t.Context()
	server := fixtures.StartZeroConfig(t, "dev", map[string]string{
		"IMAGE_UPLOAD_ENDPOINT":     provider.URL,
		"IMAGE_UPLOAD_BEARER_TOKEN": "images-test",
	})
	store := server.DataStore(t)
	if err := store.Collection("user-auths").InsertOne(ctx, datastore.Document{
		"uid":            int64(7),
		"UUID":           "viewer",
		"token":          "signed-in",
		"email":          "viewer@invalid.test",
		"emailLowerCase": "viewer@invalid.test",
	}); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("signed-in"))
	now := time.Now().UnixMilli()
	if err := store.Collection("user_sessions").InsertOne(ctx, datastore.Document{
		"sessionId":  "sess-avatar-test",
		"accountId":  "viewer",
		"uid":        int64(7),
		"tokenHash":  hex.EncodeToString(sum[:]),
		"createdAt":  now,
		"lastSeenAt": now,
		"expiresAt":  now + int64(time.Hour/time.Millisecond),
	}); err != nil {
		t.Fatal(err)
	}
	for _, valid := range []bool{false, true} {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/api/v1/avatars/upload-sessions", nil)
		if err != nil {
			t.Fatal(err)
		}
		if valid {
			req.Header.Set("Authorization", "Bearer signed-in")
		}
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		if err := json.Unmarshal(data, &body); err != nil {
			t.Fatal(res.StatusCode, string(data))
		}
		if valid {
			if res.StatusCode != http.StatusCreated {
				t.Fatal(res.StatusCode, string(data))
			}
			d, _ := body["data"].(map[string]any)
			if matched, _ := regexp.MatchString("^avatar-7-[a-zA-Z0-9]{32}-[0-9]+$", id); !matched || d["assetKey"] != id || d["uploadUrl"] != "https://upload.example.test/once" {
				t.Fatal(body)
			}
		} else if res.StatusCode != http.StatusUnauthorized || id != "" {
			t.Fatal(res.StatusCode, string(data))
		}
	}
}
