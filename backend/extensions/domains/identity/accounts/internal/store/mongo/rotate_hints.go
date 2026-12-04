package store

import (
	"bytes"
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (p *Store) RotateHints(ctx context.Context, newHint func() string) (int64, error) {
	return p.RotateHintsWith(ctx, func() (string, error) { return newHint(), nil }, nil)
}

// RotateHintsWith aborts the complete transaction if any generation fails.
func (p *Store) RotateHintsWith(ctx context.Context, newHint func() (string, error), wall clock.Source) (int64, error) {
	const batchSize = 200
	accounts := p.accounts()
	var changed int64
	err := p.tx.Within(ctx, func(tx context.Context) error {
		changed = 0
		cursor, err := accounts.Find(tx, bson.D{}, options.Find().
			SetProjection(bson.D{{Key: "_id", Value: 1}}).
			SetSort(bson.D{{Key: "_id", Value: 1}}).SetBatchSize(batchSize))
		if err != nil {
			return err
		}
		defer cursor.Close(tx)
		batch := make([]mongo.WriteModel, 0, batchSize)
		flush := func() error {
			res, err := accounts.BulkWrite(tx, batch)
			if err == nil {
				changed += res.ModifiedCount
				batch = batch[:0]
			}
			return err
		}
		for cursor.Next(tx) {
			if err := tx.Err(); err != nil {
				return err
			}
			id, err := cursor.Current.LookupErr("_id")
			if err != nil {
				return err
			}
			// A queued update can outlive the current cursor batch.
			id.Value = bytes.Clone(id.Value)
			hint, err := newHint()
			if err != nil {
				return err
			}
			changes := bson.D{{Key: "userDataBootstrapHint", Value: hint}, {Key: "editDateTime", Value: clock.Now(wall).UnixMilli()}}
			model := mongo.NewUpdateOneModel().SetFilter(bson.D{{Key: "_id", Value: id}}).SetUpdate(bson.D{{Key: "$set", Value: changes}})
			batch = append(batch, model)
			if len(batch) == cap(batch) {
				if err = flush(); err != nil {
					return err
				}
			}
		}
		if err = cursor.Err(); err != nil {
			return err
		}
		if len(batch) > 0 {
			return flush()
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return changed, nil
}
