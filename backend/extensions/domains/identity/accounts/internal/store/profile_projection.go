package store

import (
	"context"
	"maps"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type DocumentReader interface {
	Documents(*mongo.Database, string, ...options.Lister[options.CollectionOptions]) *mongo.Collection
}

type ProfileRead struct {
	Database  api.Database
	Documents DocumentReader
}

func (*ProfileRead) ProfileSourceCollection() string { return "user-auths" }

func privateProfileSource(match bson.D, includeEmail bool) (mongo.Pipeline, bson.M) {
	fields := bson.M{"uid": 1, "UUID": 1, "userCreateDateTime": 1, "passwordUpdateDateTime": 1, "roles": 1, "authenticatorType": 1, "userDataBootstrapHint": 1}
	if includeEmail {
		fields["email"] = 1
	}
	output := maps.Clone(fields)
	delete(output, "UUID")
	output["uuid"] = "$UUID"
	return mongo.Pipeline{
		{{Key: "$match", Value: match}},
		{{Key: "$project", Value: fields}},
	}, output
}

func (*ProfileRead) SelfProfileSource(uuid, token string) (mongo.Pipeline, bson.M) {
	return privateProfileSource(bson.D{{Key: "UUID", Value: uuid}, {Key: "token", Value: token}}, true)
}

func (*ProfileRead) BootstrapProfileSource(uid int64, hint string) (mongo.Pipeline, bson.M) {
	return privateProfileSource(bson.D{{Key: "uid", Value: uid}, {Key: "userDataBootstrapHint", Value: hint}}, false)
}

func (*ProfileRead) ReviewProfileSource(blockedOnly bool) (mongo.Pipeline, bson.M) {
	fields := bson.M{"uid": 1, "UUID": 1, "userCreateDateTime": 1, "roles": 1, "email": 1, "totalCount": 1}
	stages := mongo.Pipeline{}
	if blockedOnly {
		stages = append(stages, bson.D{{Key: "$match", Value: bson.M{"roles": "blocked"}}})
	}
	return append(stages, bson.D{{Key: "$project", Value: fields}}), maps.Clone(fields)
}

func (p *ProfileRead) LookupPublicProfile(ctx context.Context, uid int64) (map[string]any, error) {
	accounts := p.Documents.Documents(p.Database.Database(), p.ProfileSourceCollection(), options.Collection().SetReadPreference(readpref.Primary()))
	fields := bson.D{{Key: "UUID", Value: 1}, {Key: "userCreateDateTime", Value: 1}, {Key: "roles", Value: 1}}
	var row map[string]any
	err := accounts.FindOne(ctx, bson.M{"uid": uid}, options.FindOne().SetProjection(fields)).Decode(&row)
	return row, err
}
