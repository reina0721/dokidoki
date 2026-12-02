package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/review"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/guardtest"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/wiretest"
)

type auditCapture struct{ events []audit.Event }

func (c *auditCapture) Record(_ context.Context, e audit.Event) error {
	c.events = append(c.events, e)
	return audit.ErrUnconfirmed
}

type adminPolicy struct{}

func (adminPolicy) AllowedPath(context.Context, identity.Subject, string) (bool, error) {
	return true, nil
}
func (adminPolicy) ValidSession(_ context.Context, s identity.Subject, t string) (bool, error) {
	return s.UUID == "operator" && t == "session", nil
}

type adminStore struct {
	review.Store
	approvals int
	rotations int
}

func (s *adminStore) Approve(context.Context, string) error { s.approvals++; return nil }
func (s *adminStore) RotateHints(context.Context, func() string) (int64, error) {
	s.rotations++
	return 0, nil
}
func (s *adminStore) Reviews(context.Context, review.Query) ([]profile.Fields, int64, error) {
	return []profile.Fields{{"userNickname": "private-response-content"}}, 1, nil
}

type testRoutes map[string]http.Handler

func (r testRoutes) AddRoute(v transport.Route) error { r[v.Path] = v.Handle; return nil }

func TestProfileAdminAuditSeparatesVerifiedReadsWritesAndNoChange(t *testing.T) {
	db := new(adminStore)
	capture := new(auditCapture)
	h := Handlers{Audit: capture, Decisions: guardtest.Auth(t, adminPolicy{}), Cookies: guardtest.Cookies(t), JSON: wiretest.JSON(t), Review: review.Service{Store: db, Bootstrap: db}}
	routes := testRoutes{}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path, body, token, action string
		want                              audit.Outcome
		actor, object                     audit.Reference
	}{
		{"POST", "approveUserInfo", `{"UUID":"target"}`, "expired", "", "", audit.Reference{}, audit.Reference{}},
		{"POST", "approveUserInfo", `{}`, "expired", "profiles.admin.approve", audit.Denied, audit.Reference{}, audit.Reference{}},
		{"POST", "approveUserInfo", `{"UUID":"target","editOperatorUUID":"forged"}`, "session", "profiles.admin.approve", audit.Succeeded, audit.UUID("operator"), audit.Ref("account", "target")},
		{"POST", "adminRotationAllUserDataBootstrapHintController", `{}`, "session", "profiles.admin.rotate", audit.Unchanged, audit.UUID("operator"), audit.Reference{}},
		{"GET", "adminGetUserInfo", "", "session", "profiles.admin.review.list", audit.Allowed, audit.UUID("operator"), audit.Reference{}},
		{"GET", "blocked/info", "", "session", "profiles.admin.blocked.list", audit.Allowed, audit.UUID("operator"), audit.Reference{}},
	} {
		path := "/user/" + tc.path
		req := httptest.NewRequest(tc.method, path, strings.NewReader(tc.body))
		req.AddCookie(&http.Cookie{Name: "uuid", Value: "operator"})
		req.AddCookie(&http.Cookie{Name: "token", Value: tc.token})
		before := len(capture.events)
		w := httptest.NewRecorder()
		routes[path].ServeHTTP(w, req)
		if w.Code != 200 || strings.Contains(w.Body.String(), "Disposition") {
			t.Fatal("admin wire changed", w.Code, w.Body.String())
		}
		if tc.action == "" {
			if len(capture.events) != before {
				t.Fatal("duplicate failed session audit")
			}
			continue
		}
		if len(capture.events) != before+1 || capture.events[before] != (audit.Event{Action: audit.Define(tc.action), Outcome: tc.want, Actor: tc.actor, Object: tc.object}) {
			t.Fatal("incorrect admin audit", tc.path, capture.events)
		}
	}
	if db.approvals != 1 || db.rotations != 1 {
		t.Fatal("audit changed moderation write count")
	}
}
