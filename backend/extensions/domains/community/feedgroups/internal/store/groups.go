package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type Accounts interface {
	UIDs(context.Context, []float64) ([]struct {
		UID  int64
		UUID string
	}, error)
}
type AssetReferences interface {
	Attach(context.Context, string, string, string, string, string) error
	Detach(context.Context, string, string, string, string) error
}
type FeedGroups struct {
	References AssetReferences

	Clock    clock.Source
	Database dbconn.Connection
	Accounts Accounts
	Tx       transaction.Transactor
}

func (g *FeedGroups) collection() *mongo.Collection {
	return dbconn.Database(g.Database).Collection("feed-groups", options.Collection().SetReadPreference(readpref.Primary()))
}
func (g *FeedGroups) GroupAuthors(ctx context.Context, owner, group string) ([]string, error) {
	var row struct {
		Authors []string `bson:"uuidList"`
	}
	err := g.collection().FindOne(ctx, bson.M{"feedGroupUuid": group, "feedGroupCreatorUuid": owner}, options.FindOne().SetProjection(bson.M{"uuidList": 1})).Decode(&row)
	if err == nil && row.Authors == nil {
		return nil, mongo.ErrNoDocuments
	}
	return row.Authors, err
}
func (g *FeedGroups) Create(ctx context.Context, owner, id, name, cover string, uids []float64) error {
	members, err := g.resolveMembers(ctx, uids)
	if err != nil {
		return err
	}
	now := clock.Now(g.Clock).UnixMilli()
	return g.withCover(ctx, owner, id, cover, func(ctx context.Context) error {
		_, err := g.collection().InsertOne(ctx, bson.M{"feedGroupUuid": id, "feedGroupCreatorUuid": owner, "feedGroupName": name, "customCover": cover, "uuidList": members, "isUpdatedAfterReview": true, "editDateTime": now, "createDateTime": now, "__v": 0})
		return err
	})
}
func (g *FeedGroups) List(ctx context.Context, owner string) ([]bson.M, error) {
	fields := bson.M{"feedGroupUuid": 1, "feedGroupName": 1, "feedGroupCreatorUuid": 1, "uuidList": 1, "customCover": 1, "editDateTime": 1, "createDateTime": 1}
	cur, err := g.collection().Find(ctx, bson.M{"feedGroupCreatorUuid": owner}, options.Find().SetProjection(fields))
	if err != nil {
		return nil, err
	}
	rows := []bson.M{}
	err = cur.All(ctx, &rows)
	for _, row := range rows {
		if _, exists := row["uuidList"]; !exists {
			row["uuidList"] = []string{}
		}
	}
	return rows, err
}

func (g *FeedGroups) withCover(ctx context.Context, owner, id, cover string, write func(context.Context) error) error {
	if g.References == nil {
		return write(ctx)
	}
	return g.Tx.Within(ctx, func(tx context.Context) error {
		if err := write(tx); err != nil {
			return err
		}
		return g.References.Attach(tx, owner, "group-cover", "group/"+id, "cover", cover)
	})
}
