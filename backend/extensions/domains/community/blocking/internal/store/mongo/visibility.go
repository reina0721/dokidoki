package store

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (s *Blocks) BlockRelations(ctx context.Context, viewer, target string, uid int64) (bool, bool, bool, error) {
	state, err := BlockRelations(ctx, s.DB.Database(), viewer, target, uid)
	return state.Blocked, state.ByOther, state.Hidden, err
}
func (s *Blocks) VisitRules(ctx context.Context, uuid string, visit func(string, *string) error) error {
	projection := bson.M{"_id": 0, "type": 1, "value": 1}
	cur, err := s.DB.Database().Collection("blocklists").Find(ctx, bson.M{"operatorUUID": uuid}, options.Find().SetProjection(projection))
	if err != nil {
		return err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var row struct {
			Type  rules.BlockKind `bson:"type"`
			Value *string         `bson:"value"`
		}
		if err := cur.Decode(&row); err != nil {
			return err
		}
		if err := visit(string(row.Type), row.Value); err != nil {
			return err
		}
	}
	return cur.Err()
}
