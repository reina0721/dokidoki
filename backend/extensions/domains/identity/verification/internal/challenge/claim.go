package challenge

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Challenges struct {
	DB store.Database
	Tx transaction.Transactor
}

// claim increments the counter and returns the same document used to authorize the attempt.
func Claim(ctx context.Context, c *mongo.Collection, where bson.M, countField, timeField string, reset bson.M, now int64, max int, out any) error {
	count := bson.M{"$cond": bson.A{reset, 0, bson.M{"$ifNull": bson.A{"$" + countField, 0}}}}
	where["$expr"] = bson.M{"$lt": bson.A{count, max}}
	updates := mongo.Pipeline{bson.D{{Key: "$set", Value: bson.M{countField: bson.M{"$add": bson.A{count, 1}}, timeField: now}}}}
	return c.FindOneAndUpdate(ctx, where, updates, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(out)
}

func (s *Challenges) challenges(bound bool) (*mongo.Collection, string) {
	if bound {
		return store.Primary(s.DB, "general-2fa-email-verification-codes"), "uuid"
	}
	return store.Primary(s.DB, "general-email-verification-codes"), "emailLowerCase"
}

func localDayStart(now time.Time) int64 {
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, now.Location()).UnixMilli()
}

func (s *Challenges) ClaimEmail(ctx context.Context, bound bool, owner, purpose string, now time.Time, max int, ttl time.Duration) (store.EmailChallenge, error) {
	col, key := s.challenges(bound)
	where := bson.M{key: owner, "exclusive": purpose, "used": false, "verificationCreatedDate": bson.M{"$gte": now.Add(-ttl).UnixMilli()}}
	reset := bson.M{"$lt": bson.A{bson.M{"$ifNull": bson.A{"$lastVerifierAttemptDate", "$verificationCreatedDate"}}, localDayStart(now)}}
	var challenge store.EmailChallenge
	err := Claim(ctx, col, where, "totalVerifierTimesToday", "lastVerifierAttemptDate", reset, now.UnixMilli(), max, &challenge)
	return challenge, err
}
