package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (s Store) Report() maintenance.Retention {
	return maintenance.Retention{ID: "assets", Version: 1, Explicit: true, Count: s.count}
}

// Each bounded aggregation groups only our fixed vocabulary. No client-supplied
// URL, owner, object name, or provider credential appears in an operator report.
func (s Store) count(ctx context.Context, asOf time.Time) ([]maintenance.Tally, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	var facts []maintenance.Tally
	for _, q := range []struct {
		col, field string
		labels     []string
	}{
		{reservations, "status", []string{"reserved", "issued", "issuing-unknown"}},
		{references, "source", []string{"pending", "default", "external", "historical", "ownership-mismatch"}},
		{reservations, "correlation", []string{"unknown"}},
		{references, "entityStage", []string{"approved", "archived"}},
	} {
		counts := map[string]int64{}
		for _, k := range q.labels {
			counts[k] = 0
		}
		cur, err := db.Collection(q.col).Aggregate(ctx, bson.A{bson.M{"$match": bson.M{q.field: bson.M{"$in": q.labels}}}, bson.M{"$group": bson.M{"_id": "$" + q.field, "n": bson.M{"$sum": 1}}}})
		if err != nil {
			return nil, err
		}
		var rows []struct {
			Key   string `bson:"_id"`
			Count int64  `bson:"n"`
		}
		if err = cur.All(ctx, &rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			counts[row.Key] = row.Count
		}
		for _, label := range q.labels {
			facts = append(facts, maintenance.Tally{Group: q.col, Class: label, Count: counts[label]})
		}
	}
	n, err := db.Collection(reservations).CountDocuments(ctx, bson.M{"expiresAt": bson.M{"$lte": asOf}})
	if err != nil {
		return nil, err
	}
	facts = append(facts, maintenance.Tally{Group: reservations, Class: "past-ticket-expiry", Count: n})
	var oldest struct {
		Created time.Time `bson:"createdAt"`
	}
	find := options.FindOne().SetProjection(bson.M{"createdAt": 1, "_id": 0}).SetSort(bson.D{{Key: "createdAt", Value: 1}})
	err = db.Collection(reservations).FindOne(ctx, bson.M{"status": bson.M{"$in": bson.A{"reserved", "issuing-unknown"}}, "createdAt": bson.M{"$type": "date"}}, find).Decode(&oldest)
	var seconds int64
	if err == nil {
		seconds = max(0, int64(asOf.Sub(oldest.Created)/time.Second))
	} else if !errors.Is(err, mongo.ErrNoDocuments) {
		return nil, err
	}
	return append(facts, maintenance.Tally{Group: reservations, Class: "oldest-pending-age-seconds", Count: seconds}), nil
}

func (s Store) Inventory(sources []media.Source) maintenance.Retention {
	ordered := slices.Clone(sources)
	slices.SortFunc(ordered, func(a, b media.Source) int { return strings.Compare(a.ID, b.ID) })
	report := s.Report()
	report.Count = func(ctx context.Context, asOf time.Time) ([]maintenance.Tally, error) {
		facts, err := s.count(ctx, asOf)
		if err != nil {
			return nil, err
		}
		for _, source := range ordered {
			if source.Reader == nil {
				continue
			}
			missing, scanned, err := scanInventory(ctx, source.Reader, s.untracked)
			if err != nil {
				return nil, err
			}
			facts = append(facts, maintenance.Tally{Group: source.ID, Class: "untracked", Count: missing}, maintenance.Tally{Group: source.ID, Class: "scanned-slots", Count: scanned})
		}
		return facts, nil
	}
	return report
}

func scanInventory(ctx context.Context, source media.Reader, check func(context.Context, []media.Use) (int64, error)) (int64, int64, error) {
	var scanned, missing int64
	var failure error
	err := source.AssetUses(ctx, media.MaxPage, func(page media.Page) error {
		if failure != nil {
			return failure
		}
		if failure = ctx.Err(); failure != nil {
			return failure
		}
		if len(page.Uses) == 0 || len(page.Uses) > media.MaxPage || page.Offset != uint64(scanned) {
			failure = errors.New("asset inventory reader repeated or skipped a page")
			return failure
		}
		var count int64
		count, failure = check(ctx, page.Uses)
		if failure != nil {
			return failure
		}
		scanned += int64(len(page.Uses))
		missing += count
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	if failure != nil {
		return 0, 0, failure
	}
	if err = ctx.Err(); err != nil {
		return 0, 0, err
	}
	return missing, scanned, nil
}

func (s Store) untracked(ctx context.Context, uses []media.Use) (int64, error) {
	type key struct{ Entity, Slot string }
	keys := make(bson.A, 0, len(uses))
	for _, u := range uses {
		keys = append(keys, bson.D{{Key: "entity", Value: u.Entity}, {Key: "slot", Value: u.Slot}})
	}
	db, err := s.database()
	if err != nil {
		return 0, err
	}
	cursor, err := db.Collection(references).Find(ctx, bson.M{"_id": bson.M{"$in": keys}}, options.Find().SetProjection(bson.M{"asset": 1}))
	if err != nil {
		return 0, err
	}
	defer cursor.Close(ctx)
	known := make(map[key]string, len(uses))
	for cursor.Next(ctx) {
		var row struct {
			ID    key    `bson:"_id"`
			Asset string `bson:"asset"`
		}
		if err := cursor.Decode(&row); err != nil {
			return 0, err
		}
		known[row.ID] = row.Asset
	}
	if err = cursor.Err(); err != nil {
		return 0, err
	}
	var count int64
	for _, u := range uses {
		if fingerprint, ok := known[key{u.Entity, u.Slot}]; !ok || fingerprint != u.Fingerprint {
			count++
		}
	}
	return count, nil
}
