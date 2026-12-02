package acceptance_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/bcrypt"
)

func TestPasswordPolicyCanRollBackWithoutRewritingOldOrNewHashes(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	const email = "cost@example.test"
	const id = "known-account"
	stored, err := bcrypt.GenerateFromPassword([]byte("previous"), 8)
	if err != nil {
		t.Fatal(err)
	}
	old := strings.Replace(string(stored), "$2a$", "$2b$", 1)
	users := db.Collection("user-auths")
	if _, err := users.InsertOne(ctx, bson.M{"UUID": id, "uid": int64(6), "email": email, "emailLowerCase": email, "passwordHashHash": old, "token": "original", "userDataBootstrapHint": "hint", "authenticatorType": "none"}); err != nil {
		t.Fatal(err)
	}
	fetch := func() bson.Raw {
		t.Helper()
		data, err := users.FindOne(ctx, bson.M{"UUID": id}).Raw()
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	seedProof := func(code string) {
		t.Helper()
		_, err := db.Collection("general-email-verification-codes").InsertOne(ctx, bson.M{"email": email, "emailLowerCase": email, "exclusive": "forgot-password", "verificationCode": code, "verificationCreatedDate": time.Now().UnixMilli(), "used": false, "totalVerifierTimesToday": 0, "totalCreateTimesToday": 1})
		if err != nil {
			t.Fatal(err)
		}
	}
	post := func(site *fixtures.Server, path string, body string, cookies int) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, site.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := site.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var reply struct{ Success bool }
		if err := json.NewDecoder(res.Body).Decode(&reply); err != nil || res.StatusCode != 200 || !reply.Success || len(res.Cookies()) != cookies {
			t.Fatalf("unexpected %s response or cookies", path)
		}
	}
	readOnlyLogin := func(site *fixtures.Server, pw string) {
		t.Helper()
		before := fetch()
		post(site, "/user/login", `{"email":"cost@example.test","passwordHash":"`+pw+`"}`, 5)
		if !bytes.Equal(before, fetch()) {
			t.Fatal("login mutated account credentials")
		}
	}
	site, stop := fixtures.Open(t, "dev", db, map[string]string{"ACCOUNTS_BCRYPT_COST": "9", "ACCOUNTS_BCRYPT_MAX_IN_FLIGHT": "1"})
	func() {
		defer stop()
		readOnlyLogin(site, "previous")
		seedProof("123456")
		post(site, "/user/forgot/password", `{"email":"cost@example.test","newPasswordHash":"updated","verificationCode":"123456"}`, 0)
		value := fetch().Lookup("passwordHashHash").StringValue()
		cost, err := bcrypt.Cost([]byte(value))
		if err != nil || cost != 9 {
			t.Fatal("selected cost was not applied at the real write")
		}
		readOnlyLogin(site, "updated")
	}()
	rolled, stop := fixtures.Open(t, "dev", db, nil)
	defer stop()
	readOnlyLogin(rolled, "updated")
}
