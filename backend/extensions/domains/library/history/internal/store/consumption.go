package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const collectionConsumptionProgress = "consumption-progress"

type consumptionDoc struct {
	AccountID              string  `bson:"accountId"`
	UID                    int64   `bson:"uid"`
	TargetType             string  `bson:"targetType"`
	TargetID               string  `bson:"targetId"`
	ReadPercent            float64 `bson:"readPercent,omitempty"`
	ParagraphHash          string  `bson:"paragraphHash,omitempty"`
	PositionSeconds        float64 `bson:"positionSeconds,omitempty"`
	DurationSeconds        float64 `bson:"durationSeconds,omitempty"`
	WatchedDurationSeconds float64 `bson:"watchedDurationSeconds,omitempty"`
	Completed              bool    `bson:"completed"`
	Title                  string  `bson:"title,omitempty"`
	DeviceID               string  `bson:"deviceId,omitempty"`
	ClientUpdatedAt        int64   `bson:"clientUpdatedAt"`
	UpdatedAt              int64   `bson:"updatedAt"`
}

func toConsumptionAPI(d consumptionDoc) api.ConsumptionProgress {
	return api.ConsumptionProgress{
		AccountID:              d.AccountID,
		UID:                    d.UID,
		TargetType:             d.TargetType,
		TargetID:               d.TargetID,
		ReadPercent:            d.ReadPercent,
		ParagraphHash:          d.ParagraphHash,
		PositionSeconds:        d.PositionSeconds,
		DurationSeconds:        d.DurationSeconds,
		WatchedDurationSeconds: d.WatchedDurationSeconds,
		Completed:              d.Completed,
		Title:                  d.Title,
		DeviceID:               d.DeviceID,
		ClientUpdatedAt:        d.ClientUpdatedAt,
		UpdatedAt:              d.UpdatedAt,
	}
}

type ConsumptionRepo struct {
	conn docconn.Connection
}

func NewConsumptionRepo(conn docconn.Connection) ConsumptionRepo {
	return ConsumptionRepo{conn: conn}
}

// Sync atomically upserts cross-genre consumption progress while enforcing monotonic
// clientUpdatedAt ordering directly in MongoDB so out-of-order pings never regress state.
func (r ConsumptionRepo) Sync(ctx context.Context, in api.ConsumptionSyncInput) (api.ConsumptionProgress, bool, error) {
	db, err := database(r.conn)
	if err != nil {
		return api.ConsumptionProgress{}, false, err
	}
	col := db.Collection(collectionConsumptionProgress)
	match := bson.M{
		"accountId":  in.AccountID,
		"targetType": in.TargetType,
		"targetId":   in.TargetID,
	}
	isMonotonicNewer := bson.M{
		"$gte": bson.A{
			in.ClientUpdatedAt,
			bson.M{"$ifNull": bson.A{"$clientUpdatedAt", int64(-1)}},
		},
	}
	pick := func(incoming any, field string, fallback any) bson.M {
		return bson.M{
			"$cond": bson.A{
				isMonotonicNewer,
				incoming,
				bson.M{"$ifNull": bson.A{"$" + field, fallback}},
			},
		}
	}
	titleExpr := bson.M{
		"$cond": bson.A{
			bson.M{"$and": bson.A{isMonotonicNewer, bson.M{"$ne": bson.A{in.Title, ""}}}},
			in.Title,
			bson.M{"$ifNull": bson.A{"$title", ""}},
		},
	}
	pipeline := mongo.Pipeline{
		{{Key: "$set", Value: bson.M{
			"accountId":              in.AccountID,
			"uid":                    in.UID,
			"targetType":             in.TargetType,
			"targetId":               in.TargetID,
			"readPercent":            pick(in.ReadPercent, "readPercent", float64(0)),
			"paragraphHash":          pick(in.ParagraphHash, "paragraphHash", ""),
			"positionSeconds":        pick(in.PositionSeconds, "positionSeconds", float64(0)),
			"durationSeconds":        pick(in.DurationSeconds, "durationSeconds", float64(0)),
			"watchedDurationSeconds": pick(in.WatchedDurationSeconds, "watchedDurationSeconds", float64(0)),
			"completed":              pick(in.Completed, "completed", false),
			"title":                  titleExpr,
			"deviceId":               pick(in.DeviceID, "deviceId", ""),
			"clientUpdatedAt":        pick(in.ClientUpdatedAt, "clientUpdatedAt", in.ClientUpdatedAt),
			"updatedAt":              pick(in.UpdatedAt, "updatedAt", in.UpdatedAt),
		}}},
	}

	var doc consumptionDoc
	opts := options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)
	err = col.FindOneAndUpdate(ctx, match, pipeline, opts).Decode(&doc)
	if mongo.IsDuplicateKeyError(err) {
		err = col.FindOneAndUpdate(ctx, match, pipeline, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&doc)
	}
	if err != nil {
		return api.ConsumptionProgress{}, false, err
	}
	accepted := doc.ClientUpdatedAt == in.ClientUpdatedAt && doc.UpdatedAt == in.UpdatedAt
	return toConsumptionAPI(doc), accepted, nil
}

func (r ConsumptionRepo) Get(ctx context.Context, accountID, targetType, targetID string) (api.ConsumptionProgress, bool, error) {
	db, err := database(r.conn)
	if err != nil {
		return api.ConsumptionProgress{}, false, err
	}
	var doc consumptionDoc
	err = db.Collection(collectionConsumptionProgress).FindOne(ctx, bson.M{
		"accountId":  accountID,
		"targetType": targetType,
		"targetId":   targetID,
	}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.ConsumptionProgress{}, false, nil
	}
	if err != nil {
		return api.ConsumptionProgress{}, false, err
	}
	return toConsumptionAPI(doc), true, nil
}

func (r ConsumptionRepo) List(ctx context.Context, q api.ConsumptionListQuery) ([]api.ConsumptionProgress, int64, error) {
	db, err := database(r.conn)
	if err != nil {
		return nil, 0, err
	}
	col := db.Collection(collectionConsumptionProgress)
	filter := bson.M{"accountId": q.AccountID}
	if q.TargetType != "" {
		filter["targetType"] = q.TargetType
	}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.ConsumptionProgress{}, 0, nil
	}
	skip := int64((q.Page - 1) * q.PageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "updatedAt", Value: -1}, {Key: "targetId", Value: 1}}).
		SetSkip(skip).
		SetLimit(int64(q.PageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = cur.Close(ctx) // Consumption list cursor drained or errored; close error cannot alter decoded entries.
	}()
	var docs []consumptionDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.ConsumptionProgress, 0, len(docs))
	for _, d := range docs {
		out = append(out, toConsumptionAPI(d))
	}
	return out, total, nil
}
