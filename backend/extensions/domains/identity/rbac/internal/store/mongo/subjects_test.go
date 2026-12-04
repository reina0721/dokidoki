package store

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"
)

// Fixtures publish the same two read models as the selected owner setup.
type fixtureSource struct{}

func (fixtureSource) RoleMembershipSourceV1() string { return "account_rbac_members_v1" }
func (fixtureSource) RoleIdentitySourceV1() string   { return "profile_rbac_identity_v1" }
func fixtureViews(t *testing.T, ctx context.Context, db *mongo.Database) {
	t.Helper()
	for _, v := range []struct {
		name, base string
		fields     bson.M
	}{
		{"account_rbac_members_v1", "user-auths", bson.M{"UUID": 1, "uid": 1, "roles": 1}},
		{"profile_rbac_identity_v1", "user-infos", bson.M{"UUID": 1, "username": 1, "userNickname": 1, "avatar": 1}},
	} {
		if err := db.CreateView(ctx, v.name, v.base, mongo.Pipeline{{{Key: "$project", Value: v.fields}}}); err != nil {
			t.Fatal(err)
		}
	}
}
