package accounts

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store"
)

type SetupState interface {
	HasAnyAccount(context.Context) (bool, error)
}

type StoreInputs struct {
	Store    datastore.Store
	Cache    hotcache.Factory
	Clock    clock.Source
	IDPolicy interface{ NextEligible(int64) int64 }
}

type StoreOutputs struct {
	Credentials      api.CredentialStore
	Directory        api.Directory
	Lifecycle        api.Lifecycle
	Restrictions     api.Restrictions
	Factors          api.Factors
	Roles            api.Roles
	SessionLock      api.SessionLock
	InvitationIssuer api.InvitationIssuer
	VanityUID        api.VanityUID
	SetupState       SetupState
}

func BindStore(in StoreInputs) (result StoreOutputs, err error) {
	s, err := store.NewWithCache(in.Store, in.Cache, in.Clock)
	if err != nil {
		return StoreOutputs{}, err
	}
	if in.IDPolicy != nil {
		s.WithJumpPolicy(in.IDPolicy)
	}
	return StoreOutputs{
		Credentials:      s,
		Directory:        s.Directory(),
		Lifecycle:        s.Lifecycle(),
		Restrictions:     s,
		Factors:          s,
		Roles:            s,
		SessionLock:      s,
		InvitationIssuer: s,
		VanityUID:        s,
		SetupState:       s,
	}, nil
}
