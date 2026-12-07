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

const collectionPlaybackProgress = "playback-progress"

type ProgressRepo struct {
	conn docconn.Connection
}

func NewProgressRepo(conn docconn.Connection) ProgressRepo {
	return ProgressRepo{conn: conn}
}

type partProgressDoc struct {
	PartID          string  `bson:"partId"`
	PositionSeconds float64 `bson:"positionSeconds"`
	DurationSeconds float64 `bson:"durationSeconds"`
	Completed       bool    `bson:"completed"`
	DeviceID        string  `bson:"deviceId,omitempty"`
	ClientUpdatedAt int64   `bson:"clientUpdatedAt"`
	UpdatedAt       int64   `bson:"updatedAt"`
}

type playbackProgressDoc struct {
	AccountID  string                     `bson:"accountId"`
	UID        int64                      `bson:"uid"`
	VideoUUID  string                     `bson:"videoUuid"`
	VideoID    int64                      `bson:"videoId,omitempty"`
	LastPartID string                     `bson:"lastPartId"`
	Parts      map[string]partProgressDoc `bson:"parts"`
	UpdatedAt  int64                      `bson:"updatedAt"`
}

func toPlaybackProgressAPI(d playbackProgressDoc) api.PlaybackProgress {
	parts := make(map[string]api.PartProgress, len(d.Parts))
	for k, v := range d.Parts {
		parts[k] = api.PartProgress{
			PartID:          v.PartID,
			PositionSeconds: v.PositionSeconds,
			DurationSeconds: v.DurationSeconds,
			Completed:       v.Completed,
			DeviceID:        v.DeviceID,
			ClientUpdatedAt: v.ClientUpdatedAt,
			UpdatedAt:       v.UpdatedAt,
		}
	}
	return api.PlaybackProgress{
		AccountID:  d.AccountID,
		UID:        d.UID,
		VideoUUID:  d.VideoUUID,
		VideoID:    d.VideoID,
		LastPartID: d.LastPartID,
		Parts:      parts,
		UpdatedAt:  d.UpdatedAt,
	}
}

// UpsertProgressBatch atomically persists coalesced playback progress items while enforcing the
// monotonic clientUpdatedAt guard directly in MongoDB so stale out-of-order pings never overwrite newer state.
func (r ProgressRepo) UpsertProgressBatch(ctx context.Context, items []api.ProgressSyncInput) error {
	if len(items) == 0 {
		return nil
	}
	db, err := database(r.conn)
	if err != nil {
		return err
	}
	col := db.Collection(collectionPlaybackProgress)
	for _, item := range items {
		if err := upsertOneProgress(ctx, col, item); err != nil {
			return err
		}
	}
	return nil
}

func upsertOneProgress(ctx context.Context, col *mongo.Collection, in api.ProgressSyncInput) error {
	match := bson.M{
		"accountId": in.AccountID,
		"videoUuid": in.VideoUUID,
	}
	partPath := "parts." + in.PartID
	partClientTsExpr := "$" + partPath + ".clientUpdatedAt"
	newPart := bson.M{
		"partId":          in.PartID,
		"positionSeconds": in.PositionSeconds,
		"durationSeconds": in.DurationSeconds,
		"completed":       in.Completed,
		"deviceId":        in.DeviceID,
		"clientUpdatedAt": in.ClientUpdatedAt,
		"updatedAt":       in.UpdatedAt,
	}

	isMonotonicNewer := bson.M{
		"$gte": bson.A{
			in.ClientUpdatedAt,
			bson.M{"$ifNull": bson.A{partClientTsExpr, int64(-1)}},
		},
	}
	isLatestForVideo := bson.M{
		"$and": bson.A{
			isMonotonicNewer,
			bson.M{"$gte": bson.A{in.UpdatedAt, bson.M{"$ifNull": bson.A{"$updatedAt", int64(0)}}}},
		},
	}

	pipeline := mongo.Pipeline{
		{{Key: "$set", Value: bson.M{
			"uid": in.UID,
			"videoId": bson.M{
				"$cond": bson.A{
					bson.M{"$gt": bson.A{in.VideoID, int64(0)}},
					in.VideoID,
					bson.M{"$ifNull": bson.A{"$videoId", int64(0)}},
				},
			},
			"parts": bson.M{"$ifNull": bson.A{"$parts", bson.M{}}},
		}}},
		{{Key: "$set", Value: bson.M{
			partPath: bson.M{
				"$cond": bson.A{
					isMonotonicNewer,
					newPart,
					"$" + partPath,
				},
			},
			"lastPartId": bson.M{
				"$cond": bson.A{
					isLatestForVideo,
					in.PartID,
					bson.M{"$ifNull": bson.A{"$lastPartId", in.PartID}},
				},
			},
			"updatedAt": bson.M{
				"$cond": bson.A{
					isLatestForVideo,
					in.UpdatedAt,
					bson.M{"$ifNull": bson.A{"$updatedAt", in.UpdatedAt}},
				},
			},
		}}},
	}

	_, err := col.UpdateOne(ctx, match, pipeline, options.UpdateOne().SetUpsert(true))
	if mongo.IsDuplicateKeyError(err) {
		_, err = col.UpdateOne(ctx, match, pipeline)
	}
	return err
}

func (r ProgressRepo) GetProgress(ctx context.Context, accountID, videoUUID string) (api.PlaybackProgress, bool, error) {
	db, err := database(r.conn)
	if err != nil {
		return api.PlaybackProgress{}, false, err
	}
	var doc playbackProgressDoc
	err = db.Collection(collectionPlaybackProgress).FindOne(ctx, bson.M{
		"accountId": accountID,
		"videoUuid": videoUUID,
	}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.PlaybackProgress{}, false, nil
	}
	if err != nil {
		return api.PlaybackProgress{}, false, err
	}
	return toPlaybackProgressAPI(doc), true, nil
}

func (r ProgressRepo) ListProgress(ctx context.Context, accountID string, page, pageSize int) ([]api.PlaybackProgress, int64, error) {
	db, err := database(r.conn)
	if err != nil {
		return nil, 0, err
	}
	col := db.Collection(collectionPlaybackProgress)
	filter := bson.M{"accountId": accountID}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.PlaybackProgress{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "updatedAt", Value: -1}, {Key: "videoUuid", Value: 1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = cur.Close(ctx) // Cursor drained or errored; close error cannot alter decoded progress rows.
	}()
	var docs []playbackProgressDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.PlaybackProgress, 0, len(docs))
	for _, d := range docs {
		out = append(out, toPlaybackProgressAPI(d))
	}
	return out, total, nil
}
