package acceptance_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"go.mongodb.org/mongo-driver/v2/bson"
	"testing"
	"time"
)

func TestUserBrowserLifecycle(t *testing.T) {
	d := fixtures.NewBrowserClient(t)
	const email = "Reader@example.test"
	const uuidCookie = "uuid"
	const hint = "user-data-bootstrap-hint"
	now := time.Now().UnixMilli()
	const invitation = "KIRA-AB24-CD68"
	_, err := d.DB.Collection("user-invitation-codes").InsertOne(t.Context(), bson.M{"creatorUUID": "existing", "creatorUid": int64(919), "invitationCode": invitation, "isPending": true, "disabled": false, "generationDateTime": now, "editDateTime": now, "createDateTime": now})
	if err != nil {
		t.Fatal(err)
	}
	// This stored email record predates lastVerifierAttemptDate.
	_, err = d.DB.Collection("general-email-verification-codes").InsertOne(t.Context(), bson.M{"email": email, "emailLowerCase": "reader@example.test", "exclusive": "registration", "verificationCreatedDate": now, "verificationCode": "001234", "used": false, "totalCreateTimesToday": 1, "totalVerifierTimesToday": 0, "createdBy": "", "editedBy": "", "createdDateTime": now, "editedDateTime": now})
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256([]byte("browser-test 密码"))
	digest := hex.EncodeToString(hash[:])
	registered := d.OK("POST", "/user/registering", map[string]any{"email": email, "username": "reader", "passwordHash": digest, "verificationCode": "001234", "invitationCode": invitation})
	uuid := d.Cookie(uuidCookie)
	if uuid == "" || registered["UUID"] != uuid || d.Cookie(hint) != "undefined" || registered["userDataBootstrapHint"] != nil {
		t.Fatal("registration wire fields/cookies")
	}
	self := d.OK("POST", "/user/self", nil)["result"].(map[string]any)
	if self["uuid"] != uuid || d.Cookie(hint) == "" || d.Cookie(hint) == "undefined" || self["userDataBootstrapHint"] != d.Cookie(hint) {
		t.Fatal("self did not refresh bootstrap cookies")
	}
	init := d.OK("POST", "/user/getUserBootstrapDataByHintController", nil)["result"].(map[string]any)
	if init["uuid"] != uuid || init["email"] != nil || init["token"] != nil {
		t.Fatal("bootstrap projection")
	}
	d.OK("GET", "/user/check", nil)
	privacy := []map[string]string{{"privaryId": "privary.favorites", "visibilitiesType": "private"}}
	d.OK("POST", "/user/settings/update", map[string]any{"userPrivaryVisibilitiesSetting": privacy, "noViewHistory": true})
	settings := d.OK("POST", "/user/settings", nil)["userSettings"].(map[string]any)
	if settings["noViewHistory"] != true || settings["userPrivaryVisibilitiesSetting"].([]any)[0].(map[string]any)["privaryId"] != "privary.favorites" {
		t.Fatal("settings wire spelling")
	}
	uid := fmt.Sprint(registered["uid"])
	if d.OK("GET", "/user/exists?uid="+uid, nil)["exists"] != true {
		t.Fatal("exists")
	}
	d.OK("GET", "/user/info?uid="+uid, nil)
	d.OK("GET", "/user/logout", nil)
	if d.Cookie(uuidCookie) != "" || d.Cookie(hint) != "" {
		t.Fatal("logout cookies survived")
	}
	if d.Call("GET", "/user/check", nil)["userTokenOk"] != false {
		t.Fatal("revoked session")
	}
	logged := d.OK("POST", "/user/login", map[string]string{"email": email, "passwordHash": digest})
	if logged["authenticatorType"] != "none" || logged["UUID"] != uuid || d.Cookie(uuidCookie) != uuid {
		t.Fatal("login cookie/fields")
	}
}
