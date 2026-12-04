package mongoassets

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const completions = "media-asset-completions"

func (s Store) RecordCompletion(ctx context.Context, c media.Completion) error {
	if !api.ValidCompletion(c) {
		return api.ErrCompletion
	}
	db, err := s.writer(ctx)
	if err != nil {
		return err
	}
	id, object, playback := media.Fingerprint(c.ReservationID), media.Fingerprint(c.Object), media.Fingerprint(c.Playback)
	reservation := bson.M{"_id": id, "generation": int64(1), "owner": c.Owner, "purpose": c.Purpose, "$and": bson.A{
		bson.M{"$or": bson.A{bson.M{"declaredBytes": nil}, bson.M{"declaredBytes": c.Bytes}}},
		bson.M{"$or": bson.A{bson.M{"completedObject": bson.M{"$exists": false}}, bson.M{"completedObject": object, "completedPlayback": playback, "completedVersion": c.Version, "completedBytes": c.Bytes}}},
	}}
	updated, err := db.Collection(reservations).UpdateOne(ctx, reservation, bson.M{"$set": bson.M{"correlation": "verified", "completedObject": object, "completedPlayback": playback, "completedVersion": c.Version, "completedBytes": c.Bytes}})
	if err != nil {
		return err
	}
	if updated.MatchedCount != 1 {
		return api.ErrCompletion
	}
	for _, key := range []string{object, playback} {
		evidence := bson.M{"_id": key, "object": object, "playback": playback, "reservation": id, "version": c.Version, "bytes": c.Bytes, "owner": c.Owner, "purpose": c.Purpose, "generation": int64(1)}
		_, err = db.Collection(completions).UpdateOne(ctx, evidence, bson.M{"$setOnInsert": evidence}, options.UpdateOne().SetUpsert(true))
		if mongo.IsDuplicateKeyError(err) {
			return errors.Join(api.ErrCompletion, err)
		}
		if err != nil {
			return err
		}
	}
	refs := db.Collection(references)
	for _, kind := range []struct {
		owner  any
		source string
	}{{c.Owner, "pending"}, {bson.M{"$ne": c.Owner}, "ownership-mismatch"}} {
		_, err = refs.UpdateMany(ctx, bson.M{"purpose": c.Purpose, "asset": bson.M{"$in": bson.A{object, playback}}, "owner": kind.owner}, bson.M{"$set": bson.M{"source": kind.source, "generation": int64(1)}})
		if err != nil {
			return err
		}
	}
	return nil
}
