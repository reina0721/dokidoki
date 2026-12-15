package accounts

import (
	"context"
	"os"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/accountops"
)

type AccountOpsSettings = accountops.Settings
type AccountOpsPATRevoker = accountops.PATRevoker

func LoadAccountOps(ctx context.Context, section config.Section) (AccountOpsSettings, error) {
	return accountops.Load(ctx, section)
}

type AccountOpsInputs struct {
	Units       spi.UnitSink
	Settings    AccountOpsSettings
	Credentials api.CredentialStore
	Passwords   *Passwords
	PATs        AccountOpsPATRevoker
	Audit       audit.Recorder
	Clock       clock.Source
}

func BindAccountOps(in AccountOpsInputs) error {
	if in.Settings.Disabled {
		return nil
	}
	if in.Credentials == nil {
		return os.ErrInvalid
	}
	job, err := accountops.Job(accountops.Dependencies{
		Settings:  in.Settings,
		Store:     in.Credentials,
		Passwords: in.Passwords.accountWork(),
		PATs:      in.PATs,
		Audit:     in.Audit,
		Clock:     in.Clock,
		Output:    os.Stdout,
	})
	if err != nil {
		return err
	}
	return in.Units.Add(job)
}
