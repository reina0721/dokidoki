package visibility

import (
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func (r *contentBlockRules) stages(source BlockFilterSource, uuid string) mongo.Pipeline {
	authorField, textField := "UUID", "text"
	match := bson.M{}
	if source == BlockHomepage {
		authorField, textField = "uploaderUUID", "title"
		if len(r.tags) != 0 {
			match["videoTagList.tagId"] = bson.M{"$nin": r.tags}
		}
	}
	if len(r.authors) != 0 {
		match[authorField] = bson.M{"$nin": r.authors}
	}
	if len(r.keywords) != 0 {
		match[textField] = bson.M{"$not": bson.M{"$regex": strings.Join(r.keywords, "|"), "$options": "i"}}
	}
	if len(r.regexes) != 0 {
		patterns := make(bson.A, 0, len(r.regexes))
		for _, pattern := range r.regexes {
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
		{{Key: "$match", Value: bson.M{"type": "block", "value": uuid,
			"$expr": bson.M{"$eq": bson.A{"$operatorUUID", "$$author"}}}}},
		{{Key: "$limit", Value: 1}},
		{{Key: "$project", Value: bson.M{"_id": 1}}},
	}
	return append(out,
		bson.D{{Key: "$lookup", Value: bson.M{
			"from": "blocklists", "let": bson.M{"author": "$" + authorField}, "pipeline": reverse, "as": flag,
		}}},
		bson.D{{Key: "$addFields", Value: bson.M{flag: bson.M{"$gt": bson.A{bson.M{"$size": "$" + flag}, 0}}}}},
	)
}
