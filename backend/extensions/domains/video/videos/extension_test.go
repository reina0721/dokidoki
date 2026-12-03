//go:build !dokidoki_independent_store

package videos

import (
	"reflect"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type setupCapture struct{ rows []Setup }

func (s *setupCapture) AddSetup(setup Setup) error { s.rows = append(s.rows, setup); return nil }

func TestVideoSetupRetainsManagementRank(t *testing.T) {
	s := &setupCapture{}
	if err := RegisterSetup(SetupInputs{Setups: s, Indexes: nil}); err != nil {
		t.Fatal(err)
	}
	if len(s.rows) != 1 || s.rows[0].ID != "video-management" || s.rows[0].Order != 50 || s.rows[0].Suborder != 0 || s.rows[0].Ensure == nil {
		t.Fatal(s.rows)
	}
}

func TestRegisterProjectionsRetainsFeedAndHistoryContracts(t *testing.T) {
	feed, history, err := RegisterProjections()
	if err != nil {
		t.Fatal(err)
	}
	name, source, projection := feed.VideoFeedSource([]string{"a", "b"})
	want := mongo.Pipeline{bson.D{{Key: "$match", Value: bson.M{"uploaderUUID": bson.M{"$in": []string{"a", "b"}}, "pendingReview": false}}}}
	wantFields := bson.M{"videoId": 1, "title": 1, "image": 1, "uploadDate": 1, "watchedCount": 1, "uploaderId": 1, "duration": 1, "description": 1, "editDateTime": 1}
	if name != "videos" || !reflect.DeepEqual(source, want) || !reflect.DeepEqual(projection, wantFields) {
		t.Fatalf("feed %s %v %v", name, source, projection)
	}
	if !reflect.DeepEqual(history.HistoryLookup(), bson.M{"$lookup": bson.M{"from": "videos", "localField": "id_number", "foreignField": "videoId", "as": "video"}}) {
		t.Fatal(history.HistoryLookup())
	}
}
