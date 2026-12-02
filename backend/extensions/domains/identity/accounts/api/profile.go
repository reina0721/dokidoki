package api

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// ProfileProjection is the native account side of the existing profile joins.
type ProfileProjection interface {
	ProfileSourceCollection() string
	SelfProfileSource(string, string) (mongo.Pipeline, bson.M)
	BootstrapProfileSource(int64, string) (mongo.Pipeline, bson.M)
	ReviewProfileSource(bool) (mongo.Pipeline, bson.M)
	LookupPublicProfile(context.Context, int64) (map[string]any, error)
}
