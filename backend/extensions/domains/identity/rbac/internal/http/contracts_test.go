package endpoint

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"encoding/hex"
	chi "github.com/go-chi/chi/v5"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/guardtest"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/wiretest"
)

type rbacHTTPStore struct {
	query       api.RBACSearch
	path        api.RBACPath
	role        api.RBACRole
	user        userInput
	uid         int64
	deleted     string
	permissions []string
}

func (s *rbacHTTPStore) CreatePath(_ context.Context, in api.RBACPath) (api.RBACPath, error) {
	s.path = in
	return in, nil
}
func (s *rbacHTTPStore) CreateRole(_ context.Context, in api.RBACRole) (api.RBACRole, error) {
	s.role = in
	return in, nil
}
func (s *rbacHTTPStore) RemovePath(_ context.Context, path string) (api.Deletion, error) {
	s.deleted = path
	if path == "/assigned" {
		return api.DeletionUnconfirmed, api.ErrRBACAssigned
	}
	return api.DeletionUnconfirmed, nil
}
func (s *rbacHTTPStore) RemoveRole(_ context.Context, role string) (api.Deletion, error) {
	s.deleted = role
	return api.DeletionUnconfirmed, nil
}
func (s *rbacHTTPStore) ListPaths(_ context.Context, search api.RBACSearch) ([]api.RBACPath, int64, error) {
	s.query = search
	return []api.RBACPath{}, 7, nil
}
func (s *rbacHTTPStore) ListRoles(_ context.Context, search api.RBACSearch) ([]api.RBACRole, int64, error) {
	s.query = search
	return []api.RBACRole{}, 7, nil
}
func (s *rbacHTTPStore) SetPermissions(_ context.Context, role, actor string, paths []string, _ int64) (api.RBACRole, error) {
	s.permissions = paths
	return api.RBACRole{Name: role, Editor: actor, Permissions: paths}, nil
}
func (s *rbacHTTPStore) SetUserRoles(_ context.Context, in api.Subject, roles []string, _ int64) error {
	s.user = userInput{UUID: in.UUID, UID: in.UID, Roles: roles}
	return nil
}
func (s *rbacHTTPStore) UserRoles(_ context.Context, uid int64) (api.RBACUserRoles, error) {
	s.uid = uid
	return api.RBACUserRoles{UID: uid, Roles: []api.RBACRole{}}, nil
}

type rbacIdentity struct{}

func (rbacIdentity) AllowedPath(context.Context, api.Subject, string) (bool, error) {
	return true, nil
}
func (rbacIdentity) ValidSession(context.Context, api.Subject, string) (bool, error) {
	return true, nil
}

func TestRBACRoutesAndContracts(t *testing.T) {
	store := &rbacHTTPStore{}
	router := chi.NewRouter()
	install(t, router, store, rbacIdentity{})
	for _, tc := range []struct {
		method, path, body string
		ok                 bool
	}{
		{"POST", "createRbacApiPath", `{"apiPath":"/staff","apiPathColor":"#000000FF","creatorUuid":"forged"}`, true},
		{"DELETE", "deleteRbacApiPath", `{"apiPath":"/assigned"}`, false},
		{"GET", "getRbacApiPath?page=2&pageSize=999&apiPath=ST", "", true},
		{"POST", "createRbacRole", `{"roleName":"staff","apiPathPermissions":["/untrusted"]}`, true},
		{"DELETE", "deleteRbacRole", `{"roleName":"old"}`, true},
		{"GET", "getRbacRole?page=1&pageSize=2&roleType=viewer", "", true},
		{"POST", "updateApiPathPermissionsForRole", `{"roleName":"staff","apiPathPermissions":["/b","/a","/b"]}`, true},
		{"POST", "adminUpdateUserRole", `{"uuid":"target","uid":22,"newRoles":["staff","staff"]}`, true},
		{"GET", "adminGetUserRolesByUid?uid=22", "", true},
	} {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/rbac/"+tc.path, strings.NewReader(tc.body))
			missing := httptest.NewRecorder()
			router.ServeHTTP(missing, req.Clone(context.Background()))
			if missing.Code != http.StatusInternalServerError {
				t.Fatalf("missing identity status %d", missing.Code)
			}
			req.AddCookie(&http.Cookie{Name: "uuid", Value: "operator"})
			req.AddCookie(&http.Cookie{Name: "token", Value: "test-token"})
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			var actual map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &actual); err != nil {
				t.Fatal(err)
			}
			if w.Code != 200 || actual["success"] != tc.ok {
				t.Fatalf("got %d %v", w.Code, actual)
			}
			switch strings.Split(tc.path, "?")[0] {
			case "createRbacApiPath":
				if store.path.Creator != "operator" || store.path.Editor != "operator" || len(store.path.UUID) != 36 || actual["result"].(map[string]any)["isAssignedOnce"] != false {
					t.Fatalf("path: %+v / %v", store.path, actual)
				}
			case "deleteRbacApiPath":
				if actual["isAssigned"] != true || store.deleted != "/assigned" {
					t.Fatal(actual)
				}
			case "getRbacApiPath":
				if store.query.Page != 2 || store.query.PageSize != 100 || store.query.Path.Path != "ST" || actual["count"] != float64(7) {
					t.Fatal(store.query, actual)
				}
			case "createRbacRole":
				if store.role.Creator != "operator" || store.role.Permissions == nil || len(store.role.Permissions) != 0 {
					t.Fatal(store.role)
				}
			case "deleteRbacRole":
				if store.deleted != "old" {
					t.Fatal(store.deleted)
				}
			case "getRbacRole":
				if store.query.PageSize != 2 || store.query.Role.Type == nil || *store.query.Role.Type != "viewer" {
					t.Fatal(store.query)
				}
			case "updateApiPathPermissionsForRole":
				if !reflect.DeepEqual(store.permissions, []string{"/b", "/a"}) {
					t.Fatal(store.permissions)
				}
			case "adminUpdateUserRole":
				if store.user.UUID != "target" || !reflect.DeepEqual(store.user.Roles, []string{"staff"}) {
					t.Fatal(store.user)
				}
			case "adminGetUserRolesByUid":
				if store.uid != 22 {
					t.Fatal(store.uid)
				}
			}
		})
	}
}

