// Package store implements engine-agnostic datastore persistence for WebAuthn / Passkey
// credentials and atomic single-use ceremony challenges.
package store

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/api"
)

// PasskeyStore implements api.Store on collections webauthn-credentials and webauthn-challenges.
type PasskeyStore struct {
	DS     datastore.Store
	Clock  clock.Source
	Random io.Reader
}

// NewPasskeyStore initializes a PasskeyStore bound to ds.
func NewPasskeyStore(ds datastore.Store, clk clock.Source, rng io.Reader) *PasskeyStore {
	return &PasskeyStore{
		DS:     ds,
		Clock:  clk,
		Random: rng,
	}
}

func (s *PasskeyStore) credentialsCol() datastore.Collection {
	return s.DS.Collection(ColCredentials)
}

func (s *PasskeyStore) challengesCol() datastore.Collection {
	return s.DS.Collection(ColChallenges)
}

func (s *PasskeyStore) dbReady() bool {
	return s != nil && s.DS != nil
}

func (s *PasskeyStore) CreateChallenge(ctx context.Context, kind, accountID, sessionDataJSON string, expiresAt time.Time, nowMillis int64) (api.ChallengeRecord, error) {
	if !s.dbReady() {
		return api.ChallengeRecord{}, errors.New("passkey store database unavailable")
	}
	challengeID, err := entropy.UUIDv7(s.Random)
	if err != nil {
		return api.ChallengeRecord{}, err
	}
	doc := challengeDoc{
		ChallengeID:     challengeID,
		Kind:            kind,
		AccountID:       accountID,
		SessionDataJSON: sessionDataJSON,
		ExpiresAt:       expiresAt.UTC(),
		Used:            false,
		CreatedAt:       nowMillis,
	}
	if err := s.challengesCol().InsertOne(ctx, doc); err != nil {
		return api.ChallengeRecord{}, err
	}
	return doc.toAPI(), nil
}

func (s *PasskeyStore) ConsumeChallenge(ctx context.Context, challengeID, kind, expectedAccountID string, now time.Time) (api.ChallengeRecord, error) {
	if !s.dbReady() {
		return api.ChallengeRecord{}, errors.New("passkey store database unavailable")
	}
	id := strings.TrimSpace(challengeID)
	if id == "" {
		return api.ChallengeRecord{}, api.ErrChallengeInvalid
	}
	filters := []datastore.Filter{
		datastore.Eq("challengeId", id),
		datastore.Eq("kind", kind),
		datastore.Eq("used", false),
		datastore.Gt("expiresAt", now.UTC()),
	}
	if expectedAccountID != "" {
		filters = append(filters, datastore.Eq("accountId", expectedAccountID))
	}
	var doc challengeDoc
	err := s.challengesCol().FindOneAndUpdate(
		ctx,
		datastore.And(filters...),
		datastore.NewMutation().Set("used", true),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.ChallengeRecord{}, api.ErrChallengeInvalid
	}
	if err != nil {
		return api.ChallengeRecord{}, err
	}
	return doc.toAPI(), nil
}

func (s *PasskeyStore) CreateCredential(ctx context.Context, in api.CreateCredentialInput) (api.CredentialRecord, error) {
	if !s.dbReady() {
		return api.CredentialRecord{}, errors.New("passkey store database unavailable")
	}
	if in.MaxPerUser > 0 {
		cnt, err := s.credentialsCol().Count(ctx, datastore.Eq("accountId", in.Credential.AccountID))
		if err != nil {
			return api.CredentialRecord{}, err
		}
		if int(cnt) >= in.MaxPerUser {
			return api.CredentialRecord{}, api.ErrLimitReached
		}
	}
	doc := toCredentialDoc(in.Credential)
	if err := s.credentialsCol().InsertOne(ctx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.CredentialRecord{}, api.ErrDuplicateCredential
		}
		return api.CredentialRecord{}, err
	}
	return doc.toAPI(), nil
}

func (s *PasskeyStore) ListCredentialsByAccount(ctx context.Context, accountID string) ([]api.CredentialRecord, error) {
	if !s.dbReady() {
		return nil, errors.New("passkey store database unavailable")
	}
	var rows []credentialDoc
	if err := s.credentialsCol().Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}},
		&rows,
	); err != nil {
		return nil, err
	}
	out := make([]api.CredentialRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, nil
}

func (s *PasskeyStore) FindCredentialByID(ctx context.Context, credentialID string) (api.CredentialRecord, bool, error) {
	if !s.dbReady() {
		return api.CredentialRecord{}, false, errors.New("passkey store database unavailable")
	}
	id := strings.TrimSpace(credentialID)
	if id == "" {
		return api.CredentialRecord{}, false, nil
	}
	var doc credentialDoc
	err := s.credentialsCol().FindOne(ctx, datastore.Eq("credentialId", id), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.CredentialRecord{}, false, nil
	}
	if err != nil {
		return api.CredentialRecord{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *PasskeyStore) RenameCredential(ctx context.Context, accountID, credentialID, label string) (api.CredentialRecord, error) {
	if !s.dbReady() {
		return api.CredentialRecord{}, errors.New("passkey store database unavailable")
	}
	var doc credentialDoc
	err := s.credentialsCol().FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("credentialId", credentialID), datastore.Eq("accountId", accountID)),
		datastore.NewMutation().Set("label", label),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.CredentialRecord{}, api.ErrNotFound
	}
	if err != nil {
		return api.CredentialRecord{}, err
	}
	return doc.toAPI(), nil
}

func (s *PasskeyStore) DeleteCredential(ctx context.Context, accountID, credentialID string) error {
	if !s.dbReady() {
		return errors.New("passkey store database unavailable")
	}
	deleted, err := s.credentialsCol().DeleteOne(ctx, datastore.And(datastore.Eq("credentialId", credentialID), datastore.Eq("accountId", accountID)))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrNotFound
	}
	return nil
}

func (s *PasskeyStore) RecordAssertion(ctx context.Context, update api.AssertionUpdate) error {
	if !s.dbReady() {
		return errors.New("passkey store database unavailable")
	}
	mut := datastore.NewMutation().
		Set("signCount", update.SignCount).
		Set("cloneWarning", update.CloneWarning).
		Set("backupState", update.BackupState).
		Set("userPresent", update.UserPresent).
		Set("userVerified", update.UserVerified)
	if update.LastUsedAt > 0 {
		mut = mut.Set("lastUsedAt", update.LastUsedAt)
	}
	res, err := s.credentialsCol().UpdateOne(
		ctx,
		datastore.Eq("credentialId", update.CredentialID),
		mut,
		false,
	)
	if err != nil {
		return err
	}
	if res.Matched == 0 {
		return api.ErrNotFound
	}
	return nil
}

func (s *PasskeyStore) ExportAccountData(ctx context.Context, accountID string) ([]api.CredentialRecord, error) {
	return s.ListCredentialsByAccount(ctx, accountID)
}

func (s *PasskeyStore) CleanupAccountData(ctx context.Context, accountID string) error {
	if !s.dbReady() {
		return errors.New("passkey store database unavailable")
	}
	if _, err := s.credentialsCol().DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	if _, err := s.challengesCol().DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	return nil
}
