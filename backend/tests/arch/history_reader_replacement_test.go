package arch_test

import (
	"fmt"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"testing"
	"time"
)

func TestHistoryFilterReplacesBothJoinedOwners(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 12*time.Minute)
	type entry struct {
		AccountID, TargetType, TargetID, Title string
		UpdatedAt                              int64
	}
	type video struct {
		UID   int64
		Title string
	}
	events := []entry{{"reader", "video", "7", "Early", 18000}, {"reader", "video", "8", "Late", 37000}, {"reader", "video", "9", "Missing", 52000}, {"reader", "video", "999", "No movie", 68000}, {"reader", "photo", "bad", "Sun", 91000}, {"outside", "video", "11", "Private", 99000}}
	videos := map[string]video{"7": {20, "Early"}, "8": {21, "Late"}, "9": {22, "Missing"}}
	people := map[int64]string{20: "First", 21: "Last"}
	insert := func(name string, row bson.M) {
		t.Helper()
		if _, err := db.Collection(name).InsertOne(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range events {
		insert("browsing-histories", bson.M{"accountId": e.AccountID, "targetType": e.TargetType, "targetId": e.TargetID, "updatedAt": e.UpdatedAt, "title": e.Title})
	}
	for id := int64(7); id <= 9; id++ {
		v := videos[fmt.Sprint(id)]
		insert("videos", bson.M{"videoId": id, "videoUuid": fmt.Sprint("video-", id), "uploaderId": v.UID, "uploaderUUID": fmt.Sprint("author-", v.UID), "title": v.Title, "status": "published"})
	}
	for uid, name := range people {
		insert("user-infos", bson.M{"UUID": fmt.Sprint("author-", uid), "uid": uid, "username": name, "restricted": "private"})
	}
	s := readerShape{unit: "history", leaf: "library/history", missing: "history.search",
		native:        []string{"domains.history.filter", "domains.history.watch", "domains.history.setup", "platform.readproof.index", "domains.videos.index-intents", "domains.videos.index-preparation", "domains.videos.store", "domains.videos.setup", "domains.profiles.public", "domains.profiles.setup"},
		removed:       []string{"persistence.go", "export.go", "index_maintenance.go", "setup.go", "progress.go", "watch.go", "internal/maintenance"},
		extraRemovals: []string{"video/videos", "identity/profiles"},
		imports:       []string{"library/history/internal/store", "video/videos/internal/store", "identity/profiles/internal/store"},
		cases: []readCase{
			readerCase("me/history", "ok", 200, `"targetId":"bad"`),
			readerCase("me/history?query=EAR", "ok", 200, `"uploader":"First","uploaderUid":20`),
			readerCase("me/history?targetType=video&pageSize=1&page=3", "ok", 200, `"uploader":"Last"`),
			readerCase("me/history?query=missing", "ok", 200, `"uploaderUid":22`),
			readerCase("me/history?query=movie", "ok", 200, `"targetId":"999"`),
			readerCase("me/history?targetType=photo", "ok", 200, `"title":"Sun"`),
			readerCase("me/history?query=Private", "ok", 200, `"data":[]`),
			readerCase("me/history?query=.*", "ok", 200, `"data":[]`),
			readerCase("me/history?targetType=bad", "ok", 422, "history.invalid_target"),
			readerCase("me/history?page=-2", "ok", 422, "history.invalid_pagination"),
			readerCase("me/history", "expired", 401, "auth.unauthenticated"),
		}}
	s.run(t, db.Name(), map[string]any{"Events": events, "Videos": videos, "People": people})
}
