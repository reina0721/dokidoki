package access_test

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
)

func TestIndependentProofsPreserveSubjectContextAndResult(t *testing.T) {
	ctx := t.Context()
	zero := int64(0)
	closed := errors.New("closed")
	session := access.SessionProof(func(got context.Context, user access.Subject, token string) (bool, error) {
		if got != ctx || user.UUID != "member" || user.UID != &zero || token != "token" {
			t.Fatal("session input changed")
		}
		return true, nil
	})
	path := access.PathProof(func(got context.Context, user access.Subject, path string) (bool, error) {
		if got != ctx || user.UUID != "anonymous" || user.UID != nil || path != "/private" {
			t.Fatal("path input changed")
		}
		return false, closed
	})
	if ok, err := session.ValidSession(ctx, access.Subject{UUID: "member", UID: &zero}, "token"); !ok || err != nil {
		t.Fatalf("session returned %v, %v", ok, err)
	}
	if ok, err := path.AllowedPath(ctx, access.Subject{UUID: "anonymous"}, "/private"); ok || err != closed {
		t.Fatalf("path returned %v, %v", ok, err)
	}
}
