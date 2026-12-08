package accounts

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/session"
)

type SessionIssuer = api.SessionIssuer

type SessionIssuerInputs struct {
	Credentials    api.CredentialStore
	SecurityAlert  SecurityAlerter
	UsernameLookup UsernameLookup
	ActiveRegion   ActiveRegionToucher
	Enqueuer       jobs.Enqueuer
	Audit          audit.Recorder
	Clock          clock.Source
	Random         entropy.Generator
}

func BindSessionIssuer(in SessionIssuerInputs) (result SessionIssuer, err error) {
	return &session.Accounts{
		Clock:          in.Clock,
		Random:         in.Random,
		Audit:          in.Audit,
		Store:          in.Credentials,
		UsernameLookup: in.UsernameLookup,
		SecurityAlert:  in.SecurityAlert,
		ActiveRegion:   in.ActiveRegion,
		Enqueuer:       in.Enqueuer,
	}, nil
}
