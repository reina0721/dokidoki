package compat_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestServerfullAdmissionProtectsVerifiedIssuers(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	var issued atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		issued.Add(1)
		switch r.URL.Path {
		case "/stream":
			w.Header().Set("Location", "https://upload.example/session")
			w.WriteHeader(http.StatusCreated)
		case "/image":
			fmt.Fprint(w, `{"success":true,"result":{"uploadURL":"https://upload.example/image"}}`)
		default:
			t.Error("unexpected signing provider")
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(upstream.Close)
	if _, err := db.Collection("rbac-roles").InsertOne(ctx, bson.M{"roleName": "upload", "apiPathPermissions": bson.A{"/video/tus", "/rbac/createRbacRole", "/secret/getStgEnvBackEndSecret"}}); err != nil {
		t.Fatal(err)
	}
	for i := range 4 {
		subject := fmt.Sprintf("issuer-%d", i)
		if _, err := db.Collection("user-auths").InsertOne(ctx, bson.M{"UUID": subject, "uid": int64(i + 20), "email": subject + "@example.invalid", "emailLowerCase": subject + "@example.invalid", "token": subject + "-proof", "roles": bson.A{"upload"}}); err != nil {
			t.Fatal(err)
		}
	}
	site := fixtures.StartWithConfig(t, "dev", db, map[string]string{
		"ADMISSION_SIGNING_POLICY":  `{"mode":"enforce","ratePerSecond":0.001,"burst":1}`,
		"ADMISSION_TRUSTED_PROXIES": "127.0.0.1/32", "ADMISSION_ALLOWED_ORIGINS": "https://console.example", "ADMISSION_ENFORCE_ORIGIN": "signing,guarded,secrets",
		"CF_STREAM_TUS_ENDPOINT_URL": upstream.URL + "/stream", "CF_STREAM_TOKEN": "fixture", "CF_IMAGES_ENDPOINT_URL": upstream.URL + "/image", "CF_IMAGES_TOKEN": "fixture",
		"AWS_SECRET_REGION": "us-east-1", "AWS_SECRET_ACCESS_KEY": "fixture", "AWS_SECRET_ACCESS_SECRET": "fixture",
	})
	for i, tc := range []struct {
		path, method string
		failure      int
	}{
		{"/user/avatar/preUpload", "GET", 200}, {"/video/cover/preUpload", "GET", 204}, {"/feed/getFeedGroupCoverUploadSignedUrl", "GET", 204}, {"/video/tus", "POST", 500},
	} {
		t.Run(tc.path, func(t *testing.T) {
			subject := fmt.Sprintf("issuer-%d", i)
			validToken := subject + "-proof"
			do := func(token, origin, peer string) (int, []byte) {
				t.Helper()
				r, err := http.NewRequestWithContext(ctx, tc.method, site.URL+tc.path, nil)
				if err != nil {
					t.Fatal(err)
				}
				r.AddCookie(&http.Cookie{Name: "uid", Value: strconv.Itoa(i + 20)})
				fixtures.SetSession(r, subject, token)
				if origin != "" {
					r.Header.Set("Origin", origin)
				}
				r.Header.Set("X-Forwarded-For", peer)
				r.Header.Set("Upload-Length", "123")
				resp, err := site.Client().Do(r)
				if err != nil {
					t.Fatal("TLS issuance request failed")
				}
				defer resp.Body.Close()
				body, err := io.ReadAll(resp.Body)
				if err != nil {
					t.Fatal(err)
				}
				return resp.StatusCode, body
			}
			peer := fmt.Sprintf("192.0.2.%d", i+10)
			before := issued.Load()
			status, body := do("invalid", "https://foreign.example", peer)
			if tc.method == "POST" {
				if status != 500 || string(body) != "Internal Server Error" {
					t.Fatal("changed guarded session refusal")
				}
			} else if status != 200 || !bytes.Contains(body, []byte(`"success":false`)) {
				t.Fatal("changed unverified session refusal")
			}
			if status, _ = do(validToken, "https://foreign.example", peer); status != tc.failure || issued.Load() != before {
				t.Fatal("foreign origin reached the signing provider")
			}
			origin := "https://console.example"
			if i%2 == 0 {
				origin = ""
			} // Existing SSR clients omit Origin.
			status, body = do(validToken, origin, peer)
			if status != 200 || issued.Load() != before+1 {
				t.Fatalf("verified issuer did not run after admissions: status %d", status)
			}
			if tc.method == "POST" {
				if string(body) != "true" {
					t.Fatal("changed TUS reply")
				}
			} else {
				var reply struct{ Success bool }
				if err := json.Unmarshal(body, &reply); err != nil || !reply.Success {
					t.Fatal("changed signing reply")
				}
			}
			// A different source still hits the already verified subject's quota.
			status, _ = do(validToken, origin, fmt.Sprintf("198.51.100.%d", i+10))
			if status != tc.failure || issued.Load() != before+1 {
				t.Fatal("subject quota did not prevent duplicate upstream issuance")
			}
		})
	}
	t.Run("guarded writes and protected reads", func(t *testing.T) {
		call := func(method, path, origin, body string) (bool, string) {
			t.Helper()
			r, err := http.NewRequestWithContext(ctx, method, site.URL+path, bytes.NewBufferString(body))
			if err != nil {
				t.Fatal(err)
			}
			fixtures.SetSession(r, "issuer-0", "issuer-0-proof")
			r.Header.Set("Content-Type", "application/json")
			if origin != "" {
				r.Header.Set("Origin", origin)
			}
			res, err := site.Client().Do(r)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			var reply struct {
				Success bool
				Message string
			}
			if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&reply) != nil {
				t.Fatal("changed policy response contract")
			}
			return reply.Success, reply.Message
		}
		for _, item := range []struct {
			origin  string
			allowed bool
			rows    int64
		}{{"https://foreign.example", false, 0}, {"", true, 1}} {
			ok, _ := call("POST", "/rbac/createRbacRole", item.origin, `{"roleName":"origin-proof"}`)
			n, err := db.Collection("rbac-roles").CountDocuments(ctx, bson.M{"roleName": "origin-proof"})
			if err != nil || ok != item.allowed || n != item.rows {
				t.Fatal("origin decision did not match actual role mutation")
			}
		}
		if ok, _ := call("POST", "/video/tag/get", "https://foreign.example", `{"tagId":[7]}`); !ok {
			t.Fatal("POST read was treated as a cookie write")
		}
		if ok, msg := call("GET", "/secret/getStgEnvBackEndSecret", "https://foreign.example", ""); ok || msg != "获取预生产环境后端环境变量机密失败，用户 Token 校验未通过" {
			t.Fatal("foreign origin reached the secret reader")
		}
		if ok, msg := call("GET", "/secret/getStgEnvBackEndSecret", "", ""); ok || msg != "获取预生产环境后端环境变量机密失败，环境变量中未提供机密名" {
			t.Fatal("SSR did not preserve the authorized reader's original result")
		}
	})
}
