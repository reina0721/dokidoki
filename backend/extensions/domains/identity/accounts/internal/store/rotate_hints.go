package store

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"time"
)

func (p *Store) RotateHints(ctx context.Context, newHint func() string) (int64, error) {
	var changed int64
	err := p.tx.Within(ctx, func(tx context.Context) error {
		changed = 0
		cursor, err := p.accounts().Find(tx, bson.M{}, options.Find().SetProjection(bson.M{"_id": 1}))
		if err != nil {
			return err
		}
		defer cursor.Close(tx)
		batch := make([]mongo.WriteModel, 0, 200)
		flush := func() error {
			res, err := p.accounts().BulkWrite(tx, batch)
			if err == nil {
				changed += res.ModifiedCount
				batch = batch[:0]
			}
			return err
		}
		for cursor.Next(tx) {
			var row struct {
				ID any `bson:"_id"`
			}
			if err = cursor.Decode(&row); err != nil {
				return err
			}
			batch = append(batch, mongo.NewUpdateOneModel().SetFilter(bson.M{"_id": row.ID}).SetUpdate(bson.M{"$set": bson.M{"userDataBootstrapHint": newHint(), "editDateTime": time.Now().UnixMilli()}}))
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
	return changed, err
}
