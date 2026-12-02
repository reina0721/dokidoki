package registration_test

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/identityhttp"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestFullSiteRegistrationRollsBackProfileAndSettingsConflicts(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	site := identityhttp.Start(t, ctx, db)
	const invite = "KIRA-C001-D002"
	insert := func(name string, row bson.M) {
		t.Helper()
		if _, err := db.Collection(name).InsertOne(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	for i, key := range []string{"profile", "settings", "membera", "memberb"} {
		email := key + "@example.test"
		insert("general-email-verification-codes", bson.M{"email": email, "emailLowerCase": email, "exclusive": "registration", "used": false, "verificationCode": "123456", "verificationCreatedDate": time.Now().Add(-time.Minute).UnixMilli() + int64(i)*1000})
	}
	insert("user-invitation-codes", bson.M{"invitationCode": invite, "disabled": false})
	insert("user-infos", bson.M{"username": "taken", "uid": 100, "UUID": "prior"})
	call := func(key, name string) (bool, string, error) {
		input, err := json.Marshal(map[string]string{"email": key + "@example.test", "username": name, "passwordHash": "fixture-hash", "invitationCode": invite, "verificationCode": "123456"})
		if err != nil {
			return false, "", err
		}
		r, err := site.Send("POST", "/user/registering", string(input), "")
		if err != nil {
			return false, "", err
		}
		if r.Code != 200 {
			return false, "", fmt.Errorf("HTTP %d", r.Code)
		}
		var reply struct {
			Success bool
			Message string
		}
		err = json.Unmarshal(r.Body, &reply)
		return reply.Success, reply.Message, err
	}
	count := func(name string, filter bson.M, want int64) {
		t.Helper()
		n, err := db.Collection(name).CountDocuments(ctx, filter)
		if err != nil || n != want {
			t.Fatalf("%s count=%d, want %d; %v", name, n, want, err)
		}
	}
	for _, entry := range []struct{ key, name string }{{"profile", "taken"}, {"settings", "new-profile"}} {
		if entry.key == "settings" {
			insert("user-settings", bson.M{"uid": 1, "UUID": "reserved-settings"})
		}
		ok, msg, err := call(entry.key, entry.name)
		if err != nil || ok || msg != "用户注册失败：无法保存用户资料" {
			t.Fatalf("unexpected %s conflict: %t, %s, %v", entry.key, ok, msg, err)
		}
		count("user-auths", bson.M{}, 0)
		count("sequence-values", bson.M{"_id": "user"}, 0)
		count("user-invitation-codes", bson.M{"invitationCode": invite, "assignee": nil}, 1)
		count("user-infos", bson.M{"username": "taken"}, 1)
		if entry.key == "settings" {
			count("user-infos", bson.M{"username": entry.name}, 0)
			count("user-settings", bson.M{"uid": 1, "UUID": "reserved-settings"}, 1)
		} else {
			count("user-settings", bson.M{}, 0)
		}
		count("general-email-verification-codes", bson.M{"emailLowerCase": entry.key + "@example.test", "used": true}, 1)
	}
	insert("sequence-values", bson.M{"_id": "user", "sequenceValue": 100})
	var wg sync.WaitGroup
	wins := make(chan bool, 2)
	for _, key := range []string{"membera", "memberb"} {
		wg.Go(func() {
			ok, msg, err := call(key, key)
			if err != nil || (!ok && msg != "用户注册失败：未提供邀请码或邀请码无效") {
				t.Errorf("unexpected contender result: %t %s %v", ok, msg, err)
			}
			wins <- ok
		})
	}
	wg.Wait()
	close(wins)
	success := 0
	for win := range wins {
		if win {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("one invitation registered %d accounts", success)
	}
	for _, name := range []string{"user-auths", "user-infos", "user-settings"} {
		count(name, bson.M{"uid": 101}, 1)
	}
	count("user-invitation-codes", bson.M{"invitationCode": invite, "assignee": 101}, 1)
	count("sequence-values", bson.M{"_id": "user", "sequenceValue": 101}, 1)
}
