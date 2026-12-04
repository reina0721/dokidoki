package persistence

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"strings"
)

type RuleSet = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}
type Policy interface {
	ForSession(context.Context, string, string) (RuleSet, error)
}

func contentStages(r RuleSet, incoming Incoming) (mongo.Pipeline, bson.M) {
	if r.Viewer == "" {
		return nil, nil
	}
	const authorField = "UUID"
	const textField = "text"
	match := bson.M{}
	if len(r.Authors) != 0 {
		match[authorField] = bson.M{"$nin": r.Authors}
	}
	if len(r.Keywords) != 0 {
		match[textField] = bson.M{"$not": bson.M{"$regex": strings.Join(r.Keywords, "|"), "$options": "i"}}
	}
	if len(r.Expressions) != 0 {
		patterns := make(bson.A, 0, len(r.Expressions))
		for _, pattern := range r.Expressions {
			patterns = append(patterns, bson.M{textField: bson.M{"$regex": pattern, "$options": "i"}})
		}
		match["$nor"] = patterns
	}
	var out mongo.Pipeline
	if len(match) != 0 {
		out = append(out, bson.D{{Key: "$match", Value: match}})
	}
	// Joining only the incoming block for this viewer bounds the intermediate
	// result even for authors with many rules. Incoming hides have no effect.
	const flag = "isBlockedByOther"
	reverse := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"value": r.Viewer,
			"$expr": bson.M{"$eq": bson.A{"$operatorUUID", "$$author"}}}}},
		{{Key: "$limit", Value: 1}},
		{{Key: "$project", Value: bson.M{"_id": 1}}},
	}
	return append(out,
		bson.D{{Key: "$lookup", Value: bson.M{
			"from": incoming.IncomingBlockSourceV1(), "let": bson.M{"author": "$" + authorField}, "pipeline": reverse, "as": flag,
		}}},
		bson.D{{Key: "$addFields", Value: bson.M{flag: bson.M{"$gt": bson.A{bson.M{"$size": "$" + flag}, 0}}}}},
	), bson.M{flag: 1}
}
