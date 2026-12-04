package invitations

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/issue"
)

type RepositoryInputs struct {
	Records      api.Records
	Transactions transaction.Transactor
	Issuer       issue.Issuer
}

func BindRepository(in RepositoryInputs) (result api.Repository, err error) {
	if in.Records == nil || in.Transactions == nil || in.Issuer == nil {
		return nil, errors.New("missing invitation issuance dependency")
	}
	return &issue.Repository{Records: in.Records, Transactions: in.Transactions, Issuer: in.Issuer}, nil
}

type ClaimInputs struct {
	Records  api.Records
	Boundary transaction.Boundary
}

func BindClaim(in ClaimInputs) (claims api.Claims, err error) {
	if in.Records == nil || in.Boundary == nil {
		return nil, errors.New("missing invitation claim dependency")
	}
	return issue.Claims{Records: in.Records, Boundary: in.Boundary}, nil
}
