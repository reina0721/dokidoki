package store

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"math"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/list"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func (b *Blocks) List(ctx context.Context, uuid string, q list.BlockListQuery) ([]map[string]any, int64, error) {
	if b.Observer != nil {
		start := time.Now()
		defer func() {
			telemetry.RecordWork(ctx, b.Observer, "page", telemetry.PageWindow(q.Page, q.PageSize, 100), time.Since(start))
		}()
	}
	coll := b.Adapters.Documents(b.DB.Database(), "blocklists")
	own := bson.M{"operatorUUID": uuid, "type": q.Type}
	count, err := coll.CountDocuments(ctx, own)
	if err != nil {
		return nil, 0, err
	}
	pipeline := bson.A{bson.M{"$match": own}, bson.M{"$sort": bson.M{"createDateTime": -1}}}
	if q.Page > 0 && q.PageSize > 0 {
		if q.Page-1 > math.MaxInt64/q.PageSize {
			return nil, 0, errors.New("block list offset exceeds int64")
		}
		pipeline = append(pipeline, bson.M{"$skip": (q.Page - 1) * q.PageSize}, bson.M{"$limit": q.PageSize})
	}
	projection := bson.M{"type": 1, "value": 1, "createDateTime": 1}
	var join bson.M
	switch q.Type {
	case rules.BlockUser, rules.BlockHide:
		join = bson.M{"$lookup": bson.M{"from": b.Profiles.CommunityProfileSourceV1(), "localField": "value", "foreignField": "UUID", "as": "item"}}
		for _, k := range []string{"uid", "username", "userNickname", "avatar"} {
			projection[k] = "$item." + k
		}
	case rules.BlockTag:
		pipeline = append(pipeline, bson.M{"$addFields": bson.M{"tagIdInt": bson.M{"$toInt": "$value"}}})
		projection["tagIdInt"] = 1
	}
	if join != nil {
		pipeline = append(pipeline, join, bson.M{"$unwind": bson.M{"path": "$item", "preserveNullAndEmptyArrays": true}})
	}
	rows, err := b.Adapters.AggregateRows(ctx, coll, append(pipeline, bson.M{"$project": projection}))
	return rows, count, err
}

func (s *Blocks) Page(ctx context.Context, q list.Window) (list.Entries, error) {
	var out list.Entries
	err := s.Tx.Within(ctx, func(tx context.Context) error {
		var err error
		out, err = s.page(tx, q)
		return err
	})
	return out, err
}
func (s *Blocks) page(ctx context.Context, q list.Window) (list.Entries, error) {
	rows, count, err := s.List(ctx, q.Owner, list.BlockListQuery{Type: rules.BlockKind(q.Kind), Page: q.Page, PageSize: q.Size})
	if err != nil {
		return list.Entries{}, err
	}
	out := list.Entries{Count: count}
	if rows != nil {
		out.Items = make([]list.Entry, 0, len(rows))
	}
	var ids []*int32
	for _, row := range rows {
		if q.Kind == string(rules.BlockTag) {
			var id *int32
			if k, ok := row["tagIdInt"].(int32); ok {
				id = &k
			}
			ids = append(ids, id)
		}
		field := func(key string) json.Marshaler {
			value, present := row[key]
			if !present {
				return nil
			}
			raw, err := json.Marshal(value)
			if err != nil {
				return invalidListValue{err}
			}
			return json.RawMessage(raw)
		}
		out.Items = append(out.Items, list.Entry{ID: field("_id"), Avatar: field("avatar"), Created: field("createDateTime"), Tag: field("tag"), Kind: field("type"), UID: field("uid"), Nickname: field("userNickname"), Username: field("username"), Value: field("value")})
	}
	if q.Kind == string(rules.BlockTag) {
		out.Items, err = list.EnrichTags(ctx, s.Tags, out.Items, ids)
	}
	return out, err
}

type invalidListValue struct{ err error }

func (v invalidListValue) MarshalJSON() ([]byte, error) { return nil, v.err }
