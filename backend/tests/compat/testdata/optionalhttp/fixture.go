// Package optionalhttp verifies the wire contract of a generated site with or
// without the favorites extension. The caller owns the process and database.
package optionalhttp

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Seed sets up the same historical records before each profile starts.
func Seed(t *testing.T, db *mongo.Database) {
	t.Helper()
	now := time.Now()
	for _, item := range []struct {
		collection string
		document   bson.M
	}{
		{"user_sessions", bson.M{"sessionId": "0194a1b0-7c42-7000-8b20-000000000007", "accountId": "reader", "uid": int64(7), "tokenHash": fmt.Sprintf("%x", sha256.Sum256([]byte("reader-session"))), "createdAt": now.UnixMilli(), "lastSeenAt": now.UnixMilli(), "expiresAt": now.Add(time.Hour).UnixMilli(), "expiresAtDate": now.Add(time.Hour)}},
		{"user-auths", bson.M{"UUID": "reader", "uid": 7, "email": "reader@example.test", "emailLowerCase": "reader@example.test"}},
		{"user-auths", bson.M{"UUID": "author", "uid": 8, "email": "author@example.test", "emailLowerCase": "author@example.test"}},
		{"user-infos", bson.M{"UUID": "reader", "uid": 7, "username": "Reader"}},
		{"user-infos", bson.M{"UUID": "author", "uid": 8, "username": "Artist"}},
		{"videos", bson.M{"videoId": 12, "title": "Starlight", "uploaderUUID": "author", "uploaderId": 8, "pendingReview": false, "watchedCount": 76}},
		{"favorites", bson.M{"favoritesId": 41, "creator": 7, "ownerAccountId": "reader", "title": "old folder", "archivedField": "keep"}},
	} {
		if _, err := db.Collection(item.collection).InsertOne(t.Context(), item.document); err != nil {
			t.Fatal(err)
		}
	}
	_, err := db.Collection("favorites").Indexes().CreateOne(t.Context(), mongo.IndexModel{Keys: bson.D{{Key: "archivedField", Value: 1}}, Options: options.Index().SetName("archived_field")})
	if err != nil {
		t.Fatal(err)
	}
}

type site struct {
	client *http.Client
	base   string
}

func (s site) call(t *testing.T, method, path, body string, status int) []byte {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, s.base+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer reader-session")
	resp, err := s.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != status {
		t.Fatalf("%s %s returned %d, want %d (%v)", method, path, resp.StatusCode, status, err)
	}
	return data
}

func success[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var reply struct {
		Data T
	}
	if err := json.Unmarshal(raw, &reply); err != nil || !bytes.Contains(raw, []byte(`"data"`)) {
		t.Fatalf("business reply failed: %s (%v)", raw, err)
	}
	return reply.Data
}

func indexes(t *testing.T, db *mongo.Database) map[string]bson.Raw {
	t.Helper()
	cur, err := db.Collection("favorites").Indexes().List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer cur.Close(t.Context())
	names := map[string]bson.Raw{}
	for cur.Next(t.Context()) {
		names[cur.Current.Lookup("name").StringValue()] = bytes.Clone(cur.Current)
	}
	if err := cur.Err(); err != nil {
		t.Fatal(err)
	}
	return names
}

type FolderState struct {
	Documents, Sequence []bson.Raw
	Indexes             map[string]bson.Raw
}

// Snapshot preserves BSON field types and index definitions across site restarts.
func Snapshot(t *testing.T, db *mongo.Database) FolderState {
	t.Helper()
	load := func(collection string, filter any) []bson.Raw {
		t.Helper()
		cur, err := db.Collection(collection).Find(t.Context(), filter, options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}))
		if err != nil {
			t.Fatal(err)
		}
		var rows []bson.Raw
		if err := cur.All(t.Context(), &rows); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	return FolderState{
		Documents: load("favorites", bson.D{}),
		Sequence:  load("_dokidoki_sequences", bson.M{"$or": bson.A{bson.M{"_id": "favorites"}, bson.M{"_id.owner": "domains.favorites", "_id.key": "favorites"}}}),
		Indexes:   indexes(t, db),
	}
}

// Assert exercises the same authenticated requests through the actual listener.
func Assert(t *testing.T, client *http.Client, baseURL string, db *mongo.Database, favoritesSelected bool) {
	t.Helper()
	s := site{client, baseURL}
	if body := string(s.call(t, "GET", "/healthz", "", 200)); body != `{"status":"ok"}` {
		t.Fatal(body)
	}
	account := success[struct {
		Authenticated bool
		UID           int64
	}](t, s.call(t, "GET", "/api/v1/auth/session", "", 200))
	if !account.Authenticated || account.UID != 7 {
		t.Fatal(account)
	}
	profile := success[struct{ Username string }](t, s.call(t, "GET", "/api/v1/users/8", "", 200))
	if profile.Username != "Artist" {
		t.Fatal(profile)
	}
	type entry struct{ TargetID, Anchor, Title string }
	merge := success[entry](t, s.call(t, "PUT", "/api/v1/me/history/video/12", `{"anchor":"0:15","title":"Starlight"}`, 200))
	if merge.TargetID != "12" || merge.Anchor != "0:15" {
		t.Fatal(merge)
	}
	history := success[[]entry](t, s.call(t, "GET", "/api/v1/me/history?query=StAr", "", 200))
	if len(history) != 1 || history[0] != merge {
		t.Fatal(history)
	}

	expectedIndexes := indexes(t, db)
	folders := db.Collection("favorites")
	match := bson.M{"favoritesId": 41}
	original, err := folders.FindOne(t.Context(), match).Raw()
	if err != nil || expectedIndexes["archived_field"] == nil {
		t.Fatal("historical folder or index missing", err)
	}
	if favoritesSelected {
		list := success[[]struct{ FavoriteID int }](t, s.call(t, "GET", "/api/v1/me/favorites", "", 200))
		created := success[struct{ FavoriteID int }](t, s.call(t, "POST", "/api/v1/me/favorites", `{"title":"new folder"}`, 201))
		if len(list) != 1 || list[0].FavoriteID != 41 || created.FavoriteID != 42 {
			t.Fatal(list, created)
		}
	} else {
		before := Snapshot(t, db)
		s.call(t, "GET", "/api/v1/me/favorites", "", 404)
		s.call(t, "POST", "/api/v1/me/favorites", `{"title":"new folder"}`, 404)
		if !reflect.DeepEqual(before, Snapshot(t, db)) {
			t.Fatal("unselected favorites changed its documents, sequence or indexes")
		}
	}
	current, err := folders.FindOne(t.Context(), match).Raw()
	if err != nil || !bytes.Equal(original, current) || !reflect.DeepEqual(expectedIndexes, indexes(t, db)) {
		t.Fatal("historical favorites data or indexes changed", err)
	}
}
