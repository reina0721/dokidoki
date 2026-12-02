package accounts

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/tests/observationinputs"
)

// These are the storage and permission seams for the real accounts HTTP binder.
// Unused methods deliberately fail if an asserted request ever reaches them.
type fixtureAccount struct {
	api.CredentialStore
	api.Subjects
	api.Registration
	Proofs
	src *observationinputs.Instance
}

func (a *fixtureAccount) EmailExists(ctx context.Context, email string) (bool, error) {
	return a.src.Store.EmailExists(ctx, email)
}
func (a *fixtureAccount) ValidSession(ctx context.Context, s api.Subject, t string) (bool, error) {
	if a.src.Subjects != nil {
		return a.src.Subjects.ValidSession(ctx, s, t)
	}
	return a.src.Identity.ValidSession(ctx, s, t)
}
func (a *fixtureAccount) AllowedPath(ctx context.Context, s api.Subject, p string) (bool, error) {
	return a.src.Identity.AllowedPath(ctx, s, p)
}

type FixturePermission interface {
	AllowedPath(context.Context, api.Subject, string) (bool, error)
}

func FixtureAccounts(in *observationinputs.Instance) (api.Registration, api.CredentialStore, api.Subjects, Proofs, FixturePermission, error) {
	a := &fixtureAccount{src: in}
	return a, a, a, a, a, nil
}
