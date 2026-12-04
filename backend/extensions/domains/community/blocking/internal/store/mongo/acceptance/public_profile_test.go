package acceptance_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store/mongo"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestBlockChangesPublicProfile(t *testing.T) {
	d := fixtures.NewBrowserClient(t)
	if err := store.EnsureBlockIndexes(t.Context(), d.DB, mongoadapters.Adapters()); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"reader", "creator"} {
		id := int64(i + 1)
		_, err := d.DB.Collection("user-auths").InsertOne(t.Context(), bson.M{"UUID": name, "uid": id, "email": name + "@example.test", "emailLowerCase": name + "@example.test", "token": "token-" + name, "roles": bson.A{"user"}, "authenticatorType": "none"})
		if err != nil {
			t.Fatal(err)
		}
		_, err = d.DB.Collection("user-infos").InsertOne(t.Context(), bson.M{"UUID": name, "uid": id, "username": name})
		if err != nil {
			t.Fatal(err)
		}
	}
	u, err := url.Parse(d.Server.URL)
	if err != nil {
		t.Fatal(err)
	}
	d.Client.Jar.SetCookies(u, []*http.Cookie{{Name: "uuid", Value: "reader", Path: "/", Secure: true}, {Name: "token", Value: "token-reader", Path: "/", Secure: true}})
	const view = "/user/info?uid=2"
	check := func(blocked, hidden bool) {
		t.Helper()
		p := d.OK("GET", view, nil)
		if p["isBlocked"] != blocked || p["isHidden"] != hidden || p["isBlockedByOther"] != false || (p["result"] == nil) != blocked {
			t.Fatalf("profile visibility %v", p)
		}
	}
	check(false, false)
	d.OK("POST", "/block/hideuser", map[string]int{"hideUid": 2})
	check(false, true)
	d.OK("DELETE", "/block/delete/hideuser", map[string]int{"hideUid": 2})
	check(false, false)
	d.OK("POST", "/block/user", map[string]int{"blockUid": 2})
	check(true, false)
	d.OK("DELETE", "/block/delete/user", map[string]int{"blockUid": 2})
	check(false, false)
	count, err := d.DB.Collection("unblocklists").CountDocuments(t.Context(), bson.M{"_operatorUUID_": "reader", "value": "creator"})
	if err != nil || count != 2 {
		t.Fatalf("archive %d, %v", count, err)
	}
}
