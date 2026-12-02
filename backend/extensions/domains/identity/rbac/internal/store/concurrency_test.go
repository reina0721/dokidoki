package store

import (
	"errors"
	"sync"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
)

func TestRBACMongoConcurrentPermissionDelete(t *testing.T) {
	ctx, db := rbacTestDB(t)
	if err := EnsureRBACIndexes(ctx, db, mongoadapters.Adapters()); err != nil {
		t.Fatal(err)
	}
	r := repository(t, db)
	if _, err := r.CreatePath(ctx, RBACPath{UUID: "path-id", Path: "/edit"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateRole(ctx, RBACRole{UUID: "role-id", Name: "editor", Permissions: []string{}}); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	var setErr, delErr error
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		_, setErr = r.SetPermissions(ctx, "editor", "admin", []string{"/edit"}, 5)
	}()
	go func() { defer wg.Done(); <-start; delErr = r.DeletePath(ctx, "/edit") }()
	close(start)
	wg.Wait()
	switch {
	case setErr == nil && errors.Is(delErr, ErrRBACAssigned):
	case delErr == nil && errors.Is(setErr, ErrRBACReference):
	default:
		t.Fatalf("inconsistent write outcome: assigned=%v deleted=%v", setErr, delErr)
	}
}

func TestDeletionReceiptsDistinguishNoMatch(t *testing.T) {
	ctx, db := rbacTestDB(t)
	r := repository(t, db)
	if _, err := r.CreatePath(ctx, RBACPath{UUID: "audit-path", Path: "/one"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateRole(ctx, RBACRole{UUID: "audit-role", Name: "one"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{true, false} {
		got, err := r.DeletePathMatched(ctx, "/one")
		if err != nil || got != want {
			t.Fatal("wrong path deletion receipt", got, err)
		}
		got, err = r.DeleteRoleMatched(ctx, "one")
		if err != nil || got != want {
			t.Fatal("wrong role deletion receipt", got, err)
		}
	}
}
