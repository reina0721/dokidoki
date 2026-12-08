package rbac

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal"
)

type EffectivePaths interface {
	internal.Lookup
	InvalidateAccount(string)
	InvalidateAll()
}
type DecisionInputs struct{ Paths EffectivePaths }

func RegisterDecision(in DecisionInputs) (result api.Permission, err error) {
	return internal.Decision{Roles: in.Paths}, nil
}
