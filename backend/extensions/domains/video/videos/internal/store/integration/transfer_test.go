package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/httpapi"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/guardtest"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/wiretest"
	"github.com/reina0721/dokidoki/backend/tests/compat/testsupport"

	"go.mongodb.org/mongo-driver/v2/bson"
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
	assertStream := func(status string, want int64) {
		t.Helper()
		filter := bson.M{"owner": "7", "purpose": "video-stream", "status": status, "declaredBytes": int64(123), "correlation": "unknown", "name": "", "expiresAt": bson.M{"$exists": false}}
		n, e := db.Collection("media-asset-reservations").CountDocuments(ctx, filter)
		if e != nil || n != want {
			t.Fatal("TUS inventory", status, n, want, e)
		}
	}
	assertStream("issued", 1)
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
	assertStream("issuing-unknown", 1)
}

type coverProviders struct {
	allowed        bool
	check, issue   error
	checks, issues int
}

func (p *coverProviders) ValidSession(context.Context, httpapi.TransferSubject, string) (bool, error) {
	p.checks++
	return p.allowed, p.check
}
func (p *coverProviders) VideoCover(context.Context, int64) (string, string, error) {
	p.issues++
	return "https://upload.example/cover", "cover", p.issue
}

type privateMediaError struct{}

func (privateMediaError) Error() string { panic("credential-bearing provider error") }

func TestCoverRequiresSuccessfulIdentityCheckAndClassifiesEachFailure(t *testing.T) {
	for _, tc := range []struct {
		name          string
		allowed       bool
		check, issue  error
		calls, status int
		success       bool
		outcome       transport.Result
	}{
		{"denied", false, nil, nil, 0, 200, false, transport.BusinessFailure},
		{"failed check", false, privateMediaError{}, nil, 0, 200, false, transport.DependencyFailure},
		{"positive verdict with check error", true, privateMediaError{}, nil, 0, 200, false, transport.DependencyFailure},
		{"positive verdict with canceled check", true, context.Canceled, nil, 0, 200, false, transport.Canceled},
		{"positive verdict with check timeout", true, context.DeadlineExceeded, nil, 0, 200, false, transport.TimedOut},
		{"failed signer", true, nil, privateMediaError{}, 1, 204, false, transport.DependencyFailure},
		{"canceled signer", true, nil, context.Canceled, 1, 204, false, transport.Canceled},
		{"issued", true, nil, nil, 1, 200, true, transport.Succeeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &coverProviders{allowed: tc.allowed, check: tc.check, issue: tc.issue}
			ctx := transport.BeginRequest(t.Context(), operation.Info{})
			req := httptest.NewRequestWithContext(ctx, "GET", "/video/cover/preUpload", nil)
			req.Header.Set("Cookie", "uid=7; token=fixture")
			w := httptest.NewRecorder()
			httpapi.CoverUpload(p, guardtest.Cookies(t), p, wiretest.JSON(t))(w, req)
			result, _ := transport.RequestResult(ctx)
			if p.checks != 1 || p.issues != tc.calls || w.Code != tc.status || result != tc.outcome {
				t.Fatalf("proof calls=%d, issues=%d, HTTP=%d, result=%d", p.checks, p.issues, w.Code, result)
			}
			if tc.status == 204 {
				if w.Body.Len() != 0 {
					t.Fatal("204 returned a body")
				}
				return
			}
			var reply struct {
				Success bool
				Message string
			}
			if json.Unmarshal(w.Body.Bytes(), &reply) != nil || reply.Success != tc.success || !tc.success && reply.Message != "获取视频封面图上传预签名 URL 失败，用户校验未通过" {
				t.Fatal("unexpected cover envelope")
			}
		})
	}
}
