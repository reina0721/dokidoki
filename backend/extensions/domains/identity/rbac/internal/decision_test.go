package internal

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
)

type fakeLookup struct {
	called bool
	allow  bool
}

func (f *fakeLookup) LookupPermission(context.Context, access.Principal, string) (bool, error) {
	f.called = true
	return f.allow, nil
}

func (f *fakeLookup) LookupPermissionDirect(context.Context, access.Principal, string) (bool, error) {
	f.called = true
	return f.allow, nil
}

func TestDecisionShortCircuitsEmptyInputsAndChecksLogicalPermission(t *testing.T) {
	l := &fakeLookup{allow: true}
	d := Decision{Roles: l}
	if ok, err := d.AllowedPermission(t.Context(), access.Principal{}, "admin.rbac.roles.read"); ok || err != nil || l.called {
		t.Fatal("empty principal queried lookup")
	}
	if ok, err := d.AllowedPermission(t.Context(), access.Principal{AccountID: "acct-1"}, ""); ok || err != nil || l.called {
		t.Fatal("empty permission queried lookup")
	}
	if ok, err := d.AllowedPermission(t.Context(), access.Principal{AccountID: "acct-1"}, "admin.rbac.roles.read"); !ok || err != nil || !l.called {
		t.Fatal("valid permission check failed")
	}
}

func TestDecisionDeniesPATPrincipals(t *testing.T) {
	l := &fakeLookup{allow: true}
	d := Decision{Roles: l}
	pat := access.Principal{AccountID: "admin-1", AuthMethod: access.AuthPAT, ScopeList: "videos:write"}
	if ok, err := d.AllowedPermission(t.Context(), pat, "admin.rbac.roles.read"); ok || err != nil || l.called {
		t.Fatalf("PAT principal must never pass AllowedPermission: ok=%v err=%v called=%v", ok, err, l.called)
	}
	if ok, err := d.AllowedPermissionDirect(t.Context(), pat, "admin.rbac.roles.read"); ok || err != nil || l.called {
		t.Fatalf("PAT principal must never pass AllowedPermissionDirect: ok=%v err=%v called=%v", ok, err, l.called)
	}
}
