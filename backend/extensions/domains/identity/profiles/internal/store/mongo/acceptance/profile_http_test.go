package acceptance_test

import (
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestUserProfileMongoRoutes(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	insert := func(c string, d bson.M) {
		t.Helper()
		if _, err := db.Collection(c).InsertOne(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	roles := bson.A{"staff", "blocked"}
	insert("user-auths", bson.M{"UUID": "a", "uid": float64(1), "email": "a@invalid.test", "emailLowerCase": "a@invalid.test", "token": "token-a", "passwordHashHash": "private", "userDataBootstrapHint": "old-a", "roles": roles, "authenticatorType": "totp", "passwordUpdateDateTime": float64(100), "userCreateDateTime": float64(90)})
	insert("user-auths", bson.M{"UUID": "b", "uid": int32(2), "email": "b@invalid.test", "emailLowerCase": "b@invalid.test", "token": "token-b", "userDataBootstrapHint": "old-b", "roles": bson.A{}})
	insert("rbac-roles", bson.M{"roleName": "staff", "apiPathPermissions": bson.A{"/user/update/info", "/user/blocked/info", "/user/adminGetUserInfo", "/user/approveUserInfo", "/user/adminEditUserInfo", "/user/adminClearUserInfo", "/user/adminRotationAllUserDataBootstrapHintController"}})
	insert("user-infos", bson.M{"UUID": "a", "uid": float64(1), "username": "Alice", "isUpdatedAfterReview": false, "userBirthday": "2000-01-01", "label": bson.A{bson.M{"id": float64(7), "labelName": "test"}}})
	insert("user-infos", bson.M{"UUID": "b", "uid": int64(2), "username": "Before", "isUpdatedAfterReview": true})
	insert("user-settings", bson.M{"UUID": "a", "uid": float64(1), "themeType": "dark", "showCssDoodle": true, "devMode": false})
	insert("user-invitation-codes", bson.M{"assigneeUUID": "a", "invitationCode": "invite"})
	insert("followings", bson.M{"followerUuid": "a", "followingUuid": "b"})
	server := fixtures.Start(t, "dev", db)
	call := func(method, path, payload, cookies string, success bool) (map[string]any, *http.Response) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, server.URL+path, strings.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Cookie", cookies)
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		if err := json.NewDecoder(res.Body).Decode(&out); err != nil || res.StatusCode != 200 || out["success"] != success {
			t.Fatalf("%s %s: status=%d body=%v err=%v", method, path, res.StatusCode, out, err)
		}
		return out, res
	}
	const auth = "uuid=a; token=token-a; uid=1"
	self, w := call("POST", "/user/self", `{"uuid":"a","token":"token-a"}`, "", true)
	row := self["result"].(map[string]any)
	if row["uuid"] != "a" || row["email"] != "a@invalid.test" || row["invitationCode"] != "invite" || row["passwordHashHash"] != nil || row["token"] != nil || len(w.Cookies()) != 2 {
		t.Fatal(self, w.Cookies())
	}
	if row["label"].([]any)[0].(map[string]any)["labelName"] != "test" {
		t.Fatal(row)
	}
	_, w = call("POST", "/user/self", `{"uuid":"a","token":"token-a"}`, "uuid=a; token=bad", false)
	if len(w.Cookies()) != 6 {
		t.Fatal(w.Cookies())
	}
	boot, _ := call("POST", "/user/getUserBootstrapDataByHintController", `{"uid":1,"userDataBootstrapHint":"old-a"}`, "", true)
	row = boot["result"].(map[string]any)
	if row["themeType"] != "dark" || row["authenticatorType"] != "totp" || row["passwordUpdateDateTime"] != float64(100) || row["email"] != nil || row["showCssDoodle"] != nil || row["token"] != nil {
		t.Fatal(row)
	}
	call("POST", "/user/getUserBootstrapDataByHintController", `{"uid":1,"userDataBootstrapHint":"old-a"}`, "uid=2", false)
	av, _ := call("GET", "/user/checkUsername?username=alice", "", "", true)
	if av["isAvailableUsername"] != false {
		t.Fatal(av)
	}
	av, _ = call("GET", "/user/checkUsername?username=-bad", "", "", false)
	if av["isAvailableUsername"] != true {
		t.Fatal(av)
	}
	exists, _ := call("GET", "/user/exists?uid=2", "", "", true)
	if exists["exists"] != true {
		t.Fatal(exists)
	}
	public, _ := call("GET", "/user/info?uid=2", "", auth, true)
	if public["result"].(map[string]any)["isFollowing"] != true || public["result"].(map[string]any)["email"] != nil {
		t.Fatal(public)
	}
	insert("blocklists", bson.M{"operatorUUID": "b", "value": "a", "type": "block"})
	public, _ = call("GET", "/user/info?uid=2", "", auth, true)
	if public["isBlockedByOther"] != false {
		t.Fatal("reverse block requires operatorUid", public)
	}
	insert("blocklists", bson.M{"operatorUid": float64(2), "value": "a", "type": "block"})
	insert("blocklists", bson.M{"operatorUUID": "a", "value": "b", "type": "hide"})
	public, _ = call("GET", "/user/info?uid=2", "", auth, true)
	if public["isBlockedByOther"] != true || public["isHidden"] != true || public["isBlocked"] != false {
		t.Fatal(public)
	}
	insert("blocklists", bson.M{"operatorUUID": "a", "value": "b", "type": "block"})
	public, _ = call("GET", "/user/info?uid=2", "", auth, true)
	if public["isBlocked"] != true || public["result"] != nil {
		t.Fatal(public)
	}
	public, _ = call("GET", "/user/info?uid=2", "", "", true)
	if public["result"] == nil || public["isBlocked"] != false {
		t.Fatal(public)
	}
	settings, _ := call("POST", "/user/settings", `{"uuid":"a","token":"token-a"}`, "", true)
	if settings["userSettings"].(map[string]any)["showCssDoodle"] != true {
		t.Fatal(settings)
	}
	update, _ := call("POST", "/user/settings/update", `{"themeType":"light","enableCookie":false,"uid":99,"UUID":"b","userPrivaryVisibilitiesSetting":[{"privaryId":"privary.follow","visibilitiesType":"private"}]}`, auth, true)
	st := update["userSettings"].(map[string]any)
	if st["editDateTime"] == nil || st["enableCookie"] != false || st["uid"] != nil || st["UUID"] != nil {
		t.Fatal(st)
	}
	settings, _ = call("POST", "/user/settings", "{}", auth, true)
	st = settings["userSettings"].(map[string]any)
	if st["uid"] != float64(1) || st["userPrivaryVisibilitiesSetting"].([]any)[0].(map[string]any)["privaryId"] != "privary.follow" {
		t.Fatal(st)
	}
	call("POST", "/user/settings/update", `{"userPrivaryVisibilitiesSetting":[{"privaryId":"invalid","visibilitiesType":"public"}]}`, auth, false)
	edited, _ := call("POST", "/user/update/info", `{"username":"  Alice  ","userNickname":"Star","label":[{"id":1,"labelName":"ok"}],"editOperatorUUID":"other","uid":17,"userWebsite":{"websiteName":"A","websiteUrl":"example.org"}}`, auth, true)
	row = edited["result"].(map[string]any)
	if row["username"] != "Alice" || row["editOperatorUUID"] != "a" || row["uid"] != float64(1) || row["isUpdatedAfterReview"] != true || row["userWebsite"].(map[string]any)["websiteName"] != "A" {
		t.Fatal(row)
	}
	call("POST", "/user/update/info", `{"username":"Before"}`, auth, false)
	listed, _ := call("GET", "/user/adminGetUserInfo?uid=2&page=1&pageSize=1", "", auth, true)
	if listed["totalCount"] != float64(1) || len(listed["result"].([]any)) != 0 {
		t.Fatal(listed)
	}
	listed, _ = call("GET", "/user/adminGetUserInfo?uid=2&page=2&pageSize=1", "", auth, true)
	if listed["result"].([]any)[0].(map[string]any)["UUID"] != "b" {
		t.Fatal(listed)
	}
	listed, _ = call("GET", "/user/blocked/info?uid=2", "", auth, true)
	if listed["totalCount"] != float64(1) || listed["result"].([]any)[0].(map[string]any)["UUID"] != "a" {
		t.Fatal(listed)
	}
	failedReview, _ := call("POST", "/user/adminEditUserInfo", `{"uid":2,"userInfo":{"isUpdatedAfterReview":false}}`, auth, false)
	if failedReview["message"] != "管理员编辑用户信息时出错，未知错误" {
		t.Fatal(failedReview)
	}
	var stillPending struct {
		Pending bool `bson:"isUpdatedAfterReview"`
	}
	if err := db.Collection("user-infos").FindOne(ctx, bson.M{"UUID": "b"}).Decode(&stillPending); err != nil || !stillPending.Pending {
		t.Fatalf("failed edit affected review state: %+v, %v", stillPending, err)
	}
	call("POST", "/user/approveUserInfo", `{"UUID":"b"}`, auth, true)
	call("POST", "/user/adminEditUserInfo", `{"uid":2,"userInfo":{"username":"NewName","signature":"changed","userProfileMarkdown":"ignored"}}`, auth, true)
	call("POST", "/user/adminClearUserInfo", `{"uid":2}`, auth, true)
	var cleared bson.M
	if err := db.Collection("user-infos").FindOne(ctx, bson.M{"UUID": "b"}).Decode(&cleared); err != nil || cleared["userNickname"] != "[cleaned]" || cleared["editOperatorUUID"] != "a" || cleared["isUpdatedAfterReview"] != false || !strings.HasPrefix(cleared["username"].(string), "b_") {
		t.Fatal(cleared, err)
	}
	rotated, _ := call("POST", "/user/adminRotationAllUserDataBootstrapHintController", "", auth, true)
	if !strings.Contains(rotated["message"].(string), "2 条") {
		t.Fatal(rotated)
	}
	call("POST", "/user/getUserBootstrapDataByHintController", `{"uid":1,"userDataBootstrapHint":"old-a"}`, "", false)
	self, _ = call("POST", "/user/self", "{}", auth, true)
	if hint := self["result"].(map[string]any)["userDataBootstrapHint"].(string); len(hint) != 64 || hint == "old-a" {
		t.Fatal("rotation did not replace hint")
	}
	for _, path := range []string{"blocked/info", "adminGetUserInfo"} {
		denied, _ := call("GET", "/user/"+path, "", "uuid=a; token=bad", false)
		if denied["totalCount"] != float64(0) {
			t.Fatal(path, denied)
		}
	}
	insert("user-invitation-codes", bson.M{"assigneeUUID": "a", "invitationCode": "second"})
	ambiguous, w := call("POST", "/user/self", "{}", auth, false)
	if ambiguous["message"] != "通过 UID 获取用户信息时失败，查询数据时出错" || len(w.Cookies()) != 6 {
		t.Fatal(ambiguous)
	}
}
