package acceptance_test

import (
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestHistoryAnchorAndFilter(t *testing.T) {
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
	seed("user-infos", bson.M{"UUID": "author", "uid": 8.0, "username": "作者"})
	seed("videos", bson.M{"videoId": 12.0, "title": "Starlight", "uploaderUUID": "author", "uploaderId": 8.0, "pendingReview": false, "watchedCount": 76})
	path := "/history/merge"
	req := `{"uuid":"reader","category":"video","id":"12","anchor":"0:15"}`
	if out := call("POST", path, req, "stale"); out["success"] != false {
		t.Fatal(out)
	}
	if out := call("POST", path, strings.Replace(req, "reader", "other", 1), "signed"); out["result"] != nil {
		t.Fatal(out)
	}
	first := call("POST", path, req, "signed")["result"].(map[string]any)
	if first["anchor"] != "0:15" || first["id"] != "12" || first["UUID"] != "reader" || first["uuid"] != nil {
		t.Fatal(first)
	}
	second := call("POST", path, `{"uuid":"reader","category":"video","id":"12"}`, "signed")["result"].(map[string]any)
	anchor, present := second["anchor"]
	if !present || anchor != nil || first["_id"] != second["_id"] {
		t.Fatal(second)
	}
	seed("browsing-histories", bson.M{"UUID": "reader", "uid": 7, "category": "video", "id": "999", "lastUpdateDateTime": 99})
	seed("browsing-histories", bson.M{"UUID": "another", "uid": 9, "category": "video", "id": "12", "lastUpdateDateTime": 99})
	got := call("GET", "/history/filter?videoTitle=sTaR", "", "signed")["result"].([]any)
	if len(got) != 1 {
		t.Fatal(got)
	}
	row := got[0].(map[string]any)
	if row["id"] != float64(12) || row["uploader"] != "作者" || row["watchedCount"] != float64(76) || row["UUID"] != nil {
		t.Fatal(row)
	}
	got = call("GET", "/history/filter?videoTitle=absent", "", "signed")["result"].([]any)
	if len(got) != 0 {
		t.Fatal(got)
	}
	fail := call("GET", "/history/filter?videoTitle="+url.QueryEscape(strings.Repeat("🌟", 101)), "", "signed")
	if fail["success"] != false || fail["message"] != "获取用户浏览历史时出错，请求参数不合法" {
		t.Fatal(fail)
	}
	// Reproduce a deployed legacy index and a previous-day visit that occupies its null watchDate key.
	const viewer = "reader"
	watches := db.Collection("video-watch-records")
	keys := bson.D{{Key: "UUID", Value: 1}, {Key: "videoId", Value: 1}, {Key: "watchDate", Value: 1}}
	if _, err := watches.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: keys, Options: options.Index().SetUnique(true).SetName("existing_watch_day")}); err != nil {
		t.Fatal(err)
	}
	previous := time.Now().AddDate(0, 0, -2).UnixMilli()
	seed("video-watch-records", bson.M{"UUID": viewer, "uid": 7, "videoId": 12, "watchDateTime": previous})
	if reply := call("POST", path, req, "signed"); reply["success"] != true {
		t.Fatal(reply)
	}
	histories := db.Collection("browsing-histories")
	match := bson.M{"UUID": viewer, "uid": 7, "category": "video", "id": "12"}
	if _, err := histories.UpdateOne(ctx, match, bson.M{"$set": bson.M{"lastUpdateDateTime": previous}}); err != nil {
		t.Fatal(err)
	}
	if reply := call("GET", "/video?videoId=12", "", "signed"); reply["success"] != true || reply["video"] == nil {
		t.Fatal(reply)
	}
	var rowAfter struct {
		Anchor string
		Last   int64         `bson:"lastUpdateDateTime"`
		ID     bson.ObjectID `bson:"_id"`
	}
	if err := histories.FindOne(ctx, match).Decode(&rowAfter); err != nil || rowAfter.Anchor != "0:15" || rowAfter.Last <= previous || rowAfter.ID.Hex() != first["_id"] {
		t.Fatal(err, rowAfter)
	}
	if n, err := watches.CountDocuments(ctx, bson.M{}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if n, err := watches.CountDocuments(ctx, bson.M{"watchDateTime": previous, "watchDate": bson.M{"$exists": false}}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	bad, err := server.Client().Post(server.URL+path, "application/json", strings.NewReader(`{"uuid":"reader","category":"video","id":12}`))
	if err != nil {
		t.Fatal(err)
	}
	bad.Body.Close()
	if bad.StatusCode != http.StatusBadRequest {
		t.Fatal(bad.StatusCode)
	}
}
