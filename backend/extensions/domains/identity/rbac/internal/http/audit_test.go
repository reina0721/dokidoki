package endpoint

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
)

type auditCapture struct{ events []audit.Event }

func (c *auditCapture) Record(_ context.Context, e audit.Event) error {
	c.events = append(c.events, e)
	return audit.ErrUnconfirmed
}

func TestRBACMutationAuditRunsAfterTokenProof(t *testing.T) {
	capture := new(auditCapture)
	h := testHandler(t, &rbacHTTPStore{}, &rbacTokenSpy{allowed: true})
	h.Audit = capture
	r := chi.NewRouter()
	if err := h.Register(routeSink{r}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, route, token, body, action string
		outcome                            audit.Outcome
		actor, object                      audit.Reference
	}{
		{"POST", "createRbacRole", "expired", `{"roleName":"staff"}`, "", "", audit.Reference{}, audit.Reference{}},
		{"POST", "createRbacRole", "expired", `{"roleName":"staff","roleColor":"bad"}`, "rbac.role.create", audit.Denied, audit.Reference{}, audit.Reference{}},
		{"POST", "adminUpdateUserRole", "valid", `{"uid":22,"newRoles":["private-role"],"creatorUuid":"forged"}`, "rbac.user.roles", audit.Succeeded, audit.UUID("operator"), audit.Ref("account-uid", "22")},
		{"DELETE", "deleteRbacApiPath", "valid", `{"apiPath":"/assigned"}`, "rbac.path.delete", audit.Denied, audit.UUID("operator"), audit.Ref("rbac-path", "/assigned")},
		{"DELETE", "deleteRbacRole", "valid", `{"roleName":"private-role"}`, "rbac.role.delete", audit.Unconfirmed, audit.UUID("operator"), audit.Ref("rbac-role", "private-role")},
	} {
		req := httptest.NewRequest(tc.method, "/rbac/"+tc.route, strings.NewReader(tc.body))
		req.AddCookie(&http.Cookie{Name: "uuid", Value: "operator"})
		req.AddCookie(&http.Cookie{Name: "token", Value: tc.token})
		w := httptest.NewRecorder()
		before := len(capture.events)
		r.ServeHTTP(w, req)
		if w.Code != 200 || strings.Contains(w.Body.String(), "Disposition") || strings.Contains(w.Body.String(), `"outcome"`) {
			t.Fatal("audit changed wire", w.Code, w.Body.String())
		}
		if tc.action == "" {
			if len(capture.events) != before {
				t.Fatal("duplicated guard rejection")
			}
			continue
		}
		if len(capture.events) != before+1 || capture.events[before] != (audit.Event{Action: audit.Define(tc.action), Actor: tc.actor, Object: tc.object, Outcome: tc.outcome}) {
			t.Fatal("unexpected privileged action fact", tc.action, capture.events)
		}
	}
}
