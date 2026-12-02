package compat_test

import (
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// Verify the production router, cookie boundary and repositories against one replica set.
func TestBatchHTTPMongo(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	srv := fixtures.Start(t, "stg", db)
	const role = "editor"
	const create = "/rbac/createRbacApiPath"
	const list = "/rbac/getRbacApiPath"
	const secret = "/secret/getStgEnvBackEndSecret"
	_, err := db.Collection("user-auths").InsertOne(ctx, bson.M{"UUID": "account-test", "uid": int64(3), "token": "session-test", "roles": bson.A{role}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Collection("rbac-roles").InsertOne(ctx, bson.M{"roleName": role, "roleUuid": "role-test", "apiPathPermissions": bson.A{create, list, secret}})
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, token, payload string) (int, []byte) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, srv.URL+path, strings.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			fixtures.SetSession(req, "account-test", token)
		}
		if payload != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, data
	}
	if code, body := request("GET", "/readyz", "", ""); code != 200 || string(body) != `{"status":"ready"}` {
		t.Fatalf("readiness: %d %s", code, body)
	}
	if code, _ := request("GET", list+"?page=1", "", ""); code != 500 {
		t.Fatalf("no identity: %d", code)
	}
	cross, err := http.NewRequestWithContext(ctx, "GET", srv.URL+list+"?page=1", nil)
	if err != nil {
		t.Fatal(err)
	}
	cross.Header.Set("Origin", srv.URL)
	denied, err := srv.Client().Do(cross)
	if err != nil {
		t.Fatal(err)
	}
	denied.Body.Close()
	if denied.StatusCode != 500 || denied.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("cross-origin RBAC rejection: %d %v", denied.StatusCode, denied.Header)
	}
	if code, body := request("POST", create, "expired", `{"apiPath":"/sample"}`); code != 200 || !strings.Contains(string(body), `"success":false`) {
		t.Fatalf("invalid session: %d %s", code, body)
	}
	if code, body := request("POST", create, "session-test", `{"apiPath":"/sample","apiPathColor":"#66CCFFFF"}`); code != 200 || !strings.Contains(string(body), `"isAssignedOnce":false`) {
		t.Fatalf("create path: %d %s", code, body)
	}
	code, body := request("GET", list+"?page=1&apiPath=sample", "session-test", "")
	var result struct {
		Success bool
		Count   int
		Result  []struct {
			APIPath     string
			CreatorUUID string
		}
	}
	if err := json.Unmarshal(body, &result); err != nil || code != 200 || !result.Success || result.Count != 1 || len(result.Result) != 1 || result.Result[0].APIPath != "/sample" || result.Result[0].CreatorUUID != "account-test" {
		t.Fatalf("list: %d %s", code, body)
	}
	if code, _ := request("POST", "/rbac/createRbacRole", "session-test", `{"roleName":"other"}`); code != 403 {
		t.Fatalf("unassigned path: %d", code)
	}
	if code, body := request("GET", secret, "session-test", ""); code != 200 || !strings.Contains(string(body), `"result":{}`) {
		t.Fatalf("secret envelope: %d %s", code, body)
	}

	// Grant the remaining console operations using the stored shapes of an existing account.
	const ops = "operators"
	paths := bson.A{"/rbac/createRbacRole", "/rbac/deleteRbacRole", "/rbac/getRbacRole", "/rbac/updateApiPathPermissionsForRole",
		"/rbac/adminUpdateUserRole", "/rbac/adminGetUserRolesByUid", "/rbac/deleteRbacApiPath"}
	_, err = db.Collection("rbac-roles").InsertOne(ctx, bson.M{"roleUuid": "ops-test", "roleName": ops, "apiPathPermissions": paths})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Collection("user-auths").UpdateOne(ctx, bson.M{"uid": 3}, bson.M{"$set": bson.M{"roles": bson.A{role, ops}}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Collection("user-infos").InsertOne(ctx, bson.M{"UUID": "account-test", "username": "operator"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path, input, field string
		success                    bool
	}{
		{"POST", "createRbacRole", `{"roleName":"reviewer"}`, `"roleName":"reviewer"`, true},
		{"POST", "updateApiPathPermissionsForRole", `{"roleName":"reviewer","apiPathPermissions":["/sample"]}`, `"apiPathPermissions":["/sample"]`, true},
		{"GET", "getRbacRole?page=1&roleName=reviewer", "", `"apiPathList":[{`, true},
		{"POST", "adminUpdateUserRole", `{"uid":3,"newRoles":["editor","operators","reviewer"]}`, "", true},
		{"GET", "adminGetUserRolesByUid?uid=3", "", `"roleName":"reviewer"`, true},
		{"DELETE", "deleteRbacApiPath", `{"apiPath":"/sample"}`, `"isAssigned":true`, false},
		{"POST", "updateApiPathPermissionsForRole", `{"roleName":"reviewer","apiPathPermissions":[]}`, `"apiPathPermissions":[]`, true},
		{"DELETE", "deleteRbacApiPath", `{"apiPath":"/sample"}`, `"isAssigned":false`, true},
		{"DELETE", "deleteRbacRole", `{"roleName":"reviewer"}`, "", true},
		{"POST", "adminUpdateUserRole", `{"uid":3,"newRoles":["editor"]}`, "", true},
	} {
		code, body := request(tc.method, "/rbac/"+tc.path, "session-test", tc.input)
		var result struct{ Success *bool }
		if err := json.Unmarshal(body, &result); err != nil || code != 200 || result.Success == nil || *result.Success != tc.success || !strings.Contains(string(body), tc.field) {
			t.Fatalf("%s %s: %d %s", tc.method, tc.path, code, body)
		}
	}
	if code, _ := request("GET", "/rbac/getRbacRole?page=1", "session-test", ""); code != 403 {
		t.Fatalf("revoked role retained access: %d", code)
	}
}
