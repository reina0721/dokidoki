package maintenance

import (
	"context"
	"errors"
	"maps"
	"regexp"
	"slices"
	"time"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Reports struct{ catalog[port.Retention] }

func (*Reports) Identity(r port.Retention) string { return r.ID }
func (s *Reports) AddReport(r port.Retention) error {
	if !r.Valid() {
		return errors.New("invalid retention report")
	}
	r.Views = slices.Clone(r.Views)
	return s.add(r.ID, r)
}

var className = regexp.MustCompile(`^[a-z][A-Za-z0-9]{0,63}$`)
var errReport = errors.New("retention report view unavailable")

func retention(ctx context.Context, db *mongo.Database, reports []port.Retention, asOf time.Time) ([]port.Count, error) {
	all := []port.Count{}
	for _, r := range reports {
		for _, view := range r.Views {
			counts, err := countView(ctx, db, r.ID, view, asOf)
			if err != nil {
				return nil, err
			}
			all = append(all, counts...)
		}
	}
	return all, nil
}

func countView(ctx context.Context, db *mongo.Database, owner string, v port.RetentionView, asOf time.Time) ([]port.Count, error) {
	// With nameOnly+authorizedCollections a find-only view identity can verify
	// the installed namespace without learning the underlying catalog.
	cur, err := db.ListCollections(ctx, bson.M{"name": v.Name}, options.ListCollections().SetNameOnly(true).SetAuthorizedCollections(true))
	if err != nil {
		return nil, err
	}
	var names []struct{ Type string }
	if err = cur.All(ctx, &names); err != nil {
		return nil, err
	}
	if len(names) != 1 || names[0].Type != "view" {
		return nil, errReport
	}
	exprs := v.Counts(asOf)
	if len(exprs) == 0 || len(exprs) > 32 {
		return nil, errReport
	}
	classes := slices.Sorted(maps.Keys(exprs))
	group := bson.D{{Key: "_id", Value: nil}}
	for _, name := range classes {
		if !className.MatchString(name) {
			return nil, errReport
		}
		group = append(group, bson.E{Key: name, Value: bson.M{"$sum": bson.M{"$cond": bson.A{exprs[name], int64(1), int64(0)}}}})
	}
	cursor, err := db.Collection(v.Name).Aggregate(ctx, bson.A{bson.M{"$group": group}}, options.Aggregate().SetAllowDiskUse(false))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var row bson.Raw
	if cursor.Next(ctx) {
		row = cursor.Current
	}
	result := make([]port.Count, 0, len(classes))
	for _, name := range classes {
		var n int64
		if row != nil {
			value, ok := row.Lookup(name).AsInt64OK()
			if !ok || value < 0 {
				return nil, errReport
			}
			n = value
		}
		result = append(result, port.Count{Owner: owner, View: v.Name, Class: name, Count: n})
	}
	return result, cursor.Err()
}
