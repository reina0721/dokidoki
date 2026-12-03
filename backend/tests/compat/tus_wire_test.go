package compat_test

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestContentTUSWireAndUpstream(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	const location = "https://upload.example/ticket"
	const metadata = "name ZXhhbXBsZQ=="
	var status atomic.Int32
	status.Store(http.StatusCreated)
	var omitLocation atomic.Bool
	calls := make(chan http.Header, 16)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/reserve" {
			t.Error("unexpected upstream method or path", r.Method, r.URL.Path)
		}
		calls <- r.Header.Clone()
		if !omitLocation.Load() {
			w.Header().Set("Location", location)
		}
		w.WriteHeader(int(status.Load()))
	}))
	t.Cleanup(upstream.Close)
	site := fixtures.StartWithConfig(t, "dev", db, map[string]string{
		"ADMISSION_ALLOWED_ORIGINS": contentOrigin, "ADMISSION_ENFORCE_ORIGIN": "signing",
		"CORS_ALLOWED_ORIGINS":       contentOrigin,
		"CF_STREAM_TUS_ENDPOINT_URL": upstream.URL + "/reserve", "CF_STREAM_TOKEN": "fixture",
	})
	insertContentRow(t, ctx, db, "user-auths", bson.M{"UUID": "uploader", "uid": int64(7), "token": "active", "roles": bson.A{"uploader"}})
	insertContentRow(t, ctx, db, "rbac-roles", bson.M{"roleName": "uploader", "apiPathPermissions": bson.A{"/video/tus"}})
	const authorized = "uid=7; token=active"
	const path = "/video/tus"
	const failure = "Internal Server Error"
	for _, tc := range []struct {
		name, cookie, origin, length, upstreamLength string
		status                                       int
		body                                         string
		missingLocation                              bool
		upstreamStatus                               int
	}{
		{"missing identity", "", "", "12bytes", "", 403, "用户 UID: NaN 在访问 /video/tus 的权限不足，或者用户不存在", false, 201},
		{"wrong path permission", "uid=8; token=active", contentOrigin, "12bytes", "", 403, "用户 UID: 8 在访问 /video/tus 的权限不足，或者用户不存在", false, 201},
		{"expired token", "uid=7; token=stale", contentOrigin, "12bytes", "", 500, failure, false, 201},
		{"rejected origin", authorized, "https://foreign.example", "12bytes", "", 500, failure, false, 201},
		{"decimal prefix without origin", authorized, "", "12bytes", "12", 200, "true", false, 201},
		{"invalid length with CORS", authorized, contentOrigin, "unknown", "NaN", 200, "true", false, 201},
		{"upstream failed", authorized, contentOrigin, "42", "42", 500, failure, false, 503},
		{"missing upstream location", authorized, contentOrigin, "42", "42", 500, failure, true, 201},
	} {
		t.Run(tc.name, func(t *testing.T) {
			omitLocation.Store(tc.missingLocation)
			status.Store(int32(tc.upstreamStatus))
			got := requestContent(t, site, "POST", path, "", tc.cookie, tc.origin, http.Header{"Upload-Length": {tc.length}, "Upload-Metadata": {metadata}})
			headers := http.Header{
				"Content-Type": {"text/plain; charset=utf-8"}, "Location": nil, "Set-Cookie": nil,
				"Access-Control-Allow-Origin": nil, "Access-Control-Allow-Credentials": nil,
				"Access-Control-Expose-Headers": nil, "Access-Control-Allow-Headers": nil,
			}
			if tc.status == 200 {
				headers.Set("Location", location)
				headers.Set("Access-Control-Expose-Headers", "Location")
				headers.Set("Access-Control-Allow-Headers", "*")
				if tc.origin == "" {
					headers.Set("Access-Control-Allow-Origin", "*")
				} else {
					headers.Set("Access-Control-Allow-Origin", tc.origin)
					headers.Set("Access-Control-Allow-Credentials", "true")
				}
			}
			assertContentWire(t, got, tc.status, tc.body, headers)
			select {
			case observed := <-calls:
				if tc.upstreamLength == "" || observed.Get("Upload-Length") != tc.upstreamLength || observed.Get("Upload-Metadata") != metadata || observed.Get("Tus-Resumable") != "1.0.0" || observed.Get("Authorization") != "Bearer fixture" {
					t.Fatal("unexpected upstream issuance or changed issuance headers")
				}
			default:
				if tc.upstreamLength != "" {
					t.Fatal("missing upstream issuance")
				}
			}
			if len(calls) != 0 {
				t.Fatal("duplicate upstream issuance")
			}
		})
	}
}
