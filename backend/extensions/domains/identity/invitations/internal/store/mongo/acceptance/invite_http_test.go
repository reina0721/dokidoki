package acceptance_test

import (
	"encoding/json"
	"net/http"
	"sync"

	"strings"

	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/identityhttp"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestInvitationHTTPMongo(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	client := identityhttp.Start(t, ctx, db)
	call := client.Call
	const uuid = "new-member"
	const cookies = "uid=9; uuid=new-member; token=credential"
	collection := db.Collection("user-auths")
	if _, err := collection.InsertOne(ctx, bson.M{"uid": int64(9), "UUID": uuid, "token": "credential", "userCreateDateTime": time.Now().UnixMilli()}); err != nil {
		t.Fatal(err)
	}
	reply, _ := call("POST", "/user/createInvitationCode", "", cookies)
	if reply["success"] != true || reply["isCoolingDown"] != true {
		t.Fatal("new account cooldown")
	}
	if _, err := collection.UpdateOne(ctx, bson.M{"UUID": uuid}, bson.M{"$set": bson.M{"userCreateDateTime": time.Now().Add(-8 * 24 * time.Hour).UnixMilli()}}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	output := make(chan identityhttp.Response, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w, err := client.Send(http.MethodPost, "/user/createInvitationCode", "", cookies)
			if err != nil {
				t.Error(err)
				return
			}
			output <- w
		}()
	}
	wg.Wait()
	close(output)
	issued := 0
	for response := range output {
		var v map[string]any
		if response.Code != 200 || json.Unmarshal(response.Body, &v) != nil {
			t.Fatal("invalid invitation response")
		}
		if v["success"] != true {
			t.Fatal("issue invitation", v["message"])
		}
		if v["isCoolingDown"] == false {
			issued++
		}
	}
	if issued != 1 {
		t.Fatalf("issued %d concurrent invitations", issued)
	}
	reply, _ = call("GET", "/user/myInvitationCode", "", cookies)
	if list, ok := reply["invitationCodeResult"].([]any); !ok || len(list) != 1 {
		t.Fatal("invitation list")
	}

	lookup := "/user/getUserByInvitationCode"
	callGet := func(path, uuid, token string) (int, map[string]any, string) {
		t.Helper()
		res, err := client.Send("GET", path, "", "uuid="+uuid+"; token="+token)
		if err != nil {
			t.Fatal(err)
		}
		var reply map[string]any
		_ = json.Unmarshal(res.Body, &reply)
		return res.Code, reply, string(res.Body)
	}
	if status, _, body := callGet(lookup, uuid, "credential"); status != 403 || !strings.Contains(body, "权限不足") {
		t.Fatal("path permission precedes query", status, body)
	}
	if _, err := db.Collection("rbac-roles").InsertOne(ctx, bson.M{"roleName": "reader", "roleUuid": "role-reader", "apiPathPermissions": bson.A{lookup}}); err != nil {
		t.Fatal(err)
	}
	if _, err := collection.UpdateOne(ctx, bson.M{"UUID": uuid}, bson.M{"$set": bson.M{"roles": bson.A{"reader"}}}); err != nil {
		t.Fatal(err)
	}
	if status, r, _ := callGet(lookup, uuid, "stale"); status != 200 || r["message"] != "管理员以邀请码查询用户失败，参数不合法" {
		t.Fatal("query preparation precedes token", status, r)
	}
	if status, r, _ := callGet(lookup+"?invitationCode=KIRA-USER-0001", uuid, "stale"); status != 200 || r["message"] != "管理员以邀请码查询用户失败，管理员验证失败" {
		t.Fatal(status, r)
	}
	if _, err := db.Collection("user-invitation-codes").InsertOne(ctx, bson.M{"invitationCode": "KIRA-USER-0001", "assignee": int64(17), "assigneeUUID": "assigned"}); err != nil {
		t.Fatal(err)
	}
	if status, r, _ := callGet(lookup+"?invitationCode=KIRA-USER-0001", uuid, "credential"); status != 200 || r["success"] != true {
		t.Fatal(status, r)
	} else {
		user, ok := r["userInfoResult"].(map[string]any)
		if !ok || user["uid"] != float64(17) || user["uuid"] != "assigned" {
			t.Fatal(user)
		}
	}
}