func TestRBACRejectedMutationAndPaging(t *testing.T) {
	store := &rbacHTTPStore{}
	router := chi.NewRouter()
	install(t, router, store, rbacIdentity{})
	request := func(method, path, body string) (*httptest.ResponseRecorder, map[string]any) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/rbac/"+path, strings.NewReader(body))
		req.AddCookie(&http.Cookie{Name: "uuid", Value: "operator"})
		req.AddCookie(&http.Cookie{Name: "token", Value: "test-token"})
		router.ServeHTTP(w, req)
		var response map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &response)
		return w, response
	}
	for _, path := range []string{"getRbacRole", "getRbacApiPath?page=-1", "getRbacApiPath?page=9223372036854775807&pageSize=100"} {
		w, res := request("GET", path, "")
		if w.Code != 200 || res["success"] != false {
			t.Fatal(w.Code, res)
		}
	}
	w, _ := request("POST", "updateApiPathPermissionsForRole", `{"roleName":"staff"} {}`)
	if w.Code != 400 || store.permissions != nil {
		t.Fatal(w.Code, store.permissions)
	}
	for _, body := range []string{`{"roleName":"staff"}`, `{"roleName":"staff","apiPathPermissions":[]}`} {
		w, res := request("POST", "updateApiPathPermissionsForRole", body)
		if w.Code != 200 || res["success"] != true || store.permissions == nil || len(store.permissions) != 0 {
			t.Fatal(w.Code, res, store.permissions)
		}
	}
	w, res := request("POST", "createRbacApiPath", `{"apiPath":"/a","apiPathColor":"#abcdef"}`)
	if w.Code != 200 || res["success"] != false || store.path.UUID != "" {
		t.Fatal(w.Code, res, store.path)
	}
}

type routeSink struct{ chi.Router }

func (r routeSink) AddRoute(v transport.Route) error {
	r.Method(v.Method, v.Path, v.Handle)
	return nil
}
func testHandler(t *testing.T, repo Repository, auth guardtest.Identity) Handler {
	t.Helper()
	return New(repo, guardtest.Auth(t, auth), guardtest.Cookies(t), wiretest.JSON(t), testColors{})
}
func install(t *testing.T, r chi.Router, repo Repository, identity guardtest.Identity) {
	t.Helper()
	if err := testHandler(t, repo, identity).Register(routeSink{r}); err != nil {
		t.Fatal(err)
	}
}

type fixedWall struct{ at time.Time }

func (w fixedWall) Now() time.Time { return w.at }
func TestRBACCreatesUseVersionFourAndRejectShortEntropyBeforeWriting(t *testing.T) {
	s := new(rbacHTTPStore)
	h := testHandler(t, s, rbacIdentity{})
	h.Clock = fixedWall{time.UnixMilli(321)}
	h.Bytes = bytes.NewReader(make([]byte, 32))
	r := chi.NewRouter()
	if err := h.Register(routeSink{r}); err != nil {
		t.Fatal(err)
	}
	post := func(path, body string, want bool) {
		t.Helper()
		req := httptest.NewRequest("POST", "/rbac/"+path, strings.NewReader(body))
		req.AddCookie(&http.Cookie{Name: "uuid", Value: "operator"})
		req.AddCookie(&http.Cookie{Name: "token", Value: "session"})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var result struct{ Success bool }
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &result) != nil || result.Success != want {
			t.Fatal("creation result differs")
		}
	}
	post("createRbacRole", `{"roleName":"original"}`, true)
	post("createRbacApiPath", `{"apiPath":"/original"}`, true)
	post("createRbacRole", `{"roleName":"unexpected"}`, false)
	post("createRbacApiPath", `{"apiPath":"/unexpected"}`, false)
	const id = "00000000-0000-4000-8000-000000000000"
	if s.role.Name != "original" || s.path.Path != "/original" || s.path.UUID != id || s.role.UUID != id || s.role.Created != 321 || s.path.Edited != 321 {
		t.Fatal("persisted method, UUID, or timestamp differs")
	}
}

type testColors struct{}

func (testColors) ValidHexColor(v string) bool {
	if !strings.HasPrefix(v, "#") {
		return false
	}
	_, err := hex.DecodeString(v[1:])
	return err == nil
}
