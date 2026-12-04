package witness_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/reina0721/dokidoki/backend/tests/editions/testdata/videofacts"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"
	"time"
)

func videoMongo(t *testing.T, db *mongo.Database, q videofacts.Request) (s videofacts.State) {
	t.Helper()
	ctx := t.Context()
	byID := bson.M{"videoId": q.ID}
	work := bson.M{"_id": q.ID}
	set := func(c string, filter, fields bson.M) {
		t.Helper()
		if _, err := db.Collection(c).UpdateOne(ctx, filter, bson.M{"$set": fields}); err != nil {
			t.Fatal(q.Op, err)
		}
	}
	find := func(c string, f bson.M, out any) bool {
		t.Helper()
		err := db.Collection(c).FindOne(ctx, f).Decode(out)
		if errors.Is(err, mongo.ErrNoDocuments) {
			return false
		}
		if err != nil {
			t.Fatal(q.Op, err)
		}
		return true
	}
	count := func(c string, f bson.M) int64 {
		t.Helper()
		n, err := db.Collection(c).CountDocuments(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	switch q.Op {
	case "upload-evidence":
		f := q.Receipt
		s.Confirmed = count("media-asset-reservations", bson.M{"owner": "1", "purpose": "video-stream", "correlation": "verified", "completedObject": f.Object, "completedPlayback": f.Playback, "completedVersion": f.Version, "completedBytes": f.Bytes})
		s.References = count("media-asset-references", bson.M{"asset": f.Playback})
	case "setup":
		var spec bson.D
		if err := bson.UnmarshalExtJSON([]byte(q.View), false, &spec); err != nil {
			t.Fatal(err)
		}
		if err := db.RunCommand(ctx, spec).Err(); err != nil {
			t.Fatal(err)
		}
		set("user-auths", bson.M{"UUID": "reader"}, bson.M{"userDataBootstrapHint": "hint-reader"})
	case "expire":
		set("video-index-repairs", bson.M{"_id": q.ID, "state": bson.M{"$in": bson.A{"running", "waiting"}}}, bson.M{"dueAt": time.Unix(0, 0), "syncUntil": time.Unix(0, 0)})
	case "reject-stream-reference", "allow-stream-reference":
		filter := bson.M{}
		if q.Op == "reject-stream-reference" {
			filter = bson.M{"purpose": bson.M{"$ne": "video-stream"}}
		}
		if err := db.RunCommand(ctx, bson.D{{Key: "collMod", Value: "media-asset-references"}, {Key: "validator", Value: filter}}).Err(); err != nil {
			t.Fatal(err)
		}
	case "lower-counter":
		set("sequence-values", bson.M{"_id": "video"}, bson.M{"sequenceValue": int64(0)})
	case "revoke":
		set("user-auths", bson.M{"UUID": "reader"}, bson.M{"token": "changed"})
	case "restore":
		set("user-auths", bson.M{"UUID": "reader"}, bson.M{"token": "session-reader"})
	case "state":
		var v struct {
			Pending bool `bson:"pendingReview"`
			Image   string
			Parts   []struct{ Link string } `bson:"videoPart"`
		}
		s.Live = find("videos", byID, &v)
		s.Pending, s.Image = v.Pending, v.Image
		if len(v.Parts) > 0 {
			s.Part = v.Parts[0].Link
		}
		var archive struct {
			Actor string `bson:"_operatorUUID_"`
			UID   int64  `bson:"_operatorUid_"`
		}
		s.Archived = find("removed-videos", byID, &archive)
		s.ArchiveActor, s.Actor = archive.UID, archive.Actor
		s.Archives = count("removed-videos", bson.M{})
		var seq struct {
			Value int64 `bson:"sequenceValue"`
		}
		find("sequence-values", bson.M{"_id": "video"}, &seq)
		s.Counter = seq.Value
		var intent struct {
			Generation, Attempts int64
			State                string
			Dirty                bool
		}
		find("video-index-repairs", work, &intent)
		s.Generation, s.Intent, s.Attempts, s.Dirty = intent.Generation, intent.State, intent.Attempts, intent.Dirty
		entity := fmt.Sprintf("video/%d", q.ID)
		s.References = count("media-asset-references", bson.M{"_id.entity": entity})
		s.ArchivedRefs = count("media-asset-references", bson.M{"_id.entity": entity, "entityStage": "archived"})
		for slot, dest := range map[string]*string{"cover": &s.ImageSource, "part/0": &s.PartSource} {
			var ref struct{ Source string }
			find("media-asset-references", bson.M{"_id.entity": entity, "_id.slot": slot}, &ref)
			*dest = ref.Source
		}
		history := bson.M{"UUID": "reader", "category": "video", "id": fmt.Sprint(q.ID)}
		s.History = count("browsing-histories", history)
		var h struct{ Anchor any }
		if find("browsing-histories", history, &h) {
			raw, err := json.Marshal(h.Anchor)
			if err != nil {
				t.Fatal(err)
			}
			s.Anchor = string(raw)
		}
		s.Watch = count("video-watch-records", bson.M{"UUID": "reader", "videoId": q.ID})
		var cursor struct{ Revision int64 }
		find("video-index-repair-inventory", bson.M{}, &cursor)
		s.InventoryRevision = cursor.Revision
	default:
		t.Fatal("unknown video witness", q.Op)
	}
	return
}
