package persistence_test

import (
	"context"
	"strconv"
	"testing"

	comments "github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/adapters/mongo"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/store/mongo"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/contentpolicy"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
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
	if err := a.EnsureStringReadProjection(f.Context, f.DB, "fixture_block_incoming", "blocklists", "type", "block", "operatorUUID", "value"); err != nil {
		t.Fatal(err)
	}
	if err := a.EnsureReadProjection(f.Context, f.DB, "fixture_public_authors", "user-infos", "UUID", "username", "userNickname", "avatar", "signature", "gender"); err != nil {
		t.Fatal(err)
	}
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
	if err := persistence.Ensure(f.Context, f.DB, struct{ persistence.Indexes }{a}); err != nil {
		t.Fatal(err)
	}
	if err := a.EnsureUniqueFields(f.Context, f.DB.Collection("user-infos"), "UUID"); err != nil {
		t.Fatal(err)
	}
	if err := a.EnsureIndexes(f.Context, f.DB.Collection("blocklists"), false, []string{"operatorUUID", "type", "value"}); err != nil {
		t.Fatal(err)
	}
	reader, err := comments.BindPage(comments.PageInputs{Database: a, Documents: a, Incoming: views{}, Profiles: views{}, Blocking: contentpolicy.New(t, a, verifiedReader{})})
	if err != nil {
		t.Fatal(err)
	}
	page := func(n int64, actor, token string) readplan.Read {
		return func(ctx context.Context) (readplan.Result, error) {
			rows, total, err := reader.Page(ctx, 1, n, 8, actor, token)
			if err != nil {
				return readplan.Result{}, err
			}
			// Keep the complete typed projection in the old/new equality oracle.
			// Named raw values retain omitted fields, explicit nulls and historical integers.
			facts := make([]map[string]any, len(rows))
			for i, row := range rows {
				facts[i] = map[string]any{"row": row}
				if row.Blocked != nil {
					facts[i]["isBlockedByOther"] = *row.Blocked
				}
			}
			return readplan.Result{Rows: facts, Total: total}, nil
		}
	}
	old := f.Measure(t, "comment.auth-deep.old", page(20, "viewer", "token"))
	anon := f.Measure(t, "comment.anon-first.old", page(1, "", ""))
	if err := persistence.Ensure(f.Context, f.DB, a); err != nil {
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

type views struct{}

func (views) IncomingBlockSourceV1() string { return "fixture_block_incoming" }
func (views) PublicAuthorSourceV1() string  { return "fixture_public_authors" }
