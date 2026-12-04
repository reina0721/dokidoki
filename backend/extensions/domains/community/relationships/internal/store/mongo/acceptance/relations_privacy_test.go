package acceptance_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/identityhttp"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestFeedRelationsAndPrivacyMongo(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	insert := func(name string, doc bson.M) {
		t.Helper()
		if _, err := db.Collection(name).InsertOne(ctx, doc); err != nil {
			t.Fatal(err)
		}
	}
	for i, name := range []string{"one", "two", "three"} {
		roles := bson.A{"user"}
		if name == "three" {
			roles = bson.A{"guest"}
		}
		insert("user-auths", bson.M{"uid": float64(i + 1), "UUID": name, "email": name + "@example.test", "emailLowerCase": name + "@example.test", "token": "session-" + name, "roles": roles})
		insert("user-infos", bson.M{"uid": float64(i + 1), "UUID": name, "username": name, "userNickname": "N" + name, "signature": "hidden"})
	}
	insert("rbac-roles", bson.M{"roleName": "user", "apiPathPermissions": bson.A{"/feed/following"}})
	client := identityhttp.Start(t, ctx, db)
	call := func(method, path, body, cookies string, status int, success bool) map[string]any {
		t.Helper()
		w, err := client.Send(method, path, body, cookies)
		if err != nil {
			t.Fatal(err)
		}
		if w.Code != status {
			t.Fatalf("%s: status %d, %s", path, w.Code, string(w.Body))
		}
		if status != 200 {
			return nil
		}
		var data map[string]any
		if err := json.Unmarshal(w.Body, &data); err != nil || data["success"] != success {
			t.Fatalf("%s: %s, err %v", path, string(w.Body), err)
		}
		return data
	}
	const me = "uuid=one; token=session-one"
	const them = "uuid=two; token=session-two"
	const other = "uuid=three; token=session-three"
	const follow = "/feed/following"
	const unfollow = "/feed/unfollowing"

	const myList = "/feed/following/list?targetUid=1&page=1"
	const fans = "/feed/follower/list?targetUid=2&page=1"
	call("POST", follow, `{"followingUid":2}`, other, 403, false)
	call("POST", follow, `{"followingUid":3}`, "uuid=one; token=stale", 403, false)
	if d := call("POST", follow, `{"followingUid":1}`, "uuid=one; token=stale", 200, false); d["message"] != "关注用户失败：不能自己关注自己。" {
		t.Fatal(d)
	}
	call("POST", follow, `{}`, me, 500, false)
	call("POST", follow, `{"followingUid":2}`, "uuid=one; token=stale", 200, false)
	call("POST", follow, `{"followingUid":2}`, me, 200, true)
	call("POST", follow, `{"followingUid":2}`, me, 200, false)
	if d := call("GET", "/feed/stats?targetUid=2", "", "", 200, true); d["followerCount"] != 1.0 || d["followingCount"] != 0.0 {
		t.Fatal(d)
	}
	call("GET", "/feed/stats?targetUid=unknown", "", "", 200, false)
	if d := call("GET", myList, "", "", 200, true); d["totalCount"] != 1.0 {
		t.Fatal(d)
	} else {
		row := d["result"].([]any)[0].(map[string]any)
		if row["uid"] != 2.0 || row["username"] != "two" || row["signature"] != nil || row["followingUuid"] != nil {
			t.Fatal(row)
		}
	}
	// An edge whose profile was removed still occupies its position in both
	// the count and the sorted page. Only its joined profile fields are absent.
	orphanID := bson.NewObjectID()
	insert("followings", bson.M{"_id": orphanID, "followerUuid": "one", "followingUuid": "missing-profile", "followingCreateTime": int64(1)})
	secondPage := call("GET", "/feed/following/list?targetUid=1&page=2&pageSize=1", "", "", 200, true)
	rows := secondPage["result"].([]any)
	if secondPage["totalCount"] != 2.0 || len(rows) != 1 {
		t.Fatalf("missing profile count and page: %v", secondPage)
	}
	joined := rows[0].(map[string]any)
	if joined["followingCreateTime"] != 1.0 || joined["username"] != nil || joined["uid"] != nil {
		t.Fatal(joined)
	}
	if _, err := db.Collection("followings").DeleteOne(ctx, bson.M{"_id": orphanID}); err != nil {
		t.Fatal(err)
	}
	setPrivacy := func(owner string, entries bson.A) {
		t.Helper()
		if _, err := db.Collection("user-settings").UpdateOne(ctx, bson.M{"UUID": owner}, bson.M{"$set": bson.M{"userPrivaryVisibilitiesSetting": entries}, "$setOnInsert": bson.M{"uid": map[string]int{"one": 1, "two": 2}[owner]}}, options.UpdateOne().SetUpsert(true)); err != nil {
			t.Fatal(err)
		}
	}
	rule := func(id, vis string) bson.M { return bson.M{"privaryId": id, "visibilitiesType": vis} }
	setPrivacy("one", bson.A{rule("privacy.follow", "public"), rule("privary.follow", "private")})
	call("GET", myList, "", "uuid=one; token=forged", 200, false)
	call("GET", myList, "", "", 200, false)
	call("GET", myList, "", me, 200, true)
	setPrivacy("one", bson.A{rule("privacy.follow", "private"), rule("privacy.follow", "public"), rule("privary.follow", "public")})
	call("GET", myList, "", them, 200, false)
	setPrivacy("two", bson.A{rule("privary.fans", "public"), rule("privacy.fans", "following")})
	call("GET", fans, "", "uuid=one", 200, false)
	call("GET", fans, "", other, 200, false)
	call("GET", fans, "", them, 200, true)
	if d := call("GET", fans, "", me, 200, true); d["totalCount"] != 1.0 || d["result"].([]any)[0].(map[string]any)["isFollowing"] != nil {
		t.Fatal(d)
	}
	setPrivacy("two", bson.A{rule("privacy.fans", "unknown")})
	call("GET", fans, "", me, 200, false)
	call("GET", "/feed/follower/list?targetUid=2", "", me, 200, false)
	call("POST", unfollow, `{"unfollowingUid":2}`, "uuid=one; token=wrong", 200, false)
	var active struct {
		ID bson.ObjectID `bson:"_id"`
	}
	match := bson.M{"followerUuid": "one", "followingUuid": "two"}
	if err := db.Collection("followings").FindOne(ctx, match).Decode(&active); err != nil {
		t.Fatal(err)
	}
	insert("unfollowings", bson.M{"_id": active.ID})
	call("POST", unfollow, `{"unfollowingUid":2}`, me, 200, false)
	if err := db.Collection("followings").FindOne(ctx, match).Err(); err != nil {
		t.Fatal("archive failure removed relation", err)
	}
	if _, err := db.Collection("unfollowings").DeleteOne(ctx, bson.M{"_id": active.ID}); err != nil {
		t.Fatal(err)
	}
	call("POST", unfollow, `{"unfollowingUid":2}`, me, 200, true)
	call("POST", unfollow, `{"unfollowingUid":2}`, me, 200, false)
	if err := db.Collection("unfollowings").FindOne(ctx, bson.M{"_id": active.ID, "followingType": "normal", "unfollowingReasonType": "normal", "isFavorite": false, "unfollowingDateTime": bson.M{"$gt": 0}}).Err(); err != nil {
		t.Fatal(err)
	}
}
