// Package internal applies the path-authorization policy before querying the role projection.
package internal

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
)

type Lookup interface {
	LookupPath(context.Context, api.Subject, string) (bool, error)
}
type Decision struct{ Roles Lookup }

func (d Decision) AllowedPath(ctx context.Context, actor api.Subject, path string) (bool, error) {
	if path == "" || (actor.UUID == "" && actor.UID == nil) {
		return false, nil
	}
	return d.Roles.LookupPath(ctx, actor, path)
}
