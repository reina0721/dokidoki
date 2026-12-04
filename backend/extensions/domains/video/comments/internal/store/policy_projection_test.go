package store

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type selectedContent struct {
	rules RuleSet
	seen  int
}

func (c *selectedContent) ForSession(_ context.Context, uuid, token string) (RuleSet, error) {
	c.seen++
	if uuid != "viewer" || token != "token" {
		return RuleSet{}, nil
	}
	return c.rules, nil
}
func TestSelectedContentFactsBeforeProjection(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	docs := mongoadapters.ForDatabase(db)
	tab := db.Collection("video-comments")
	ignored := "hidden"
	regex := "^discarded"
	policy := &selectedContent{rules: RuleSet{Viewer: "viewer", Authors: []*string{&ignored, nil}, Keywords: []string{"blocked"}, Expressions: []*string{&regex}}}
	for i, row := range []struct{ who, body string }{{"hidden", "author"}, {"active", "Blocked by word"}, {"active", "discarded case"}, {"reverse", "kept1"}, {"visible", "kept2"}} {
		_, err := tab.InsertOne(ctx, bson.M{"_id": bson.NewObjectID(), "videoId": int64(71), "UUID": row.who, "text": row.body, "commentIndex": i + 1, "editDateTime": i + 1})
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := db.Collection("blocklists").InsertMany(ctx, []bson.M{{"type": "block", "value": "viewer", "operatorUUID": "reverse"}, {"type": "hide", "value": "viewer", "operatorUUID": "visible"}})
	if err != nil {
		t.Fatal(err)
	}
	page := Page{Legacy: List{DB: docs.Connection(), Adapter: docs, Policy: policy}}
	rows, count, err := page.Page(ctx, 71, 2, 1, "viewer", "token")
	if err != nil || len(rows) != 1 || count != 2 || rows[0].Blocked == nil || *rows[0].Blocked || string(rows[0].Text) != `"kept2"` {
		t.Fatalf("filtered second page %+v count=%d %v", rows, count, err)
	}
	rows, _, err = page.Page(ctx, 71, 1, 1, "viewer", "token")
	if err != nil || rows[0].Blocked == nil || !*rows[0].Blocked || string(rows[0].Text) != `"kept1"` || !json.Valid(rows[0].ID) {
		t.Fatalf("reverse block was not reported: %+v %v", rows, err)
	}
	public, count, err := page.Page(ctx, 71, 1, 10, "", "")
	if count != 5 {
		t.Fatalf("anonymous count %d", count)
	}
	if err != nil || len(public) != 5 || public[0].Blocked != nil || policy.seen < 2 {
		t.Fatalf("unpersonalized view %+v %v", public, err)
	}
}
