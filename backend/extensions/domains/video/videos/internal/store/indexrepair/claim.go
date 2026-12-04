package indexrepair

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexstate"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Claim = indexstate.Claim

func (l *Ledger) Claim(ctx context.Context) (Claim, bool, error) {
	db, err := l.database()
	if err != nil {
		return Claim{}, false, err
	}
	due := bson.M{"_id": bson.M{"$gt": int64(0), "$lte": maxID}, "state": bson.M{"$in": bson.A{"waiting", "running"}}, "dueAt": bson.M{"$type": "date"}, "$expr": bson.M{"$lte": bson.A{"$dueAt", "$$NOW"}}}
	exhausted := bson.M{"$gte": bson.A{"$attempts", l.cfg.MaxAttempts}}
	choose := func(over, otherwise any) bson.M { return bson.M{"$cond": bson.A{exhausted, over, otherwise}} }
	pipeline := bson.A{bson.M{"$set": bson.M{
		"dirty": true,
		"state": choose("manual", "running"), "token": choose(bson.NilObjectID, bson.NewObjectID()),
		"attempts": choose("$attempts", bson.M{"$add": bson.A{"$attempts", 1}}),
		"dueAt":    choose(nil, after(l.cfg.Lease)), "reason": choose("expired", ""),
	}}}
	var r record
	err = db.Collection(WorkCollection).FindOneAndUpdate(independent(ctx), due, pipeline, options.FindOneAndUpdate().SetSort(bson.D{{Key: "dueAt", Value: 1}, {Key: "_id", Value: 1}}).SetReturnDocument(options.After)).Decode(&r)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return Claim{}, false, nil
	}
	if err != nil {
		return Claim{}, false, err
	}
	if r.State == "manual" {
		return Claim{}, false, nil
	}
	return Claim{ID: r.ID, Generation: r.Generation, Token: r.Token.Hex(), Attempts: r.Attempts}, true, nil
}

func owned(c Claim) bson.M {
	token, err := bson.ObjectIDFromHex(c.Token)
	if err != nil {
		return bson.M{"$expr": false}
	}
	return bson.M{"_id": c.ID, "generation": c.Generation, "state": "running", "token": token, "attempts": c.Attempts, "$expr": bson.M{"$gt": bson.A{"$dueAt", "$$NOW"}}}
}

func (l *Ledger) Owns(ctx context.Context, c Claim) (bool, error) {
	db, err := l.database()
	if err != nil {
		return false, err
	}
	err = db.Collection(WorkCollection).FindOne(independent(ctx), owned(c), options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	return err == nil, err
}
func (l *Ledger) Finish(ctx context.Context, c Claim) (bool, error) {
	return l.transition(ctx, owned(c), clean())
}

func failureClasses() []string {
	return []string{"upstream", "timeout", "canceled", "database", "uncertain"}
}

func reasonClass(s string) string {
	if slices.Contains(failureClasses(), s) {
		return s
	}
	return "unknown"
}
func (l *Ledger) delay(attempts int) time.Duration {
	d := min(l.cfg.Backoff, l.cfg.MaxBackoff)
	for i := 1; i < attempts && d < l.cfg.MaxBackoff; i++ {
		if d > l.cfg.MaxBackoff/2 {
			return l.cfg.MaxBackoff
		}
		d *= 2
	}
	return d
}
func (l *Ledger) Fail(ctx context.Context, c Claim, reason string) (bool, error) {
	next := bson.M{"state": "waiting", "dueAt": after(l.delay(c.Attempts)), "waitingSince": "$$NOW", "reason": reasonClass(reason), "token": bson.NilObjectID}
	if c.Attempts >= l.cfg.MaxAttempts {
		next["state"] = "manual"
		next["dueAt"] = nil
	}
	return l.transition(ctx, owned(c), next)
}

type Stats = indexstate.Stats

func (l *Ledger) Stats(ctx context.Context) (Stats, error) {
	db, err := l.database()
	if err != nil {
		return Stats{}, err
	}
	cur, err := db.Collection(WorkCollection).Aggregate(independent(ctx), bson.A{bson.M{"$group": bson.M{"_id": "$state", "count": bson.M{"$sum": 1}, "oldest": bson.M{"$min": "$waitingSince"}}}})
	if err != nil {
		return Stats{}, err
	}
	var rows []struct {
		State  string `bson:"_id"`
		Count  int64
		Oldest time.Time
	}
	if err := cur.All(ctx, &rows); err != nil {
		return Stats{}, err
	}
	var stats Stats
	for _, r := range rows {
		switch r.State {
		case "waiting":
			stats.Waiting, stats.OldestWaiting = r.Count, r.Oldest
		case "running":
			stats.Running = r.Count
		case "manual":
			stats.Manual = r.Count
		case "clean":
			stats.Clean = r.Count
		default:
			return Stats{}, errors.New("unexpected video index repair state")
		}
	}
	return stats, nil
}
