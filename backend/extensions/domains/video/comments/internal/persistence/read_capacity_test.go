package persistence

import (
	"context"
	"strconv"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/blockvisibility"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/profileprojection"
	"github.com/reina0721/dokidoki/backend/tests/support/readplan"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type verifiedReader struct{}

func (verifiedReader) ValidSession(context.Context, struct {
	UUID string
	UID  *int64
}, string) (bool, error) {
	return true, nil
}
func (verifiedReader) HintUUID(context.Context, int64, string) (string, error) { return "viewer", nil }
func TestCommentPageReadCapacity(t *testing.T) {
	f := readplan.New(t)
	a := mongoadapters.ForDatabase(f.DB)
	f.Seed(t, "video-comments", 1024, func(i int) bson.M {
		row := bson.M{"videoId": i%4 + 1, "commentIndex": i/4 + 1, "commentRoute": strconv.Itoa(i), "UUID": "author", "text": "visible"}
		if i%32 == 0 {
			row["text"] = "hidden"
		}
		return row
	})
	f.Seed(t, "blocklists", 2, func(i int) bson.M {
		if i == 0 {
			return bson.M{"operatorUUID": "viewer", "type": "keyword", "value": "hidden"}
		}
		return bson.M{"operatorUUID": "author", "type": "block", "value": "viewer"}
	})
	f.Seed(t, "user-infos", 1, func(int) bson.M { return bson.M{"UUID": "author", "username": "fixture"} })
	for _, name := range []string{"video-comment-upvotes", "video-comment-downvotes"} {
		f.Seed(t, name, 128, func(i int) bson.M {
			return bson.M{"commentId": bson.NewObjectID().Hex(), "UUID": "other", "invalidFlag": false}
		})
	}
	if err := Ensure(f.Context, f.DB, struct{ Indexes }{a}); err != nil {
		t.Fatal(err)
	}
	if err := a.EnsureUniqueFields(f.Context, f.DB.Collection("user-infos"), "UUID"); err != nil {
		t.Fatal(err)
	}
	if err := a.EnsureIndexes(f.Context, f.DB.Collection("blocklists"), false, []string{"operatorUUID", "type", "value"}); err != nil {
		t.Fatal(err)
	}
	reader := List{DB: a, Adapter: a, Profiles: profileprojection.New(t, a), Blocking: blockvisibility.New(t, a, verifiedReader{})}
	page := func(n int64, actor, token string) readplan.Read {
		return func(ctx context.Context) (readplan.Result, error) {
			rows, total, err := reader.Comments(ctx, 1, n, 8, actor, token)
			return readplan.Result{Rows: rows, Total: total}, err
		}
	}
	old := f.Measure(t, "comment.auth-deep.old", page(20, "viewer", "token"))
	anon := f.Measure(t, "comment.anon-first.old", page(1, "", ""))
	if err := Ensure(f.Context, f.DB, a); err != nil {
		t.Fatal(err)
	}
	current := f.Measure(t, "comment.auth-deep.current", page(20, "viewer", "token"))
	head := f.Measure(t, "comment.anon-first.current", page(1, "", ""))
	if current.Total != 224 || len(current.Rows) != 8 || current.Rows[0]["isBlockedByOther"] != true || head.Total != 256 {
		t.Fatal("visibility, count or page")
	}
	f.Compare(t, old, current, 3, 1300, 1300)
	f.Compare(t, anon, head, 2, 600, 800)
	f.Cancel(t, page(20, "viewer", "token"))
}
