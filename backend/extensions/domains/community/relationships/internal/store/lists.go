package store

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/relations"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func (f *Feed) Stats(ctx context.Context, target string) (following, fans int64, err error) {
	sum := func(key string) bson.M {
		return bson.M{"$sum": bson.M{"$cond": bson.A{bson.M{"$eq": bson.A{"$" + key, target}}, 1, 0}}}
	}
	cur, err := f.primary("followings").Aggregate(ctx, bson.A{
		bson.M{"$match": bson.M{"$or": bson.A{bson.M{"followerUuid": target}, bson.M{"followingUuid": target}}}},
		bson.M{"$group": bson.M{"_id": nil, "following": sum("followerUuid"), "fans": sum("followingUuid")}},
	})
	if err != nil {
		return 0, 0, err
	}
	defer cur.Close(ctx)
	if !cur.Next(ctx) {
		return 0, 0, cur.Err()
	}
	var n struct{ Following, Fans int64 }
	err = cur.Decode(&n)
	return n.Following, n.Fans, err
}
func feedPage(ctx context.Context, c *mongo.Collection, match bson.M, stages bson.A) (int64, []relations.Row, error) {
	cur, err := c.Aggregate(ctx, bson.A{bson.M{"$match": match}, bson.M{"$facet": bson.M{"count": bson.A{bson.M{"$count": "n"}}, "rows": stages}}})
	if err != nil {
		return 0, nil, err
	}
	defer cur.Close(ctx)
	if !cur.Next(ctx) {
		return 0, nil, mongo.ErrNoDocuments
	}
	var result struct {
		Count []struct{ N int64 }
		Rows  []map[string]any
	}
	if err := cur.Decode(&result); err != nil {
		return 0, nil, err
	}
	var count int64
	if len(result.Count) > 0 {
		count = result.Count[0].N
	}
	rows := make([]relations.Row, 0, len(result.Rows))
	for _, doc := range result.Rows {
		rows = append(rows, relations.Row{ID: field(doc, "_id"), Avatar: field(doc, "avatar"), Created: field(doc, "followingCreateTime"), UID: field(doc, "uid"), Nickname: field(doc, "userNickname"), Username: field(doc, "username")})
	}
	return count, rows, nil
}

func field(doc map[string]any, key string) json.RawMessage {
	v, exists := doc[key]
	if !exists {
		return nil
	}
	data, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage{0xff}
	} // The HTTP encoder reports an invalid historical value.
	return data
}

func feedOffset(page, size int64) (int64, error) {
	if page <= 0 || size <= 0 || page-1 > math.MaxInt64/size {
		return 0, errors.New("invalid feed page")
	}
	return (page - 1) * size, nil
}

func (f *Feed) List(ctx context.Context, target, viewer, token string, fans bool, page, size int64) (int64, []relations.Row, error) {
	owner, subject, key := "followerUuid", "followingUuid", "follow"
	if fans {
		owner, subject, key = "followingUuid", "followerUuid", "fans"
	}
	ok, err := f.canView(ctx, target, viewer, token, key)
	if err != nil {
		return 0, nil, err
	}
	if !ok {
		return 0, nil, relations.ErrFollowPrivate
	}
	offset, err := feedOffset(page, size)
	if err != nil {
		return 0, nil, err
	}
	fields := bson.M{"followingCreateTime": 1}
	projectFrom(fields, "profile", "uid username userNickname avatar")
	join := bson.M{"$lookup": bson.M{"from": "user-infos", "localField": subject, "foreignField": "UUID", "as": "profile"}}
	if f.Profiles != nil {
		join = f.Profiles.LookupByUUID(subject, "profile")
	}
	steps := bson.A{join,
		bson.M{"$unwind": bson.M{"path": "$profile", "preserveNullAndEmptyArrays": true}}, bson.M{"$sort": bson.M{"followingCreateTime": -1}},
		bson.M{"$skip": offset}, bson.M{"$limit": size}, bson.M{"$project": fields}}
	return feedPage(ctx, f.primary("followings"), bson.M{owner: target}, steps)
}
func projectFrom(fields bson.M, alias, names string) {
	for _, name := range strings.Fields(names) {
		fields[name] = "$" + alias + "." + name
	}
}
