package acceptance_test

import (
	"net/http"
	"strconv"
	"strings"

	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/identityhttp"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"golang.org/x/crypto/bcrypt"
)

func TestAccountHTTPMongo(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	client := identityhttp.Start(t, ctx, db)
	call := client.Call
	collection := db.Collection("user-auths")
	proof := func(coll string, selector bson.M, purpose, code string) {
		t.Helper()
		row := bson.M{"exclusive": purpose, "verificationCode": code, "verificationCreatedDate": time.Now().UnixMilli(), "used": false, "totalVerifierTimesToday": 0, "totalCreateTimesToday": 1}
		for k, v := range selector {
			row[k] = v
		}
		if address, ok := selector["emailLowerCase"]; ok {
			row["email"] = address
		}
		if _, err := db.Collection(coll).ReplaceOne(ctx, selector, row, options.Replace().SetUpsert(true)); err != nil {
			t.Fatal(err)
		}
	}
	const invite = "KIRA-A001-B002"
	const email = "Member@example.test"
	const general = "general-email-verification-codes"
	const bound = "general-2fa-email-verification-codes"
	if _, err := db.Collection("user-invitation-codes").InsertOne(ctx, bson.M{"invitationCode": invite, "creatorUid": 0, "disabled": false}); err != nil {
		t.Fatal(err)
	}
	reply, _ := call("POST", "/user/checkInvitationCode", `{"invitationCode":"`+invite+`"}`, "")
	if reply["isAvailableInvitationCode"] != true {
		t.Fatal("seeded invitation unavailable")
	}
	proof(general, bson.M{"emailLowerCase": strings.ToLower(email)}, "registration", "123456")
	req := `{"email":"` + email + `","username":"member","verificationCode":"123456","passwordHash":"first","passwordHint":"hint","invitationCode":"` + invite + `"}`
	reply, sets := call("POST", "/user/registering", req, "")
	if reply["success"] != true || reply["uid"] != float64(1) || reply["userDataBootstrapHint"] != nil || len(sets) != 5 {
		t.Fatal("registration response", reply["message"])
	}
	var gotHint string
	for _, c := range sets {
		if c.Name == "user-data-bootstrap-hint" {
			gotHint = c.Value
		}
	}
	if gotHint != "undefined" {
		t.Fatal("registration cookie contract")
	}
	uuid, token := reply["UUID"].(string), reply["token"].(string)
	cookies := "uid=1; uuid=" + uuid + "; token=" + token
	for _, name := range []string{"user-auths", "user-settings", "user-infos"} {
		if n, err := db.Collection(name).CountDocuments(ctx, bson.M{"UUID": uuid, "uid": 1}); err != nil || n != 1 {
			t.Fatal("missing", name)
		}
	}
	reply, _ = call("POST", "/user/checkInvitationCode", `{"invitationCode":"`+invite+`"}`, "")
	if reply["isAvailableInvitationCode"] != false {
		t.Fatal("invitation reusable")
	}
	reply, _ = call("GET", "/user/existsCheck?email=MEMBER%40example.test", "", "")
	if reply["exists"] != true {
		t.Fatal("email matching")
	}
	const lookup = "/user/getUserByInvitationCode"
	if _, err := db.Collection("rbac-roles").InsertOne(ctx, bson.M{"roleName": "user", "apiPathPermissions": bson.A{lookup}}); err != nil {
		t.Fatal(err)
	}
	reply, _ = call("GET", lookup+"?invitationCode="+invite, "", cookies)
	if reply["success"] != true || reply["userInfoResult"].(map[string]any)["uuid"] != uuid {
		t.Fatal("assignee lookup")
	}
	reply, _ = call("GET", "/user/check", "", cookies)
	if reply["userTokenOk"] != true {
		t.Fatal("token verification")
	}
	login := func(password, code string) (map[string]any, []*http.Cookie) {
		return call("POST", "/user/login", `{"email":"`+email+`","passwordHash":"`+password+`","verificationCode":"`+code+`"}`, "")
	}
	reply, sets = login("wrong", "")
	if reply["passwordHint"] != "hint" || len(sets) != 0 {
		t.Fatal("failed login")
	}
	var account struct {
		Hint     string `bson:"userDataBootstrapHint"`
		Password string `bson:"passwordHashHash"`
		Token    string `bson:"token"`
		UID      *int64 `bson:"uid"`
	}
	if err := collection.FindOne(ctx, bson.M{"UUID": uuid}).Decode(&account); err != nil {
		t.Fatal(err)
	}
	if len(account.Hint) != 64 || bcrypt.CompareHashAndPassword([]byte(account.Password), []byte("first")) != nil {
		t.Fatal("persisted account credentials")
	}
	// Node bcrypt writes 2b salts; existing credentials must remain readable.
	nodeHash := strings.Replace(account.Password, "$2a$", "$2b$", 1)
	if _, err := collection.UpdateOne(ctx, bson.M{"UUID": uuid}, bson.M{"$set": bson.M{"passwordHashHash": nodeHash, "authenticatorType": "email"}}); err != nil {
		t.Fatal(err)
	}
	proof(general, bson.M{"emailLowerCase": strings.ToLower(email)}, "login", "101010")
	reply, sets = login("first", "101010")
	if reply["success"] != true || reply["authenticatorType"] != "email" || reply["userDataBootstrapHint"] != account.Hint || len(sets) != 5 {
		t.Fatal("login with stored proof", reply["message"])
	}
	reply, _ = login("first", "101010")
	if reply["success"] != false {
		t.Fatal("replayed login proof")
	}
	proof(bound, bson.M{"uuid": uuid}, "update-email", "111111")
	proof(general, bson.M{"emailLowerCase": "new@example.test"}, "update-email", "222222")
	reply, sets = call("POST", "/user/update/email", `{"oldEmail":"Member@example.test","newEmail":"new@example.test","passwordHash":"first","changeEmailVerificationCode":"111111","changeEmailNewEmailVerificationCode":"222222"}`, cookies)
	if reply["success"] != true || len(sets) != 1 || sets[0].Name != "email" {
		t.Fatal("email change", reply["message"])
	}
	proof(bound, bson.M{"uuid": uuid}, "update-password", "333333")
	reply, _ = call("POST", "/user/update/password", `{"oldPasswordHash":"first","newPasswordHash":"next","verificationCode":"333333"}`, cookies)
	if reply["success"] != true {
		t.Fatal("password change", reply["message"])
	}
	reply, _ = call("GET", "/user/check", "", cookies)
	if reply["userTokenOk"] != false {
		t.Fatal("password change kept stale token")
	}
	proof(general, bson.M{"emailLowerCase": "new@example.test"}, "forgot-password", "444444")
	reply, _ = call("POST", "/user/forgot/password", `{"email":"new@example.test","newPasswordHash":"last","verificationCode":"444444"}`, "")
	if reply["success"] != true {
		t.Fatal("password recovery", reply["message"])
	}
	if err := collection.FindOne(ctx, bson.M{"UUID": uuid}).Decode(&account); err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(account.Password), []byte("last")) != nil {
		t.Fatal("recovered password")
	}
	reply, sets = call("GET", "/user/logout", "", cookies)
	if reply["success"] != true || len(sets) != 6 {
		t.Fatal("idempotent logout")
	}
	current := "uid=" + strconv.FormatInt(*account.UID, 10) + "; uuid=" + uuid + "; token=" + account.Token
	reply, _ = call("GET", "/user/check", "", current)
	if reply["userTokenOk"] != true {
		t.Fatal("stale logout revoked new token")
	}
	reply, sets = call("GET", "/user/logout", "", current)
	if reply["success"] != true || len(sets) != 6 {
		t.Fatal("logout")
	}
	reply, _ = call("GET", "/user/check", "", current)
	if reply["userTokenOk"] != false {
		t.Fatal("logout kept old token")
	}
}
