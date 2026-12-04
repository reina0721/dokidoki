package acceptance_test

import (
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"net/http"
	"strings"
	"testing"
)

func TestFavoritesOwnershipAndSequence(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	seed := func(collection string, doc bson.M) {
		t.Helper()
		if _, e := db.Collection(collection).InsertOne(ctx, doc); e != nil {
			t.Fatal(e)
		}
	}
	seed("user-auths", bson.M{"UUID": "reader", "uid": 7.0, "token": "signed", "emailLowerCase": "reader@example.test"})
	server := fixtures.Start(t, "dev", db)
	call := func(method, path, body, token string) map[string]any {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "uid", Value: "7"})
		req.AddCookie(&http.Cookie{Name: "uuid", Value: "reader"})
		req.AddCookie(&http.Cookie{Name: "token", Value: token})
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var result map[string]any
		if err := json.NewDecoder(res.Body).Decode(&result); err != nil || res.StatusCode != 200 {
			t.Fatal(res.StatusCode, err)
		}
		return result
	}

	seed("favorites", bson.M{"favoritesId": 8.0, "creator": 9, "favoritesTitle": "other"})
	if rows := call("GET", "/favorites", "", "signed")["result"].([]any); len(rows) != 0 {
		t.Fatal(rows)
	}
	req := `{"favoritesTitle":"星","favoritesBio":"介绍"}`
	out := call("POST", "/favorites/create", req, "stale")
	if out["success"] != false || out["result"] != nil {
		t.Fatal(out)
	}
	out = call("POST", "/favorites/create", req, "signed")
	row := out["result"].(map[string]any)
	if row["favoritesId"] != float64(9) || row["creator"] != float64(7) || row["favoritesVisibility"] != float64(-1) || row["editDateTime"] == nil || row["__v"] != float64(0) || len(row["editor"].([]any)) != 0 {
		t.Fatal(row)
	}
	rows := call("GET", "/favorites", "", "signed")["result"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["createDateTime"] != nil || rows[0].(map[string]any)["favoritesTitle"] != "星" {
		t.Fatal(rows)
	}
	bad := call("POST", "/favorites/create", `{"favoritesTitle":"`+strings.Repeat("🌟", 100)+`"}`, "signed")
	if bad["success"] != false {
		t.Fatal(bad)
	}
	if _, err := db.Collection("sequence-values").UpdateOne(ctx, bson.M{"_id": "favorites"}, bson.M{"$set": bson.M{"sequenceValue": 73}}); err != nil {
		t.Fatal(err)
	}
	advanced := call("POST", "/favorites/create", req, "signed")["result"].(map[string]any)
	if advanced["favoritesId"] != float64(74) {
		t.Fatal(advanced)
	}
}
