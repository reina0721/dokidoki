package store

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (g *FeedGroups) OwnedMembers(ctx context.Context, owner, id string) ([]string, error) {
	var row struct {
		Members []string `bson:"uuidList"`
	}
	err := g.collection().FindOne(ctx, bson.M{"feedGroupCreatorUuid": owner, "feedGroupUuid": id}, options.FindOne().SetProjection(bson.M{"uuidList": 1})).Decode(&row)
	return row.Members, semantic(err)
}
func (g *FeedGroups) ReplaceMembers(ctx context.Context, owner, id string, updated []string, now int64) (*api.Group, error) {
	var row bson.M
	err := g.collection().FindOneAndUpdate(ctx, bson.M{"feedGroupCreatorUuid": owner, "feedGroupUuid": id}, bson.M{"$set": bson.M{"uuidList": updated, "editDateTime": now}}, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&row)
	return project(row), semantic(err)
}
