package posting

import (
	"context"
	"database/sql"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/sqlite/feed"
	_ "modernc.org/sqlite"
	"path/filepath"
	"testing"
)

type source struct{ db *sql.DB }

func (s source) Runner(ctx context.Context) (Runner, error) { return s.db, ctx.Err() }
func TestPostingAuthorUsesUnrestrictedNumericID(t *testing.T) {
	db, e := sql.Open("sqlite", filepath.Join(t.TempDir(), "posting.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	for _, stmt := range append(feed.Schema(), Schema()...) {
		if _, e = db.Exec(stmt); e != nil {
			t.Fatal(e)
		}
	}
	_, e = db.Exec(`INSERT INTO videos(kvid,uploader_uuid,pending_review,compat_ordinal,doc_json) VALUES
 (12,'author',1,2,'{"videoId":12.5}'),(13,'text',0,1,'{"videoId":"12.5"}')`)
	if e != nil {
		t.Fatal(e)
	}
	s := Authors{DB: source{db}}
	ctx := context.Background()
	if author, e := s.PostingAuthor(ctx, 12.5); author != "author" || e != nil {
		t.Fatal(author, e)
	}
	if _, e := s.PostingAuthor(ctx, 12); !errors.Is(e, api.ErrNotFound) {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, e := s.PostingAuthor(ctx, 12.5); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
