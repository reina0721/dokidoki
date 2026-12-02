package internal

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	"testing"
)

type lookup func(context.Context, api.Subject, string) (bool, error)

func (f lookup) LookupPath(c context.Context, s api.Subject, p string) (bool, error) {
	return f(c, s, p)
}
func TestPathDecision(t *testing.T) {
	calls := 0
	fault := errors.New("unavailable")
	d := Decision{lookup(func(ctx context.Context, actor api.Subject, path string) (bool, error) {
		calls++
		if ctx != t.Context() || actor.UUID != "actor" || path != "/x" {
			t.Fatal("scope lost")
		}
		return false, fault
	})}
	for _, tc := range []struct {
		s api.Subject
		p string
	}{{api.Subject{}, "/x"}, {api.Subject{UUID: "actor"}, ""}} {
		if ok, err := d.AllowedPath(t.Context(), tc.s, tc.p); ok || err != nil || calls != 0 {
			t.Fatal("invalid permission queried")
		}
	}
	ok, err := d.AllowedPath(t.Context(), api.Subject{UUID: "actor"}, "/x")
	if ok || err != fault || calls != 1 {
		t.Fatal("permission error suppressed")
	}
}
