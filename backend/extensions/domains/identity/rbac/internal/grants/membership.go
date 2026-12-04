package grants

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
)

type RoleWriter interface {
	SetRoles(context.Context, api.Subject, []string, int64) error
}

// Membership validates and holds all referenced roles in the same transaction
// in which the accounts owner updates the subject's memberships.
type Membership struct {
	Within    func(context.Context, func(context.Context) error) error
	LockRoles func(context.Context, []string) error
	Accounts  RoleWriter
}

func (g Membership) Assign(ctx context.Context, user api.Subject, roles []string, at int64) error {
	if user.UUID != "" {
		user.UID = nil
	} else if user.UID == nil {
		return api.ErrAbsent
	}
	return g.Within(ctx, func(tx context.Context) error {
		if err := g.LockRoles(tx, roles); err != nil {
			return err
		}
		return g.Accounts.SetRoles(tx, user, roles, at)
	})
}
