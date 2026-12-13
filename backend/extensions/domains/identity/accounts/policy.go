package accounts

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/policy"
)

type RuntimeSchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in RuntimeSchemaInputs) error {
	return in.Schemas.AddSchema(policy.SchemaSpec())
}

type GovernanceGuardInputs struct {
	Credentials api.CredentialStore
	RuntimeCfg  runtimecfg.Reader
	Clock       clock.Source
}

func BindGovernanceGuard(in GovernanceGuardInputs) (result api.GovernanceGuard, err error) {
	return policy.NewGuard(in.RuntimeCfg, in.Credentials, in.Clock), nil
}
