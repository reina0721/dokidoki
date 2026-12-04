package persistence

import (
	"context"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type ProfileJoins struct{ Detail, Author, Tag string }

func (p ProfileJoins) DetailSource() string { return p.Detail }

func (p ProfileJoins) LookupByUUID(localField, alias string) bson.M {
	return bson.M{"$lookup": bson.M{"from": p.Detail, "localField": localField, "foreignField": "UUID", "as": alias}}
}
func (p ProfileJoins) LookupByUID(localField, alias string) bson.M {
	return bson.M{"$lookup": bson.M{"from": p.Tag, "localField": localField, "foreignField": "uid", "pipeline": bson.A{bson.M{"$replaceWith": "$payload"}}, "as": alias}}
}
func (p ProfileJoins) PendingUploaderLookup() bson.M {
	fields := fields("UUID uid username userNickname avatar userBannerImage signature gender label userBirthday userProfileMarkdown userLinkedAccounts userWebsite isUpdatedAfterReview editOperatorUUID editDateTime createDateTime __v")
	fields["id"] = bson.M{"$toString": "$_id"}
	return bson.M{"$lookup": bson.M{"from": p.Author, "localField": "uploaderId", "foreignField": "uid", "pipeline": bson.A{bson.M{"$limit": 1}, bson.M{"$project": fields}}, "as": "authors"}}
}

type RuleSet = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}

type ContentRules interface {
	ForHint(context.Context, int64, string) (RuleSet, error)
}
type HomePolicy struct {
	Rules    ContentRules
	Incoming string
}

func (p HomePolicy) HomepageFilter(ctx context.Context, uid int64, hint string) (mongo.Pipeline, bson.M, error) {
	facts, err := p.Rules.ForHint(ctx, uid, hint)
	if err != nil || facts.Viewer == "" {
		return nil, nil, err
	}
	return homepageStages(facts, p.Incoming), bson.M{"isBlockedByOther": 1}, nil
}

func homepageStages(r RuleSet, incoming string) mongo.Pipeline {
	const authorField, textField = "uploaderUUID", "title"
	match := bson.M{}
	if len(r.Tags) != 0 {
		match["videoTagList.tagId"] = bson.M{"$nin": r.Tags}
	}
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
			"from": incoming, "let": bson.M{"author": "$" + authorField}, "pipeline": reverse, "as": flag,
		}}},
		bson.D{{Key: "$addFields", Value: bson.M{flag: bson.M{"$gt": bson.A{bson.M{"$size": "$" + flag}, 0}}}}},
	)
}
