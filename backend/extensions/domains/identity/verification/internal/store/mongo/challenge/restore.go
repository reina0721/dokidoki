package challenge

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func restoreGeneration(col *mongo.Collection, match bson.M, raw bson.Raw) func(context.Context) (bool, error) {
	return func(repair context.Context) (bool, error) {
		if raw == nil {
			r, err := col.DeleteOne(repair, match)
			return err == nil && r.DeletedCount == 1, err
		}
		r, err := col.ReplaceOne(repair, match, raw)
		return err == nil && r.MatchedCount == 1, err
	}
}

// Capture only fields this reservation overwrites. Missing BSON keys remain
// absent and unknown legacy fields stay in place on the challenge itself.
func beforeImage(raw bson.Raw, fields bson.M) bson.M {
	if raw == nil {
		return bson.M{"existed": false}
	}
	prior := bson.M{}
	for name := range fields {
		v := raw.Lookup(name)
		if v.Type != 0 {
			prior[name] = v
		}
	}
	return bson.M{"existed": true, "fields": prior}
}
