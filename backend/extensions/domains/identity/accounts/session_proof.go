package accounts

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
)

type SessionProofInputs struct {
	Source interface {
		ValidSession(context.Context, access.Subject, string) (bool, error)
	}
	Proofs interface {
		AddSession(access.SessionProof) error
	}
}

func ContributeSession(in SessionProofInputs) error {
	return in.Proofs.AddSession(in.Source.ValidSession)
}
