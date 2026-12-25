package store

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
)

const issuerLocks = "invitation-issuer-locks"

func (s *Store) CreateInvitation(ctx context.Context, uid int64, token, code string, now int64, allowed func() bool) (api.Invitation, error) {
	if s.Store == nil {
		return api.Invitation{}, errors.New("invitation store unavailable")
	}
	id, err := entropy.UUIDv7(nil)
	if err != nil {
		return api.Invitation{}, err
	}
	// Verify issuer identity outside invitations' local transaction (zero cross-leaf tx).
	issuer, created, restore, err := s.Issuer.LockIssuer(ctx, uid, token)
	if err != nil {
		return api.Invitation{}, issueError(err)
	}
	if allowed != nil && !allowed() {
		return api.Invitation{}, api.ErrOriginDenied
	}
	cutoff := now - (7 * 24 * time.Hour).Milliseconds()
	if created > cutoff {
		return api.Invitation{}, api.ErrNewAccountCooldown
	}

	var invite Invitation
	lockKey := strconv.FormatInt(uid, 10)
	err = s.Store.WithinTx(ctx, func(tx context.Context) error {
		// Serialize concurrent invitation issuance per creator inside invitations' own store.
		if _, err := s.Store.Collection(issuerLocks).UpdateOne(
			tx,
			datastore.Eq("_id", lockKey),
			datastore.NewMutation().Inc("seq", int64(1)).Set("updatedAt", now),
			true,
		); err != nil {
			return err
		}
		recent := s.Store.Collection(invitations).FindOne(
			tx,
			datastore.And(
				datastore.Eq("creatorUid", uid),
				datastore.Gt("generationDateTime", cutoff),
			),
			datastore.FindOneOptions{Projection: []string{"_id"}},
			nil,
		)
		if recent == nil {
			return api.ErrInvitationCooldown
		}
		if !errors.Is(recent, datastore.ErrNotFound) {
			return recent
		}
		invite = Invitation{
			InvitationID: id,
			CreatorUID:   uid,
			CreatorUUID:  issuer,
			Code:         code,
			Generated:    now,
			Edited:       now,
			Created:      now,
		}
		return s.Store.Collection(invitations).InsertOne(tx, invite)
	})
	if err == nil && restore != nil {
		if rErr := restore(); rErr != nil {
			return api.Invitation(invite), issueError(rErr)
		}
	}
	return api.Invitation(invite), issueError(err)
}

// AdminBatchCreateInvitations mints a batch of invitation codes in a single local transaction,
// bypassing personal account-age and cooldown restrictions for authorized administrators.
func (s *Store) AdminBatchCreateInvitations(ctx context.Context, creatorAccountID string, creatorUID int64, codes []string, now int64) ([]api.Invitation, error) {
	if s.Store == nil {
		return nil, errors.New("invitation store unavailable")
	}
	created := make([]api.Invitation, 0, len(codes))
	err := s.Store.WithinTx(ctx, func(tx context.Context) error {
		created = created[:0]
		col := s.Store.Collection(invitations)
		for _, code := range codes {
			id, err := entropy.UUIDv7(nil)
			if err != nil {
				return err
			}
			invite := Invitation{
				InvitationID: id,
				CreatorUID:   creatorUID,
				CreatorUUID:  creatorAccountID,
				Code:         code,
				Generated:    now,
				Edited:       now,
				Created:      now,
			}
			if err := col.InsertOne(tx, invite); err != nil {
				return err
			}
			created = append(created, api.Invitation(invite))
		}
		return nil
	})
	if err != nil {
		return nil, issueError(err)
	}
	return created, nil
}

func issueError(err error) (classified error) {
	if err == nil {
		return nil
	}
	classified = err
	defer func() { _ = recover() }()
	absent, ok := fault.As[interface {
		error
		AccountAbsent() bool
	}](err)
	if fault.Is(err, datastore.ErrNotFound) || (ok && absent.AccountAbsent()) {
		return api.ErrNotFound
	}
	if errors.Is(err, datastore.ErrDuplicateKey) {
		return api.ErrCodeTaken
	}
	return err
}
