package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/discussion"
	"strings"
	"sync"
	"testing"
	"time"
)

type sender struct {
	h       host
	missing bool
}

func (s sender) CommentSender(ctx context.Context, uid int64) (map[string]any, error) {
	if e := s.h.RequireJoined(ctx); e != nil {
		return nil, e
	}
	if s.missing {
		return nil, nil
	}
	return map[string]any{"_id": 77, "username": "joined"}, nil
}
func TestSQLiteCommentFloorVoteArchiveAndRepair(t *testing.T) {
	h := fixture(t)
	ctx := t.Context()
	db := h.db
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := db.Exec(q, args...); e != nil {
			t.Fatal(e)
		}
	}
	integer := func(q string, args ...any) int64 {
		t.Helper()
		var n int64
		if e := db.QueryRow(q, args...).Scan(&n); e != nil {
			t.Fatal(e)
		}
		return n
	}
	p := visibility{viewer: "viewer"}
	s := Store{DB: h, Tx: h, Profiles: p, Incoming: p, Blocking: p}
	w := discussion.Writes{Records: s, Profiles: sender{h: h, missing: true}, Transactions: h}
	exec(`INSERT INTO removed_video_comments(video_id,comment_index,comment_route,doc_json) VALUES(9,7,'9.7','{}')`)
	_, e := w.Publish(ctx, "author", 64, 9, "should roll back")
	if !errors.Is(e, api.ErrCommentSender) || integer("SELECT count(*) FROM comment_floors") != 0 || integer("SELECT count(*) FROM video_comments") != 0 {
		t.Fatal("sender rollback", e)
	}
	w.Profiles = sender{h: h}
	row, e := w.Publish(ctx, "author", 64, 9, "old")
	if e != nil || string(row.Route) != `"9.8"` || string(row.User) != `{"username":"joined"}` {
		t.Fatal(row, e)
	}
	var id string
	if e = json.Unmarshal(row.ID, &id); e != nil || len(id) != 24 {
		t.Fatal(e, id)
	}
	exec(`INSERT INTO comment_ballots(video_id,comment_id,uid,uuid,down,invalid,deleted) VALUES(9,?,1,'viewer',0,0,1),(9,?,64,'author',1,0,0),(9,?,64,'author',1,0,0)`, id, strings.ToUpper(id), id)
	changed, e := s.Vote(ctx, 9, 64, "author", strings.ToUpper(id), false, true)
	if e != nil || !changed || integer(`SELECT count(*) FROM comment_ballots WHERE invalid=0 AND deleted=0 AND down=0`) != 1 || integer(`SELECT count(*) FROM comment_ballots WHERE invalid=0 AND deleted=0 AND down=1`) != 0 {
		t.Fatal(changed, e)
	}
	changed, e = s.Vote(ctx, 9, 64, "author", id, false, true)
	if e != nil || changed {
		t.Fatal(changed, e)
	}
	exec(`INSERT INTO fixture_author(uuid,username_json) VALUES('author','"first"'),('author','null')`)
	exec(`INSERT INTO fixture_incoming VALUES('author','viewer')`)
	if _, e = w.Publish(ctx, "missing", 64, 9, "hidden"); e != nil {
		t.Fatal(e)
	}
	rows, n, e := s.Page(ctx, 9, 2, 1, "viewer", "token")
	if e != nil || n != 1 || len(rows) != 1 || rows[0].Blocked == nil || !*rows[0].Blocked || rows[0].Upvoted == nil || !*rows[0].Upvoted || rows[0].Children != nil {
		t.Fatal(rows, n, e)
	}
	if e = s.RemoveComment(ctx, "other", 2, 9, "9.8", false); !errors.Is(e, api.ErrCommentOwner) {
		t.Fatal(e)
	}
	exec(`CREATE TRIGGER reject_archive BEFORE INSERT ON removed_video_comments BEGIN SELECT RAISE(ABORT,'archive rejected'); END`)
	if e = s.RemoveComment(ctx, "other", 2, 9, "9.8", true); e == nil || integer(`SELECT count(*) FROM video_comments WHERE id=?`, id) != 1 {
		t.Fatal("non-atomic archive", e)
	}
	exec("DROP TRIGGER reject_archive")
	if e = s.RemoveComment(ctx, "admin", 2, 9, "9.8", true); e != nil || integer(`SELECT json_extract(doc_json,'$._operatorUid_') FROM removed_video_comments WHERE id=?`, id) != 2 {
		t.Fatal(e)
	}
	findings, e := Inspection(h).Inspect(ctx)
	if e != nil || len(findings) != 5 {
		t.Fatal(findings, e)
	}
	for _, f := range findings {
		if f.Count != 1 {
			t.Fatal(f)
		}
	}
	counts, e := Retention(h).Count(ctx, time.Time{})
	if e != nil || len(counts) != 7 || counts[0].Count != 2 {
		t.Fatal(counts, e)
	}
	exec("DELETE FROM comment_floors")
	repair, e := Repair(h, h)
	if e != nil {
		t.Fatal(e)
	}
	begin := maintenance.Checkpoint{Owner: repair.ID, Version: 1}
	if _, _, e = repair.Step(ctx, begin, maintenance.Batch{Limit: 1, Apply: true}); e == nil {
		t.Fatal("unjoined repair")
	}
	for _, apply := range []bool{false, true} {
		pos := begin
		for {
			var done bool
			e = h.Within(ctx, func(tx context.Context) error {
				var e error
				pos, done, e = repair.Step(tx, pos, maintenance.Batch{Limit: 1, Apply: apply})
				return e
			})
			if e != nil {
				t.Fatal(e)
			}
			if done {
				if pos.Pending != 1 || pos.Invalid != 0 {
					t.Fatal(pos)
				}
				break
			}
		}
		if !apply && integer("SELECT count(*) FROM comment_floors") != 0 {
			t.Fatal("dry run wrote")
		}
	}
	if integer("SELECT floor FROM comment_floors WHERE video_id=9") != 9 {
		t.Fatal("high water lost")
	}
	var wg sync.WaitGroup
	fail := make(chan error, 4)
	for range 4 {
		wg.Go(func() { _, e := w.Publish(ctx, "author", 64, 9, "parallel"); fail <- e })
	}
	wg.Wait()
	close(fail)
	for e := range fail {
		if e != nil {
			t.Fatal(e)
		}
	}
	if integer("SELECT floor FROM comment_floors WHERE video_id=9") != 13 {
		t.Fatal("concurrent allocation lost")
	}
}

type unauthorizedView struct{}

func (unauthorizedView) PublicAuthorSourceV1() string { return "(SELECT uuid FROM accounts)" }
func TestCommentPageRequiresRegisteredIdentifier(t *testing.T) {
	h := fixture(t)
	p := visibility{}
	s := Store{DB: h, Tx: h, Profiles: unauthorizedView{}, Blocking: p, Incoming: p}
	rows, _, err := s.Page(t.Context(), 9, 1, 1, "", "")
	if err == nil || !strings.Contains(err.Error(), "owner projection identifier") || rows != nil {
		t.Fatal(rows, err)
	}
}
