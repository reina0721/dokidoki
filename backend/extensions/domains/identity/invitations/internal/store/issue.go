package store

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var (
	ErrOriginDenied       = errors.New("invitation origin denied")
	ErrNewAccountCooldown = errors.New("account too new")
	ErrInvitationCooldown = errors.New("recent invitation")
)

func (s *Store) CreateInvitation(ctx context.Context, uid int64, token, code string, now int64, allowed func() bool) (Invitation, error) {
	var invite Invitation
	err := s.Tx.Within(ctx, func(tx context.Context) error {
		// Writing the issuer serializes concurrent weekly quota checks across application replicas.
		issuer, created, restore, err := s.Issuer.LockIssuer(tx, uid, token)
		if err != nil {
			return err
		}
		if allowed != nil && !allowed() {
			return ErrOriginDenied
		}
		cutoff := now - (7 * 24 * time.Hour).Milliseconds()
		if created > cutoff {
			return ErrNewAccountCooldown
		}
		recent := s.Database.Database().Collection(invitations).FindOne(tx, bson.M{"creatorUid": uid, "generationDateTime": bson.M{"$gt": cutoff}},
			options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
		if recent == nil {
			return ErrInvitationCooldown
		}
		if !errors.Is(recent, mongo.ErrNoDocuments) {
			return recent
		}
		invite = Invitation{CreatorUID: uid, CreatorUUID: issuer, Code: code, Generated: now, Edited: now, Created: now}
		if _, err = s.Database.Database().Collection(invitations).InsertOne(tx, invite); err != nil {
			return err
		}
		return restore()
	})
	return invite, err
}
