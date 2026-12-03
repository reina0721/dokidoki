package accounts

import (
	"context"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"golang.org/x/crypto/bcrypt"
)

type PasswordSettings = credentials.PasswordSettings

// Passwords exposes comparison to other selected owners. Hashing and proof
// reservation stay inside the account registration and credential mutation paths.
type Passwords struct{ work *credentials.Passwords }

func (p *Passwords) accountWork() *credentials.Passwords {
	if p == nil {
		return nil
	}
	return p.work
}
func (p *Passwords) Compare(ctx context.Context, stored, value string) error {
	return p.accountWork().Compare(ctx, stored, value)
}

func LoadPasswords(ctx context.Context, s config.Section) (PasswordSettings, error) {
	cfg := PasswordSettings{Cost: credentials.DefaultCost}
	if raw, _ := s.Lookup("ACCOUNTS_BCRYPT_COST"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < bcrypt.MinCost || n > bcrypt.MaxCost {
			return PasswordSettings{}, &config.FieldError{Field: "ACCOUNTS_BCRYPT_COST"}
		}
		cfg.Cost = n
	}
	if raw, _ := s.Lookup("ACCOUNTS_BCRYPT_MAX_IN_FLIGHT"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			return PasswordSettings{}, &config.FieldError{Field: "ACCOUNTS_BCRYPT_MAX_IN_FLIGHT"}
		}
		cfg.MaxInFlight = n
	}
	return cfg, ctx.Err()
}

type PasswordInputs struct {
	Settings PasswordSettings
	Observer telemetry.Observer
}

func BindPasswords(in PasswordInputs) (result *Passwords, err error) {
	work, err := credentials.NewPasswords(in.Settings, in.Observer)
	if err != nil {
		return nil, err
	}
	return &Passwords{work: work}, nil
}

func RegisterPasswords(cfg PasswordSettings, observer telemetry.Observer) (*Passwords, error) {
	return BindPasswords(PasswordInputs{
		Settings: cfg,
		Observer: observer,
	})
}
