package endpoint

import (
	"context"
	"encoding/json"
	chi "github.com/go-chi/chi/v5"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type rbacTokenSpy struct {
	allowed       bool
	sessionChecks int
}

func (s *rbacTokenSpy) AllowedPath(context.Context, store.Subject, string) (bool, error) {
	return s.allowed, nil
}
func (s *rbacTokenSpy) ValidSession(_ context.Context, _ store.Subject, token string) (bool, error) {
	s.sessionChecks++
	return token == "valid", nil
}

func TestRBACPathInputAndSessionOrder(t *testing.T) {
	identity := &rbacTokenSpy{allowed: true}
	r := chi.NewRouter()
	install(t, r, &rbacHTTPStore{}, identity)
	for _, tc := range []struct {
		method, path, body, token, endsWith string
		checks                              int
	}{
		{"POST", "createRbacApiPath", `{"apiPath":"/x","apiPathColor":"invalid"}`, "expired", "参数不合法", 0},
		{"POST", "createRbacApiPath", `{}`, "expired", "用户 Token 校验未通过", 1},
		{"POST", "createRbacRole", `{"roleName":"x","roleColor":"invalid"}`, "expired", "参数不合法", 0},
		{"POST", "createRbacRole", `{}`, "expired", "用户 Token 校验未通过", 1},
		{"POST", "createRbacRole", `{}`, "valid", "未知错误", 1},
		{"DELETE", "deleteRbacApiPath", `{}`, "expired", "参数不合法", 0},
		{"DELETE", "deleteRbacRole", `{}`, "expired", "参数不合法", 0},
		{"POST", "updateApiPathPermissionsForRole", `{"roleName":"x","apiPathPermissions":[""]}`, "expired", "参数不合法", 0},
		{"POST", "updateApiPathPermissionsForRole", `{"roleName":"x","apiPathPermissions":"bad"}`, "expired", "参数不合法", 0},
		{"POST", "updateApiPathPermissionsForRole", `{"roleName":"x"}`, "expired", "用户 Token 校验未通过", 1},
		{"POST", "adminUpdateUserRole", `{"uid":null}`, "expired", "参数不合法", 0},
		{"POST", "adminUpdateUserRole", `{"uid":0}`, "expired", "用户 Token 校验未通过", 1},
		{"POST", "adminUpdateUserRole", `{"uid":0}`, "valid", "未找到用户 UUID", 1},
		{"GET", "getRbacRole", "", "expired", "用户 Token 校验未通过", 1},
		{"GET", "getRbacApiPath", "", "expired", "用户 Token 校验未通过", 1},
		{"GET", "adminGetUserRolesByUid", "", "expired", "用户 Token 校验未通过", 1},
		{"GET", "adminGetUserRolesByUid?uid=bad", "", "valid", "查询数据失败", 1},
	} {
		t.Run(tc.path+"/"+tc.endsWith, func(t *testing.T) {
			send := func() *httptest.ResponseRecorder {
				req := httptest.NewRequest(tc.method, "/rbac/"+tc.path, strings.NewReader(tc.body))
				req.AddCookie(&http.Cookie{Name: "uuid", Value: "operator"})
				req.AddCookie(&http.Cookie{Name: "token", Value: tc.token})
				w := httptest.NewRecorder()
				r.ServeHTTP(w, req)
				return w
			}
			identity.allowed = false
			identity.sessionChecks = 0
			if w := send(); w.Code != 403 || identity.sessionChecks != 0 {
				t.Fatalf("denied path: status=%d checks=%d", w.Code, identity.sessionChecks)
			}
			identity.allowed = true
			w := send()
			var response Response
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatal(w.Body.String(), err)
			}
			if w.Code != 200 || response.Success || !strings.HasSuffix(response.Message, tc.endsWith) || identity.sessionChecks != tc.checks {
				t.Fatalf("status=%d result=%+v checks=%d", w.Code, response, identity.sessionChecks)
			}
			if tc.path == "deleteRbacApiPath" && (response.IsAssigned == nil || *response.IsAssigned) {
				t.Fatalf("delete envelope: %+v", response)
			}
		})
	}
}
func TestRBACSearchBindsOnlyQuery(t *testing.T) {
	store := &rbacHTTPStore{}
	r := httptest.NewRequest("GET", "/rbac/getRbacRole?page=%2B02abc&pageSize=&roleName=first&roleName=last&roleType=&roleColor=%23aabbccff&unused=%zz", strings.NewReader("roleType=from-body"))
	r.Header.Set("Content-Type", "multipart/form-data")
	w := httptest.NewRecorder()
	testHandler(t, store, rbacIdentity{}).list(true)(w, r)
	q := store.query
	if w.Code != 200 || q.Page != 2 || q.PageSize != 1 || q.Role.Name != "first" || q.Role.Type != nil || q.Role.Color == nil || *q.Role.Color != "#aabbccff" {
		t.Fatal(w.Code, q)
	}
}

func TestDeletePathRejectsStaleSessionWithAssignmentFlag(t *testing.T) {
	router := chi.NewRouter()
	install(t, router, &rbacHTTPStore{}, &rbacTokenSpy{allowed: true})
	req := httptest.NewRequest(http.MethodDelete, "/rbac/deleteRbacApiPath", strings.NewReader("{\"apiPath\":\"/old\"}"))
	req.AddCookie(&http.Cookie{Name: "uuid", Value: "operator"})
	req.AddCookie(&http.Cookie{Name: "token", Value: "expired-code"})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	var out Response
	if json.Unmarshal(w.Body.Bytes(), &out) != nil || w.Code != http.StatusOK || out.Success || out.IsAssigned == nil || *out.IsAssigned || out.Message != "删除 RBAC API 路径失败，用户 Token 校验未通过" || strings.Contains(w.Body.String(), "expired-code") {
		t.Fatal(w.Code, w.Body.String())
	}
}
