package store

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
)

func (s *Store) Logout(ctx context.Context, uuid, token, newToken, hint string, now int64) error {
	_, err := s.LogoutMatched(ctx, uuid, token, newToken, hint, now)
	return err
}

func (s *Store) LogoutMatched(ctx context.Context, uuid, token, newToken, _ string, now int64) (bool, error) {
	result, err := s.accounts().UpdateOne(
		ctx,
		datastore.And(datastore.Eq("UUID", uuid), datastore.Eq("token", token)),
		datastore.NewMutation().Set("token", newToken).Set("editDateTime", now),
		false,
	)
	return err == nil && result.Matched == 1, err
}

// A credential or factor rotation between proof validation and update invalidates the write.
func (s *Store) changeCredentials(ctx context.Context, previous api.Credentials, mutation datastore.Mutation) error {
	conds := []datastore.Filter{
		datastore.Eq("UUID", previous.UUID),
		datastore.Eq("emailLowerCase", previous.EmailLower),
		datastore.Eq("passwordHashHash", previous.Password),
	}
	if previous.Factor != "" {
		conds = append(conds, datastore.Eq("authenticatorType", previous.Factor))
	}
	res, err := s.accounts().UpdateOne(ctx, datastore.And(conds...), mutation, false)
	if err == nil && res.Matched != 1 {
		return absentAccount{datastore.ErrNotFound}
	}
	return err
}

func (s *Store) SetEmail(ctx context.Context, previous api.Credentials, email string, now int64) error {
	return s.changeCredentials(ctx, previous, datastore.NewMutation().
		Set("email", email).
		Set("emailLowerCase", strings.ToLower(email)).
		Set("editDateTime", now),
	)
}

func (s *Store) SetPassword(ctx context.Context, previous api.Credentials, password, token, _ string, now int64) error {
	return s.changeCredentials(ctx, previous, datastore.NewMutation().
		Set("passwordHashHash", password).
		Set("token", token).
		Set("passwordUpdateDateTime", now).
		Set("editDateTime", now),
	)
}
