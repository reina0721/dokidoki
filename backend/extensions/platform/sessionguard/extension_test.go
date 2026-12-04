package sessionguard_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard"
)

func TestBindProofsRequiresResolverAndPermissionCheck(t *testing.T) {
	if _, err := sessionguard.BindProofs(sessionguard.ProofInputs{}); err == nil {
		t.Fatal("expected error when proofs are missing")
	}
	res := sessionguard.NewSessionResolvers()
	perms := sessionguard.NewPermissionChecks()
	if err := res.AddResolver(func(_ context.Context, raw string) (access.Principal, bool, error) {
		if raw == "tok" {
			return access.Principal{AccountID: "acct-1", UID: 7, SessionID: "sess-1"}, true, nil
		}
		return access.Principal{}, false, nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := perms.AddPermissionCheck(func(_ context.Context, p access.Principal, code string) (bool, error) {
		return p.AccountID == "acct-1" && code == "admin.test", nil
	}); err != nil {
		t.Fatal(err)
	}
	auth, err := sessionguard.BindProofs(sessionguard.ProofInputs{
		SessionResolvers: res,
		PermissionChecks: perms,
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Authorization", "Bearer tok")
	w := httptest.NewRecorder()
	var called bool
	auth.RequirePermission("admin.test", func(w http.ResponseWriter, _ *http.Request, p access.Principal) {
		called = p.AccountID == "acct-1" && p.AuthMethod == access.AuthBearer
		w.WriteHeader(http.StatusOK)
	}).ServeHTTP(w, req)
	if !called || w.Code != http.StatusOK {
		t.Fatalf("expected authorized pass, got called=%v code=%d", called, w.Code)
	}
}
