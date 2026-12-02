package visibility

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/principals"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type meter struct {
	telemetry.Observer
	samples []telemetry.Sample
}

func (m *meter) Record(_ context.Context, s telemetry.Sample) { m.samples = append(m.samples, s) }
func TestBlockFilterMongo(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	insert := func(collection string, docs []bson.M) {
		t.Helper()
		if _, err := db.Collection(collection).InsertMany(ctx, docs); err != nil {
			t.Fatal(err)
		}
	}
	insert("user-auths", []bson.M{
		{"uid": 7, "UUID": "viewer", "token": "session", "userDataBootstrapHint": "hint"},
		{"uid": 8, "UUID": "other", "token": "other-session", "userDataBootstrapHint": "hint-8"},
		{"uid": 9, "UUID": "ambiguous1", "userDataBootstrapHint": "hint-9"},
		{"uid": 9, "UUID": "ambiguous2", "userDataBootstrapHint": "other-hint-9"},
	})
	block := func(owner, kind, value string) bson.M {
		return bson.M{"operatorUUID": owner, "type": kind, "value": value}
	}
	insert("blocklists", []bson.M{
		block("viewer", "block", "blocked"), block("viewer", "hide", "hidden"),
		block("viewer", "tag", " +7suffix"), block("viewer", "tag", "unparseable"),
		block("viewer", "keyword", "[Ad.*"), block("viewer", "keyword", "x|y"),
		block("viewer", "regex", `^sponsor(?=:)\W`), block("viewer", "regex", `^note[0-9]+$`),
		block("marked", "block", "viewer"), block("marked", "block", "other"),
		block("marked", "block", "viewer"), block("reverse-hide", "hide", "viewer"),
		block("unrelated", "block", "outsider"), block("viewer", "unknown", "neutral"),
	})
	session := BlockViewer{UUID: "viewer", Token: "session"}
	hint := BlockViewer{UID: 7, UUID: "untrusted", BootstrapHint: "hint"}
	for _, tc := range []struct {
		source BlockFilterSource
		viewer BlockViewer
	}{
		{BlockComments, BlockViewer{}}, {BlockComments, hint}, {BlockComments, BlockViewer{UUID: "other", Token: "session"}},
		{BlockHomepage, session}, {BlockHomepage, BlockViewer{UID: 8, UUID: "viewer", BootstrapHint: "hint"}},
		{BlockDanmaku, BlockViewer{UID: 9, BootstrapHint: "hint-9"}},
		{BlockDanmaku, BlockViewer{UID: 0, BootstrapHint: "hint"}},
	} {
		f, err := BuildBlockFilter(ctx, db, principals.New(t, mongoadapters.Database{DB: db}), tc.source, tc.viewer)
		if err != nil || f.Success || f.Stages == nil || len(f.Stages) != 0 || f.AdditionalFields == nil || len(f.AdditionalFields) != 0 {
			t.Fatalf("unverified viewer source %d: %+v, %v", tc.source, f, err)
		}
	}
	for _, layout := range []struct {
		name, author, text string
		source             BlockFilterSource
		viewer             BlockViewer
	}{
		{"videos", "uploaderUUID", "title", BlockHomepage, hint},
		{"video-comments", "UUID", "text", BlockComments, session},
		{"danmakus", "UUID", "text", BlockDanmaku, hint},
	} {
		t.Run(layout.name, func(t *testing.T) {
			var docs []bson.M
			for _, row := range []struct {
				id, author, text string
				tag              int
			}{
				{"block", "blocked", "ok", 0}, {"hide", "hidden", "ok", 0},
				{"kw1", "neutral", "bad [AD.* text", 0}, {"kw2", "neutral", "x|Y", 0},
				{"regex1", "neutral", "SPONSOR: abc", 0}, {"regex2", "neutral", "Note15", 0},
				{"tag", "neutral", "ok", 7}, {"marked", "marked", "ok", 0},
				{"reverse-hide", "reverse-hide", "ok", 0}, {"near", "unrelated", "sponsor text x ad12", 0},
			} {
				docs = append(docs, bson.M{"_id": row.id, layout.author: row.author, layout.text: row.text,
					"videoTagList": bson.A{bson.M{"tagId": 99}, bson.M{"tagId": row.tag}}, "videoId": 15})
			}
			insert(layout.name, docs)
			filter, err := BuildBlockFilter(ctx, db, principals.New(t, mongoadapters.Database{DB: db}), layout.source, layout.viewer)
			if err != nil || !filter.Success || filter.AdditionalFields["isBlockedByOther"] != 1 {
				t.Fatalf("filter = %+v, err %v", filter, err)
			}
			got := blockFilterRows(t, ctx, db.Collection(layout.name), filter)
			want := map[string]bool{"near": false, "marked": true, "reverse-hide": false}
			if layout.source != BlockHomepage {
				want["tag"] = false
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("visible rows %v, want %v", got, want)
			}
			if layout.source == BlockComments {
				count, err := db.Collection(layout.name).Aggregate(ctx, append(filter.Stages, bson.D{{Key: "$count", Value: "totalCount"}}))
				if err != nil {
					t.Fatal(err)
				}
				var result []struct {
					Total int `bson:"totalCount"`
				}
				if err := count.All(ctx, &result); err != nil || len(result) != 1 || result[0].Total != len(want) {
					t.Fatalf("filtered comment count %v, error %v", result, err)
				}
			}
		})
	}
	// A viewer with no outgoing rules still sees the incoming block flag.
	f, err := BuildBlockFilter(ctx, db, principals.New(t, mongoadapters.Database{DB: db}), BlockHomepage, BlockViewer{UID: 8, BootstrapHint: "hint-8"})
	if err != nil || !f.Success {
		t.Fatalf("viewer without rules: %+v, %v", f, err)
	}
	if rows := blockFilterRows(t, ctx, db.Collection("videos"), f); len(rows) != 10 || !rows["marked"] || rows["hide"] {
		t.Errorf("empty outgoing list produced %v", rows)
	}
	// Legacy over-bound rows still take part in the original Mongo filter.
	long := strings.Repeat("x", 31)
	insert("blocklists", []bson.M{block("other", "regex", long)})
	m := new(meter)
	f, err = ObservedBlockFilter(ctx, db, principals.New(t, mongoadapters.Database{DB: db}), BlockHomepage, BlockViewer{UID: 8, BootstrapHint: "hint-8"}, m)
	if err != nil || !f.Success || len(m.samples) != 1 || m.samples[0].Operation != "stored_regex" || m.samples[0].Outcome != "over" {
		t.Fatal("legacy envelope", err, m.samples)
	}
	insert("videos", []bson.M{{"_id": "historical", "title": long, "uploaderUUID": "neutral"}})
	if rows := blockFilterRows(t, ctx, db.Collection("videos"), f); len(rows) != 10 {
		t.Fatal("historical expression changed result", len(rows))
	}
	insert("blocklists", []bson.M{{"operatorUUID": "other", "type": "keyword", "value": nil}})
	f, err = BuildBlockFilter(ctx, db, principals.New(t, mongoadapters.Database{DB: db}), BlockHomepage, BlockViewer{UID: 8, BootstrapHint: "hint-8"})
	if err == nil || f.Success || len(f.Stages) != 0 || len(f.AdditionalFields) != 0 {
		t.Errorf("invalid stored keyword produced %+v, error %v", f, err)
	}
}

func blockFilterRows(t *testing.T, ctx context.Context, collection *mongo.Collection, filter BlockFilter) map[string]bool {
	t.Helper()
	cur, err := collection.Aggregate(ctx, append(filter.Stages, bson.D{{Key: "$project", Value: filter.AdditionalFields}}))
	if err != nil {
		t.Fatal(err)
	}
	var docs []struct {
		ID      string `bson:"_id"`
		Blocked *bool  `bson:"isBlockedByOther"`
	}
	if err := cur.All(ctx, &docs); err != nil {
		t.Fatal(err)
	}
	rows := make(map[string]bool, len(docs))
	for _, doc := range docs {
		if doc.Blocked == nil {
			t.Fatalf("reverse flag missing on %q", doc.ID)
		}
		rows[doc.ID] = *doc.Blocked
	}
	return rows
}
