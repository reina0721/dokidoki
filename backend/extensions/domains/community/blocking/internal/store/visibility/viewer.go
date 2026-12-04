package visibility

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// FactsForAccount loads active block rules directly for a verified accountID.
func FactsForAccount(ctx context.Context, db *mongo.Database, accountID string, observer telemetry.Observer) (api.RuleSet, error) {
	if accountID == "" {
		return api.RuleSet{}, nil
	}
	var active rules.Stored
	outcome := "unknown"
	if observer != nil {
		start := time.Now()
		defer func() { telemetry.RecordWork(ctx, observer, "stored_regex", outcome, time.Since(start)) }()
	}
	projection := bson.M{"_id": 0, "type": 1, "value": 1}
	cur, err := db.Collection("blocklists").Find(ctx, bson.M{"operatorUUID": accountID}, options.Find().SetProjection(projection))
	if err != nil {
		return api.RuleSet{}, err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var row struct {
			Type  rules.BlockKind `bson:"type"`
			Value *string         `bson:"value"`
		}
		if err := cur.Decode(&row); err != nil {
			return api.RuleSet{}, err
		}
		if err := active.Add(row.Type, row.Value); err != nil {
			return api.RuleSet{}, err
		}
	}
	if err := cur.Err(); err != nil {
		return api.RuleSet{}, err
	}
	if observer != nil {
		outcome = active.RegexWork()
	}
	return active.Facts(accountID), nil
}
