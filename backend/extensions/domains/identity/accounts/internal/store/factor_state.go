package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
)

func (*Store) ValidEmail(s string) bool { return identifier.Email.MatchString(s) }

func (s *Store) FactorSession(ctx context.Context, uuid, token string) (string, string, string, string, string, error) {
	if uuid == "" {
		return "", "", "", "", "", absentAccount{datastore.ErrNotFound}
	}
	conds := []datastore.Filter{datastore.Eq("UUID", uuid)}
	if token != "" {
		conds = append(conds, datastore.Eq("token", token))
	}
	return s.factor(ctx, datastore.And(conds...))
}

func (s *Store) FactorByEmail(ctx context.Context, email string) (string, string, string, string, string, error) {
	return s.factor(ctx, datastore.Eq("emailLowerCase", email))
}

func (s *Store) factor(ctx context.Context, filter datastore.Filter) (string, string, string, string, string, error) {
	opCtx := s.store.DetachTx(ctx)
	var rows []document
	err := s.accounts().Find(
		opCtx,
		filter,
		datastore.FindOptions{
			Projection: []string{"UUID", "email", "emailLowerCase", "authenticatorType", "passwordHashHash"},
			Limit:      2,
		},
		&rows,
	)
	if err != nil {
		return "", "", "", "", "", err
	}
	if len(rows) != 1 {
		return "", "", "", "", "", absentAccount{datastore.ErrNotFound}
	}
	a := rows[0]
	return a.UUID, a.Email, a.EmailLower, a.Factor, a.Password, nil
}

func (s *Store) EnrollFactor(ctx context.Context, uuid, token, method string, at int64) error {
	if method != "email" && method != "totp" {
		return errors.New("unknown authentication method")
	}
	conds := []datastore.Filter{
		datastore.Eq("UUID", uuid),
		datastore.Nin("authenticatorType", []string{"totp", "email"}),
	}
	if token != "" {
		conds = append(conds, datastore.Eq("token", token))
	}
	return s.updateFactor(ctx, datastore.And(conds...), datastore.NewMutation().Set("authenticatorType", method).Set("editDateTime", at))
}

func (s *Store) FinishTOTPLogin(ctx context.Context, uuid, token string, recovered bool, at int64) error {
	mut := datastore.NewMutation().Set("editDateTime", at)
	if recovered {
		mut = mut.Set("authenticatorType", "none")
	}
	conds := []datastore.Filter{
		datastore.Eq("UUID", uuid),
		datastore.Eq("authenticatorType", "totp"),
	}
	if token != "" {
		conds = append(conds, datastore.Eq("token", token))
	}
	return s.updateFactor(ctx, datastore.And(conds...), mut)
}

func (s *Store) DisableFactor(ctx context.Context, uuid, token, passwordHashHash, method string, at int64) error {
	conds := []datastore.Filter{
		datastore.Eq("UUID", uuid),
		datastore.Eq("passwordHashHash", passwordHashHash),
		datastore.Eq("authenticatorType", method),
	}
	if token != "" {
		conds = append(conds, datastore.Eq("token", token))
	}
	return s.updateFactor(ctx, datastore.And(conds...), datastore.NewMutation().Set("authenticatorType", "none").Set("editDateTime", at))
}

func (s *Store) updateFactor(ctx context.Context, where datastore.Filter, change datastore.Mutation) error {
	opCtx := s.store.DetachTx(ctx)
	res, err := s.accounts().UpdateOne(opCtx, where, change, false)
	if err != nil {
		return err
	}
	if res.Matched != 1 {
		return staleFactor{}
	}
	return nil
}

// staleFactor marks a conditional write which no longer matched its proof.
type staleFactor struct{}

func (staleFactor) AccountAbsent() bool { return true }

func (staleFactor) Error() string { return "factor state changed during update" }
func (staleFactor) Unwrap() error { return datastore.ErrNotFound }
