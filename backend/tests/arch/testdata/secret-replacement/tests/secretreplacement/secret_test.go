package secretreplacement_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestExternalVaultOverTheOriginalConsoleRoute(t *testing.T) {
	const resource = "console.staging-backend"
	const route = "/api/v1/admin/secrets/" + resource
	for _, tc := range []struct {
		mode   string
		status int
		code   string
	}{
		{"present", 200, ""}, {"absent", 404, "secrets.resource_not_found"}, {"invalid", 502, "secrets.invalid_payload"}, {"down", 503, "secrets.provider_unavailable"}, {"unbound", 404, "secrets.resource_not_found"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			site := fixtures.StartZeroConfig(t, "dev", map[string]string{"TEXT_VAULT_STATE": tc.mode, "AWS_SECRET_NAME": "old-ignored", "AWS_STAGING_BACKEND_SECRET_ID": "conflicting-unused", "DEPENDENCY_AWSSECRETS_POLICY": "unused-invalid"})
			store := site.DataStore(t)
			const account = "0194a1b0-7c42-7000-8a10-000000000044"
			const token = "fixture-token"
			now := time.Now().UTC()
			for col, doc := range map[string]datastore.Document{
				"rbac-roles":    {"roleUuid": "0194a1b0-7c42-7000-8e00-000000000044", "roleName": "reader", "apiPathPermissions": []string{"admin.secrets.read"}},
				"user-auths":    {"UUID": account, "uid": int64(44), "roles": []string{"reader"}},
				"user_sessions": {"sessionId": "0194a1b0-7c42-7000-8b20-000000000044", "accountId": account, "uid": int64(44), "tokenHash": fmt.Sprintf("%x", sha256.Sum256([]byte(token))), "createdAt": now.UnixMilli(), "lastSeenAt": now.UnixMilli(), "expiresAt": now.Add(time.Hour).UnixMilli(), "expiresAtDate": now.Add(time.Hour)},
			} {
				if err := store.Collection(col).InsertOne(t.Context(), doc); err != nil {
					t.Fatal(err)
				}
			}
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, site.URL+route, nil)
			if err != nil {
				t.Fatal(err)
			}
			fixtures.SetBearer(req, token)
			res, err := site.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			body, err := io.ReadAll(res.Body)
			var env struct {
				Data struct {
					Resource string
					Values   map[string]string
				}
				Error struct{ Code string }
			}
			if err != nil || res.StatusCode != tc.status || !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") || len(res.Header.Values("Set-Cookie")) != 0 || bytes.Contains(body, []byte("private-fixture-diagnostic")) || json.Unmarshal(body, &env) != nil || env.Error.Code != tc.code {
				t.Fatalf("unexpected public response: %d %s", res.StatusCode, body)
			}
			if tc.status == 200 {
				if env.Data.Resource != resource || len(env.Data.Values) != 1 || env.Data.Values["served"] != "by external vault" || res.Header.Get("Cache-Control") != "no-store" {
					t.Fatalf("wrong vault payload: %s", body)
				}
			} else if env.Data.Values != nil {
				t.Fatal("error response included vault contents")
			}
		})
	}
}
