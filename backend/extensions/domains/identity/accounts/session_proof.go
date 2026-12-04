package accounts

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
)

type SessionProofInputs struct {
	Source interface {
		ResolveSession(context.Context, string) (access.Principal, bool, error)
	}
	Resolvers interface {
		AddResolver(access.SessionResolver) error
	}
}

func ContributeSession(in SessionProofInputs) error {
	return in.Resolvers.AddResolver(in.Source.ResolveSession)
}
