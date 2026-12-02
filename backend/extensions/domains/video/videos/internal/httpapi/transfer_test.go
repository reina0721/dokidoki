package httpapi_test

import (
	"encoding/json"
	"fmt"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testsupport"
	"go.mongodb.org/mongo-driver/v2/bson"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestVideoTransfers(t *testing.T) {
	var bad atomic.Bool
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer service-token" {
			t.Error("provider credentials or method")
		}
		if bad.Load() {
			w.WriteHeader(503)
			return
		}
		switch r.URL.Path {
		case "/stream":
			if r.Header.Get("Upload-Length") != "123" || r.Header.Get("Upload-Metadata") != "name ZXhhbXBsZQ==" || r.Header.Get("Tus-Resumable") != "1.0.0" {
				t.Error(r.Header)
			}
			w.Header().Set("Location", "https://upload.example/stream")
			w.WriteHeader(201)
		case "/images":
			if err := r.ParseMultipartForm(1024); err != nil || !strings.HasPrefix(r.FormValue("id"), "video-cover-7-") {
				t.Error(err, r.FormValue("id"))
			}
			fmt.Fprint(w, `{"success":true,"result":{"uploadURL":"https://upload.example/image"}}`)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer upstream.Close()
	ctx, db := testsupport.VideoDatabase(t)
	if _, err := db.Collection("user-auths").InsertOne(ctx, bson.M{"uid": int64(7), "UUID": "viewer", "emailLowerCase": "viewer@invalid.test", "token": "signed-in", "roles": bson.A{"upload"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("rbac-roles").InsertOne(ctx, bson.M{"roleName": "upload", "apiPathPermissions": bson.A{"/video/tus"}}); err != nil {
		t.Fatal(err)
	}
	server := fixtures.StartWithConfig(t, "dev", db, map[string]string{"CF_STREAM_TUS_ENDPOINT_URL": upstream.URL + "/stream", "CF_STREAM_TOKEN": "service-token", "CF_IMAGES_ENDPOINT_URL": upstream.URL + "/images", "CF_IMAGES_TOKEN": "service-token"})
	run := func(method, path, uid, token string) *httptest.ResponseRecorder {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: "uid", Value: uid})
		req.AddCookie(&http.Cookie{Name: "token", Value: token})
		req.Header.Set("Upload-Length", "123bytes")
		req.Header.Set("Upload-Metadata", "name ZXhhbXBsZQ==")
		w := httptest.NewRecorder()
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		for key, values := range resp.Header {
			for _, v := range values {
				w.Header().Add(key, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		if _, err := io.Copy(w, resp.Body); err != nil {
			t.Fatal(err)
		}
		return w
	}
	w := run("POST", "/video/tus", "7", "signed-in")
	if w.Code != 200 || w.Body.String() != "true" || w.Header().Get("Location") != "https://upload.example/stream" || w.Header().Get("Access-Control-Expose-Headers") != "Location" {
		t.Fatal(w)
	}
	w = run("GET", "/video/cover/preUpload", "7", "signed-in")
	var reply struct {
		Success bool
		Result  struct{ FileName, SignedURL string }
	}
	if json.Unmarshal(w.Body.Bytes(), &reply) != nil || !reply.Success || !strings.HasPrefix(reply.Result.FileName, "video-cover-7-") || reply.Result.SignedURL != "https://upload.example/image" {
		t.Fatal(w)
	}
	if w = run("POST", "/video/tus", "8", "signed-in"); w.Code != 403 {
		t.Fatal(w)
	}
	if w = run("POST", "/video/tus", "7", "invalid"); w.Code != 500 || w.Body.String() != "Internal Server Error" {
		t.Fatal(w)
	}
	if w = run("GET", "/video/cover/preUpload", "7", "invalid"); w.Code != 200 || !strings.Contains(w.Body.String(), "用户校验未通过") || calls.Load() != 2 {
		t.Fatal(w, calls.Load())
	}
	bad.Store(true)
	if w = run("GET", "/video/cover/preUpload", "7", "signed-in"); w.Code != 204 || w.Body.Len() != 0 {
		t.Fatal(w)
	}
	if w = run("POST", "/video/tus", "7", "signed-in"); w.Code != 500 || w.Header().Get("Location") != "" {
		t.Fatal(w)
	}
}
