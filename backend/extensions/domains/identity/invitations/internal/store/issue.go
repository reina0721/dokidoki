package store

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const issuerLocks = "invitation-issuer-locks"

func (s *Store) CreateInvitation(ctx context.Context, uid int64, token, code string, now int64, allowed func() bool) (api.Invitation, error) {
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
	err = s.Tx.Within(ctx, func(tx context.Context) error {
		db := docconn.Database(s.Database)
		// Serialize concurrent invitation issuance per creator inside invitations' own store.
		if _, err := db.Collection(issuerLocks).UpdateOne(
			tx,
			bson.M{"_id": uid},
			bson.M{"$inc": bson.M{"seq": int64(1)}, "$set": bson.M{"updatedAt": now}},
			options.UpdateOne().SetUpsert(true),
		); err != nil {
			return err
		}
		recent := db.Collection(invitations).FindOne(
			tx,
			bson.M{"creatorUid": uid, "generationDateTime": bson.M{"$gt": cutoff}},
			options.FindOne().SetProjection(bson.M{"_id": 1}),
		).Err()
		if recent == nil {
			return api.ErrInvitationCooldown
		}
		if !errors.Is(recent, mongo.ErrNoDocuments) {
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
		if _, err = db.Collection(invitations).InsertOne(tx, invite); err != nil {
			return err
		}
		return nil
	})
	if err == nil && restore != nil {
		if rErr := restore(); rErr != nil {
			return api.Invitation(invite), issueError(rErr)
		}
	}
	return api.Invitation(invite), issueError(err)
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
	if fault.Is(err, mongo.ErrNoDocuments) || (ok && absent.AccountAbsent()) {
		return api.ErrNotFound
	}
	if mongo.IsDuplicateKeyError(err) {
		return api.ErrCodeTaken
	}
	return err
}
