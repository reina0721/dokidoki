package store

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"maps"
)

type sources struct{ records *Profiles }

func NewProfileReads(r *Profiles) *Profiles {
	r.AuthFields = sources{r}
	r.Invitations = sources{r}
	return r
}
func (sources) ProfileSourceCollection() string { return "user-auths" }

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

func (sources) SelfProfileSource(uuid, token string) (mongo.Pipeline, bson.M) {
	return privateProfileSource(bson.D{{Key: "UUID", Value: uuid}, {Key: "token", Value: token}}, true)
}

func (sources) BootstrapProfileSource(uid int64, hint string) (mongo.Pipeline, bson.M) {
	return privateProfileSource(bson.D{{Key: "uid", Value: uid}, {Key: "userDataBootstrapHint", Value: hint}}, false)
}

func (sources) ReviewProfileSource(blockedOnly bool) (mongo.Pipeline, bson.M) {
	fields := bson.M{"uid": 1, "UUID": 1, "userCreateDateTime": 1, "roles": 1, "email": 1, "totalCount": 1}
	stages := mongo.Pipeline{}
	if blockedOnly {
		stages = append(stages, bson.D{{Key: "$match", Value: bson.M{"roles": "blocked"}}})
	}
	return append(stages, bson.D{{Key: "$project", Value: fields}}), maps.Clone(fields)
}

func (p sources) LookupPublicProfile(ctx context.Context, uid int64) (map[string]any, error) {
	accounts := p.records.accounts()
	fields := bson.D{{Key: "UUID", Value: 1}, {Key: "userCreateDateTime", Value: 1}, {Key: "roles", Value: 1}}
	var row map[string]any
	err := accounts.FindOne(ctx, bson.M{"uid": uid}, options.FindOne().SetProjection(fields)).Decode(&row)
	return row, err
}

func (sources) InvitationProfileProjection() mongo.Pipeline {
	return mongo.Pipeline{
		{{Key: "$lookup", Value: bson.D{
			{Key: "from", Value: "user-invitation-codes"},
			{Key: "localField", Value: "UUID"},
			{Key: "foreignField", Value: "assigneeUUID"},
			{Key: "pipeline", Value: mongo.Pipeline{{{Key: "$project", Value: bson.M{"_id": 0, "invitationCode": 1}}}}},
			{Key: "as", Value: "invitation"},
		}}},
		{{Key: "$unwind", Value: bson.D{{Key: "path", Value: "$invitation"}, {Key: "preserveNullAndEmptyArrays", Value: true}}}},
	}
}
