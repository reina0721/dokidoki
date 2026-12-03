package rbac

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
)

type PathProofInputs struct {
	Source interface {
		AllowedPath(context.Context, access.Subject, string) (bool, error)
	}
	Proofs interface{ AddPath(access.PathProof) error }
}

func ContributePath(in PathProofInputs) error {
	return in.Proofs.AddPath(in.Source.AllowedPath)
}
