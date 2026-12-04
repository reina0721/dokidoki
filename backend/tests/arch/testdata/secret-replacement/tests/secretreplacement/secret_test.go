package secretreplacement_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestExternalVaultOverTheOriginalConsoleRoute(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	const route = "/secret/getStgEnvBackEndSecret"
	if _, err := db.Collection("rbac-roles").InsertOne(ctx, bson.M{"roleName": "reader", "apiPathPermissions": bson.A{route}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("user-auths").InsertOne(ctx, bson.M{"_id": "fixture", "UUID": "reader", "uid": int64(44), "token": "fixture-token", "roles": bson.A{"reader"}}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ mode, want string }{
		{"present", `{"success":true,"message":"获取预生产环境后端环境变量机密成功","result":{"envs":{"served":"by external vault"}}}`},
		{"absent", `{"success":false,"message":"获取预生产环境后端环境变量机密时出错，解析 JSON 失败","result":{}}`},
		{"invalid", `{"success":false,"message":"获取预生产环境后端环境变量机密时出错，解析 JSON 失败","result":{}}`},
		{"down", `{"success":false,"message":"获取预生产环境后端环境变量机密时出错，获取数据失败","result":{}}`},
		{"unbound", `{"success":false,"message":"获取预生产环境后端环境变量机密失败，环境变量中未提供机密名","result":{}}`},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			var calls int
			vault := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				var data struct{ Selector string }
				if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer private-token" || json.NewDecoder(r.Body).Decode(&data) != nil || data.Selector != "selected" {
					t.Error("incorrect vault protocol request")
					w.WriteHeader(403)
					return
				}
				switch tc.mode {
				case "down":
					http.Error(w, "private-fixture-diagnostic", 503)
				case "absent":
					w.WriteHeader(404)
				case "invalid":
					io.WriteString(w, `{"text":"[]"}`)
				default:
					json.NewEncoder(w).Encode(map[string]string{"text": `{"served":"by external vault"}`})
				}
			}))
			defer vault.Close()
			mapping := `{"console.staging-backend":"selected","other":"second"}`
			if tc.mode == "unbound" {
				mapping = `{"other":"second"}`
			}
			site := fixtures.StartWithConfig(t, "dev", db, map[string]string{"VAULT_READ_ENDPOINT": vault.URL, "VAULT_READ_TOKEN": "private-token", "SECRET_RESOURCE_BINDINGS": mapping, "AWS_SECRET_NAME": "old-ignored", "AWS_STAGING_BACKEND_SECRET_ID": "conflicting-unused", "DEPENDENCY_AWSSECRETS_POLICY": "unused-invalid"})
			req, err := http.NewRequestWithContext(t.Context(), "GET", site.URL+route, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Cookie", "uuid=reader; token=fixture-token")
			res, err := site.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if (tc.mode == "unbound" && calls != 0) || (tc.mode != "unbound" && calls != 1) {
				t.Fatal("unexpected vault reads", calls)
			}
			body, err := io.ReadAll(res.Body)
			if err != nil || res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/json; charset=utf-8" || len(res.Header.Values("Set-Cookie")) != 0 || string(body) != tc.want+"\n" {
				t.Fatalf("unexpected public response: %d %s", res.StatusCode, body)
			}
		})
	}
}
