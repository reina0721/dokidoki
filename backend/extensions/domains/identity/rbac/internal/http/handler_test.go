package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
)

type fakeRoutes map[string]http.Handler

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r.Handle; return nil }

type fakeGuard struct {
	principal   access.Principal
	bearerPerms []string
}

func (g *fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.principal) }
}

func (g *fakeGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.principal) }
}

func (g *fakeGuard) RequireBearerOnly(perm string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	g.bearerPerms = append(g.bearerPerms, perm)
	return func(w http.ResponseWriter, r *http.Request) {
		if g.principal.AuthMethod != access.AuthBearer {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r, g.principal)
	}
}

type stubResponder struct{}

func (stubResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}
func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}
func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Language", spec.Locale)
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message}})
}
func (stubResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type fakeRepo struct {
	deletePermErr error
	userErr       error
}

func (f fakeRepo) CreatePermission(_ context.Context, r api.PermissionRecord) (api.PermissionRecord, error) {
	return r, nil
}
func (f fakeRepo) DeletePermission(context.Context, string) error { return f.deletePermErr }
func (f fakeRepo) ListPermissions(context.Context, api.SearchQuery) ([]api.PermissionRecord, int64, error) {
	return []api.PermissionRecord{}, 0, nil
}
func (f fakeRepo) CreateRole(_ context.Context, r api.RoleRecord) (api.RoleRecord, error) {
	return r, nil
}
func (f fakeRepo) DeleteRole(context.Context, string) error { return nil }
func (f fakeRepo) ListRoles(context.Context, api.SearchQuery) ([]api.RoleRecord, int64, error) {
	return []api.RoleRecord{}, 0, nil
}
func (f fakeRepo) SetRolePermissions(_ context.Context, roleID, _ string, codes []string, _ int64) (api.RoleRecord, error) {
	return api.RoleRecord{RoleID: roleID, Name: "editor", Permissions: codes}, nil
}
func (f fakeRepo) GetUserRoles(_ context.Context, uid int64) (api.UserRolesRecord, error) {
	if f.userErr != nil {
		return api.UserRolesRecord{}, f.userErr
	}
	return api.UserRolesRecord{
		AccountID: "0194a1b2-0000-7000-8000-000000000007",
		UID:       uid,
		Email:     "a@example.test",
		RoleNames: []string{"moderator", "reviewer"},
		Roles: []api.RoleRecord{
			{RoleID: "r1", Name: "moderator", Permissions: []string{"admin.videos.moderate", "admin.users.read"}},
			{RoleID: "r2", Name: "reviewer", Permissions: []string{"admin.users.read", "admin.moderation.cases.review"}},
		},
	}, nil
}
func (f fakeRepo) SetUserRoles(context.Context, int64, []string, int64) error { return f.userErr }

func TestRBACModernHTTPContractsAndI18n(t *testing.T) {
	routes := fakeRoutes{}
	guard := &fakeGuard{principal: access.Principal{AccountID: "admin-1", UID: 1, AuthMethod: access.AuthBearer}}
	h := New(fakeRepo{deletePermErr: api.ErrRBACAssigned}, guard, stubResponder{}, nil, nil)
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 12 {
		t.Fatalf("expected 12 modern RBAC routes, got %d", len(routes))
	}
	if len(guard.bearerPerms) != 7 {
		t.Fatalf("expected all 7 RBAC mutation routes guarded by RequireBearerOnly, got %d (%v)", len(guard.bearerPerms), guard.bearerPerms)
	}

	// Non-Bearer (cookie-only) requests on RBAC mutation endpoints must be rejected with 401!
	guard.principal.AuthMethod = access.AuthCookie
	for _, tc := range []struct {
		key, method, path, body string
	}{
		{"POST /api/v1/admin/rbac/permissions", http.MethodPost, "/api/v1/admin/rbac/permissions", `{"code":"admin.x.y"}`},
		{"DELETE /api/v1/admin/rbac/permissions/{permissionId}", http.MethodDelete, "/api/v1/admin/rbac/permissions/p1", ""},
		{"POST /api/v1/admin/rbac/roles", http.MethodPost, "/api/v1/admin/rbac/roles", `{"name":"ops"}`},
		{"DELETE /api/v1/admin/rbac/roles/{roleId}", http.MethodDelete, "/api/v1/admin/rbac/roles/r1", ""},
		{"PUT /api/v1/admin/rbac/roles/{roleId}/permissions", http.MethodPut, "/api/v1/admin/rbac/roles/r1/permissions", `{"permissions":[]}`},
		{"PUT /api/v1/admin/users/{uid}/roles", http.MethodPut, "/api/v1/admin/users/7/roles", `{"roles":["user"]}`},
	} {
		recCookie := httptest.NewRecorder()
		routes[tc.key].ServeHTTP(recCookie, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
		if recCookie.Code != http.StatusUnauthorized {
			t.Fatalf("%s with non-Bearer auth = %d, want 401", tc.key, recCookie.Code)
		}
	}
	guard.principal.AuthMethod = access.AuthBearer

	// 0. Self effective permissions -> 200 OK with sorted deduplicated permissions and no-store
	recSelf := httptest.NewRecorder()
	routes["GET /api/v1/me/permissions"].ServeHTTP(recSelf, httptest.NewRequest(http.MethodGet, "/api/v1/me/permissions", nil))
	if recSelf.Code != http.StatusOK || recSelf.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected my permissions: %d cc=%q body=%s", recSelf.Code, recSelf.Header().Get("Cache-Control"), recSelf.Body.String())
	}
	wantPerms := `["admin.moderation.cases.review","admin.users.read","admin.videos.moderate"]`
	if !strings.Contains(recSelf.Body.String(), wantPerms) {
		t.Fatalf("expected sorted deduplicated permissions %s, got %s", wantPerms, recSelf.Body.String())
	}

	// 1. Empty permission list returns 200 OK with empty array (no legacy error!)
	rec := httptest.NewRecorder()
	routes["GET /api/v1/admin/rbac/permissions"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/rbac/permissions?page=1&pageSize=20", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"data":[]`) {
		t.Fatalf("unexpected empty list: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Create logical permission code -> 201 Created
	rec = httptest.NewRecorder()
	routes["POST /api/v1/admin/rbac/permissions"].ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/rbac/permissions", strings.NewReader(`{"code":"admin.secrets.read","category":"secrets"}`)))
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"admin.secrets.read"`) {
		t.Fatalf("unexpected create permission: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Delete assigned permission by path param (no body!) -> 409 localized in zh-Hans
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/rbac/permissions/0194a1b2-0000-7000-8000-000000000001", nil)
	req.SetPathValue("permissionId", "0194a1b2-0000-7000-8000-000000000001")
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/admin/rbac/permissions/{permissionId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || rec.Header().Get("Content-Language") != "zh-Hans" || !strings.Contains(rec.Body.String(), `"rbac.permission_assigned"`) {
		t.Fatalf("unexpected delete assigned: %d lang=%q body=%s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}

	// 4. Get user roles -> 200 OK
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/users/7/roles", nil)
	req.SetPathValue("uid", "7")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/admin/users/{uid}/roles"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"uid":7`) {
		t.Fatalf("unexpected user roles: %d %s", rec.Code, rec.Body.String())
	}
}

type stubGovernance struct {
	roleViolation string
	protected     map[string]bool
}

func (g stubGovernance) CheckTargetAction(context.Context, string, int64, string) (string, error) {
	return "", nil
}

func (g stubGovernance) CheckRoleAssignment(context.Context, string, int64, []string) (string, error) {
	return g.roleViolation, nil
}

func (g stubGovernance) IsProtectedRole(name string) bool {
	return g.protected[name]
}

type roleRepoWithLookup struct {
	fakeRepo
	role api.RoleRecord
}

func (r roleRepoWithLookup) GetRole(context.Context, string) (api.RoleRecord, error) {
	return r.role, nil
}

func TestRBACGovernanceGuardrails(t *testing.T) {
	routes := fakeRoutes{}
	h := New(
		roleRepoWithLookup{role: api.RoleRecord{RoleID: "r-super", Name: "super_admin"}},
		&fakeGuard{principal: access.Principal{AccountID: "admin-1", UID: 1, AuthMethod: access.AuthBearer}},
		stubResponder{},
		nil,
		nil,
	)
	h.Governance = stubGovernance{
		roleViolation: "self_action_forbidden",
		protected:     map[string]bool{"super_admin": true},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	reqDel := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/rbac/roles/r-super", nil)
	reqDel.SetPathValue("roleId", "r-super")
	recDel := httptest.NewRecorder()
	routes["DELETE /api/v1/admin/rbac/roles/{roleId}"].ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusConflict || !strings.Contains(recDel.Body.String(), `"rbac.system_role_protected"`) {
		t.Fatalf("expected 409 rbac.system_role_protected, got %d %s", recDel.Code, recDel.Body.String())
	}

	reqSet := httptest.NewRequest(http.MethodPut, "/api/v1/admin/users/1/roles", strings.NewReader(`{"roles":["user"]}`))
	reqSet.SetPathValue("uid", "1")
	recSet := httptest.NewRecorder()
	routes["PUT /api/v1/admin/users/{uid}/roles"].ServeHTTP(recSet, reqSet)
	if recSet.Code != http.StatusConflict || !strings.Contains(recSet.Body.String(), `"rbac.self_role_revoke_forbidden"`) {
		t.Fatalf("expected 409 rbac.self_role_revoke_forbidden, got %d %s", recSet.Code, recSet.Body.String())
	}
}
