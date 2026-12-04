package acceptance_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestInvitationOriginChecksOnlyLockedIssuerAndRestoresPreimage(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	site, stop := fixtures.Open(t, "dev", db, map[string]string{"ADMISSION_ENFORCE_ORIGIN": "guarded", "ADMISSION_ALLOWED_ORIGINS": "https://issuer.example.test"})
	defer stop()
	_, err := db.Collection("user-auths").InsertOne(ctx, bson.M{"UUID": "member", "uid": int64(9), "token": "session", "userCreateDateTime": time.Now().Add(-9 * 24 * time.Hour).UnixMilli(), "editDateTime": int64(47)})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		origin, token string
		count         int64
		success       bool
	}{
		{"https://issuer.example.test", "stale", 0, false},
		{"https://different.example.test", "session", 0, false},
		{"https://issuer.example.test", "session", 1, true},
	} {
		req, err := http.NewRequestWithContext(ctx, "POST", site.URL+"/user/createInvitationCode", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", tc.origin)
		req.AddCookie(&http.Cookie{Name: "uid", Value: "9"})
		req.AddCookie(&http.Cookie{Name: "token", Value: tc.token})
		res, err := site.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var out struct {
			Success bool
			Message string
			Cooling *bool           `json:"isCoolingDown"`
			Invite  json.RawMessage `json:"invitationCodeResult"`
		}
		err = json.NewDecoder(res.Body).Decode(&out)
		res.Body.Close()
		if err != nil || res.StatusCode != 200 || out.Success != tc.success || out.Cooling == nil || *out.Cooling || (!tc.success && (out.Message != "生成邀请码失败，非法用户！" || len(out.Invite) > 0)) {
			t.Fatal("issuer rejection or reply fields changed")
		}
		n, err := db.Collection("user-invitation-codes").CountDocuments(ctx, bson.M{"creatorUid": int64(9)})
		if err != nil || n != tc.count {
			t.Fatalf("invitation count %d", n)
		}
		if err := db.Collection("user-auths").FindOne(ctx, bson.M{"UUID": "member", "editDateTime": int64(47)}).Err(); err != nil {
			t.Fatal("transaction did not restore its issuer preimage")
		}
	}
}
