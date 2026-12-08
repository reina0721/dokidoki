package arch_test

import (
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestRelationshipPageReplacesJoinedProfiles(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 8*time.Minute)
	put := func(collection string, row bson.M) {
		t.Helper()
		if _, err := db.Collection(collection).InsertOne(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	accounts := map[int64]string{1: "public", 2: "private"}
	for uid, id := range accounts {
		put("user-auths", bson.M{"UUID": id, "uid": uid})
	}
	put("user-settings", bson.M{"UUID": "private", "privacy": bson.M{"following": "private"}})
	type edge struct {
		From, To string
		At       int64
	}
	edges := []edge{{"public", "duplicates", 10000}, {"public", "visible", 30000}, {"visible", "public", 12000}, {"public", "orphan", 20000}}
	for _, e := range edges {
		put("followings", bson.M{"followerUuid": e.From, "followingUuid": e.To, "followingCreateTime": e.At})
	}
	type card struct {
		ID, Name, Nickname, Signature string
		UID                           int64
	}
	cards := []card{{"visible", "Shown", "", "Public bio", 21}, {"duplicates", "", "Twice", "", 22}, {"duplicates", "", "Twice", "", 22}}
	for _, c := range cards {
		put("user-infos", bson.M{"UUID": c.ID, "avatar": nil, "uid": c.UID, "username": c.Name, "userNickname": c.Nickname, "signature": c.Signature, "email": "private@invalid"})
	}
	if err := db.RunCommand(ctx, bson.D{{Key: "profile", Value: 2}}).Err(); err != nil {
		t.Fatal(err)
	}
	exact := func(path, token, want string) readCase {
		c := readerCase(path, token, 0, "")
		c.want = want
		return c
	}
	s := readerShape{
		unit: "relationships", leaf: "community/relationships", missing: "relationships.store",
		native:  []string{"domains.relationships.store", "domains.accounts.store", "domains.profiles.public", "domains.profiles.relationship-privacy"},
		removed: []string{"persistence.go", "internal/maintenance"},
		imports: []string{"community/relationships/internal/store", "identity/profiles/internal/store"},
		cases: []readCase{
			exact("users/1/following?page=1&pageSize=2", "ok", `{"data":[{"uid":21,"username":"Shown","signature":"Public bio","followedAt":"1970-01-01T00:00:30Z"},{"uid":0,"followedAt":"1970-01-01T00:00:20Z"}],"meta":{"page":{"page":1,"pageSize":2,"total":3,"hasMore":true}}}`),
			exact("users/1/following?page=2&pageSize=2", "ok", `{"data":[{"uid":22,"nickname":"Twice","followedAt":"1970-01-01T00:00:10Z"}],"meta":{"page":{"page":2,"pageSize":2,"total":3,"hasMore":false}}}`),
			exact("users/1/following?page=3&pageSize=2", "ok", `{"data":[],"meta":{"page":{"page":3,"pageSize":2,"total":3,"hasMore":false}}}`),
			readerCase("users/2/following?page=1", "expired", 403, "relationships.privacy_restricted"),
			readerCase("users/3/following?page=1", "ok", 404, "relationships.target_not_found"),
			readerCase("users/1/following?page=0", "ok", 422, "relationships.invalid_pagination"),
			exact("users/1/followers?page=1", "", `{"data":[{"uid":21,"username":"Shown","signature":"Public bio","followedAt":"1970-01-01T00:00:12Z"}],"meta":{"page":{"page":1,"pageSize":20,"total":1,"hasMore":false}}}`),
			exact("users/1/relationship-stats", "", `{"data":{"uid":1,"followingCount":3,"followersCount":1,"isFollowing":false,"isFollowedBy":false,"isMutual":false}}`),
		},
		afterNative: func() {
			// Each admitted page uses one sorted edge read. Only non-empty
			// pages load profile cards, once per page regardless of fan-out.
			for collection, want := range map[string]int64{"followings": 4, "user-infos": 3} {
				got, err := db.Collection("system.profile").CountDocuments(ctx, bson.M{"command.find": collection})
				if err != nil || got != want {
					t.Fatalf("%s page reads = %d, want %d: %v", collection, got, want, err)
				}
			}
		},
	}
	s.run(t, db.Name(), map[string]any{"Accounts": accounts, "Edges": edges, "Cards": cards, "PrivateFollowing": "private"})
}
