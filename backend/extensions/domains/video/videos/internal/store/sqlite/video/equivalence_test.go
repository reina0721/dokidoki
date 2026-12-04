package video

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/sqlite/assetuses"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/sqlite/feed"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/sqlite/publication"
	_ "modernc.org/sqlite"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type dbHost struct{ db *sql.DB }
type scope struct{}

func (h dbHost) Runner(ctx context.Context) (publication.Runner, error) {
	if tx, ok := ctx.Value(scope{}).(*sql.Tx); ok {
		return tx, ctx.Err()
	}
	return h.db, ctx.Err()
}
func (h dbHost) View(ctx context.Context) (transaction.View, error) {
	if _, ok := ctx.Value(scope{}).(*sql.Tx); ok {
		return transaction.Active, ctx.Err()
	}
	return transaction.Public, ctx.Err()
}
func (h dbHost) Within(ctx context.Context, fn func(context.Context) error) error {
	tx, e := h.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = fn(context.WithValue(ctx, scope{}, tx)); e != nil {
		return e
	}
	return tx.Commit()
}

type ruleSource struct{ set RuleSet }

func (r ruleSource) ForHint(context.Context, int64, string) (RuleSet, error) { return r.set, nil }
func (r ruleSource) CompileContentText(RuleSet) (func(*string, *string) (bool, error), error) {
	return func(author, title *string) (bool, error) { return title == nil || *title != "blocked", nil }, nil
}
func database(t *testing.T) (Reader, publication.Store, dbHost) {
	t.Helper()
	db, e := sql.Open("sqlite", filepath.Join(t.TempDir(), "catalog.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	for _, stmts := range [][]string{feed.Schema(), assetuses.Schema(), publication.Schema(), {
		`CREATE TABLE authors(uuid,uid,doc_json,identity,revision)`,
		`CREATE VIEW legacy_tag AS SELECT uid,doc_json AS payload FROM authors`,
		`CREATE TABLE inbound(owner_uuid,target_uuid)`,
		`INSERT INTO authors VALUES('u',7,'{"_id":"profile","UUID":"u","uid":7,"username":"owner","userNickname":null,"gender":"custom","olderUnlistedKey":{"number":9007199254740993}}','profile-key',1)`,
	}} {
		for _, stmt := range stmts {
			if _, e = db.Exec(stmt); e != nil {
				t.Fatal(stmt, e)
			}
		}
	}
	h := dbHost{db}
	return Reader{DB: h, Tx: h, Boundary: h, Rules: ruleSource{}, DetailSource: "authors", AuthorSource: "authors", TagSource: "legacy_tag", IncomingSource: "inbound"}, publication.Store{DB: h}, h
}
func TestSQLiteVideoWriteAndVersionedProjection(t *testing.T) {
	ctx := t.Context()
	r, s, h := database(t)
	if _, e := h.db.Exec("UPDATE video_number_counter SET value=8"); e != nil {
		t.Fatal(e)
	}
	id := int64(10)
	part := 0.0
	f := false
	sub := api.Submission{Title: "submitted", Now: 23, Parts: []api.Part{{WireID: "111111111111111111111111", ID: &part, Title: "episode", Link: "one"}}, Tags: []api.TagSnapshot{{ID: "222222222222222222222222", TagID: 2, TagNameList: []api.TagLanguage{{ID: "333333333333333333333333", Lang: "zh", TagName: []api.TagName{{ID: "444444444444444444444444", Name: "固定", IsDefault: &f}}}}}}}
	submit := func(tx context.Context) error {
		n, e := s.AllocateVideoNumber(tx)
		if e != nil {
			return e
		}
		if n != id {
			t.Fatalf("reserved ID: %d", n)
		}
		return s.InsertSubmission(tx, id, 7, "u", sub)
	}
	sentinel := errors.New("rollback")
	if e := h.Within(ctx, func(tx context.Context) error {
		if e := submit(tx); e != nil {
			return e
		}
		return sentinel
	}); !errors.Is(e, sentinel) {
		t.Fatal(e)
	}
	if e := h.Within(ctx, submit); e != nil {
		t.Fatal(e)
	}
	pending, e := r.PendingVideoList(ctx)
	if e != nil || len(pending) != 1 || pending[0]["uploader"] != "owner" {
		t.Fatal(pending, e)
	}
	p, e := s.ReadForModeration(ctx, id, api.Approve)
	if e != nil || p.Published || p.Uploader != "u" {
		t.Fatal(p, e)
	}
	if e = h.Within(ctx, func(tx context.Context) error {
		changed, e := s.FinalizeReview(tx, id, p, api.Approve, 1, "op", time.Unix(1, 0))
		if !changed {
			t.Fatal("not approved")
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.FinalizeReview(ctx, id, p, api.Approve, 1, "op", time.Time{}); !errors.Is(e, transaction.ErrConflict) {
		t.Fatal(e)
	}
	proof, ok, e := r.Revision(ctx, id)
	if e != nil || !ok {
		t.Fatal(proof, ok, e)
	}
	data, ok, e := r.Public(ctx, id, proof)
	if e != nil || !ok {
		t.Fatal(ok, e)
	}
	doc, e := r.Materialize(data)
	if e != nil || doc["title"] != "submitted" || doc["uploaderInfo"].(record)["gender"] != nil {
		t.Fatal(doc, e)
	}
	tagged, e := r.ByTags(ctx, []float64{2})
	if e != nil || len(tagged) != 1 || tagged[0]["id"] != tagged[0]["_id"] || tagged[0]["videoPart"].([]any)[0].(record)["id"] != json.Number("0") || tagged[0]["videoTagList"].([]any)[0].(record)["id"] != "222222222222222222222222" {
		t.Fatal(tagged, e)
	}
	authorPayload, err := json.Marshal(tagged[0]["uploaderInfo"])
	if err != nil || !strings.Contains(string(authorPayload), `"olderUnlistedKey":{"number":9007199254740993}`) {
		t.Fatal(string(authorPayload), err)
	}
	if _, e = h.db.Exec("UPDATE authors SET revision=revision+1"); e != nil {
		t.Fatal(e)
	}
	if _, ok, e := r.Public(ctx, id, proof); e != nil || ok {
		t.Fatal(ok, e)
	}
	p, e = s.ReadForModeration(ctx, id, api.Remove)
	if e != nil {
		t.Fatal(e)
	}
	if e = h.Within(ctx, func(tx context.Context) error {
		_, e := s.FinalizeReview(tx, id, p, api.Remove, 1, "op", time.UnixMilli(77))
		if e != nil {
			return e
		}
		return sentinel
	}); !errors.Is(e, sentinel) {
		t.Fatal(e)
	}
	if ok, e = r.ExistsResult(ctx, id); e != nil || !ok {
		t.Fatal(ok, e)
	}
	if e = h.Within(ctx, func(tx context.Context) error {
		_, e := s.FinalizeReview(tx, id, p, api.Remove, 1, "op", time.UnixMilli(77))
		return e
	}); e != nil {
		t.Fatal(e)
	}
	var archive string
	if e = h.db.QueryRow("SELECT doc_json FROM video_archives WHERE kvid=?", id).Scan(&archive); e != nil {
		t.Fatal(e)
	}
	row, e := decode([]byte(archive))
	if e != nil || row["_operatorUUID_"] != "op" || row["editDateTime"] != json.Number("77") {
		t.Fatal(row, e)
	}
	if ok, e = r.ExistsResult(ctx, id); e != nil || ok {
		t.Fatal(ok, e)
	}
}
func TestSQLiteVideoHomeWindowsAndAmbiguousHistoricalCards(t *testing.T) {
	r, _, h := database(t)
	ctx := t.Context()
	for i := 1; i <= 101; i++ {
		author := "u"
		title := "visible"
		if i == 100 {
			author = "missing"
		}
		if i == 1 {
			title = "blocked"
		}
		_, e := h.db.Exec(`INSERT INTO videos(kvid,uploader_uuid,pending_review,compat_ordinal,doc_json) VALUES(?,?,0,?,json_object('videoId',?,'uploaderId',7,'uploaderUUID',?,'title',?,'watchedCount',9007199254740993,'image',NULL,'uploadDate',?))`, i, author, i, i, author, title, i)
		if e != nil {
			t.Fatal(e)
		}
	}
	feed, e := r.Home(ctx, 0, "")
	if e != nil || len(feed) != 99 || feed[0]["videoId"] != json.Number("99") {
		t.Fatal(len(feed), e)
	}
	_, e = h.db.Exec("INSERT INTO inbound VALUES('u','viewer')")
	if e != nil {
		t.Fatal(e)
	}
	r.Rules = ruleSource{RuleSet{Viewer: "viewer", Keywords: []string{"blocked"}}}
	feed, e = r.Home(ctx, 9, "hint")
	if e != nil || len(feed) != 99 || feed[0]["videoId"] != json.Number("101") || feed[0]["isBlockedByOther"] != true {
		t.Fatal(len(feed), e)
	}
	if _, e = h.db.Exec(`INSERT INTO videos(kvid,uploader_uuid,pending_review,compat_ordinal,doc_json) VALUES(222,'u',0,222,'{"videoId":10,"uploaderUUID":"u","title":"duplicate"}')`); e != nil {
		t.Fatal(e)
	}
	found, e := r.ExistsResult(ctx, 10)
	if e != nil || found {
		t.Fatal(found, e)
	}
	matches, e := r.ByKeywords(ctx, []int64{2, 100, 10, 2})
	if e != nil || len(matches) != 2 || matches[0]["videoId"] != json.Number("2") || matches[0]["watchedCount"] != json.Number("9007199254740993") || matches[1]["title"] != "visible" {
		t.Fatal(matches, e)
	}
	by, e := r.ByAuthor(ctx, 7)
	if e != nil || len(by) != 101 {
		t.Fatal(len(by), e)
	}
	if _, ok, e := r.Revision(ctx, 10); e != nil || ok {
		t.Fatal(ok, e)
	}
}

func TestSQLiteVideoOrderedChildrenFollowDirectEditsAndArchive(t *testing.T) {
	ctx := t.Context()
	r, s, h := database(t)
	if _, e := h.db.Exec("PRAGMA journal_mode=WAL"); e != nil {
		t.Fatal(e)
	}
	const id = 37
	sub := api.Submission{Title: "ordered", Parts: []api.Part{
		{WireID: "111111111111111111111111", Title: "one"}, {WireID: "222222222222222222222222", Title: "two"}},
		Tags: []api.TagSnapshot{{ID: "333333333333333333333333", TagID: 5}, {ID: "444444444444444444444444", TagID: 7}}}
	if e := h.Within(ctx, func(tx context.Context) error { return s.InsertSubmission(tx, id, 7, "u", sub) }); e != nil {
		t.Fatal(e)
	}
	proof, e := s.ReadForModeration(ctx, id, api.Approve)
	if e != nil {
		t.Fatal(e)
	}
	if e = h.Within(ctx, func(tx context.Context) error {
		_, e := s.FinalizeReview(tx, id, proof, api.Approve, 1, "op", time.Time{})
		return e
	}); e != nil {
		t.Fatal(e)
	}
	for _, stmt := range []string{"DELETE FROM video_parts WHERE video_key=37", "UPDATE video_tag_snapshot SET snapshot='{}' WHERE video_key=37", "INSERT INTO video_parts(video_key,ordinal,snapshot) VALUES(37,3,'null')"} {
		if _, e = h.db.Exec(stmt); e == nil {
			t.Fatal("child diverged independently", stmt)
		}
	}
	const newParts = `[{"videoPartTitle":"two","oldExtension":null},{"videoPartTitle":"first now second","_id":"222222222222222222222220","id":8}]`
	const newTags = `[{"tagId":7,"extra":"frozen"},null,{"tagId":9}]`
	// A concurrent reader sees all old child rows, while the independent writer
	// atomically publishes both replacement arrays (including the null element).
	if e = h.Within(ctx, func(tx context.Context) error {
		old, ok, e := r.FindDetail(tx, id)
		if e != nil || !ok {
			t.Fatal(old, ok, e)
		}
		_, e = h.db.Exec(`UPDATE videos SET doc_json=json_set(doc_json,'$.videoPart',json(?),'$.videoTagList',json(?)) WHERE kvid=?`, newParts, newTags, id)
		if e != nil {
			return e
		}
		again, ok, e := r.FindDetail(tx, id)
		if e != nil || !ok || again["videoPart"].([]any)[0].(record)["videoPartTitle"] != "one" {
			t.Fatal(again, ok, e)
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	var liveParts, liveTags int
	if e = h.db.QueryRow("SELECT (SELECT count(*) FROM video_parts WHERE video_key=37),(SELECT count(*) FROM video_tag_snapshot WHERE video_key=37)").Scan(&liveParts, &liveTags); e != nil || liveParts != 2 || liveTags != 3 {
		t.Fatal(liveParts, liveTags, e)
	}
	row, ok, e := r.FindDetail(ctx, id)
	if e != nil || !ok {
		t.Fatal(ok, e)
	}
	items := row["videoPart"].([]any)
	if len(items) != 2 || items[0].(record)["videoPartTitle"] != "two" || items[1].(record)["id"] != json.Number("8") {
		t.Fatal(items)
	}
	if v, exists := items[0].(record)["oldExtension"]; !exists || v != nil {
		t.Fatal(items)
	}
	idx, published, e := s.ReadAuthoritative(ctx, id)
	if e != nil || !published || string(idx.Tags) != newTags {
		t.Fatal(string(idx.Tags), published, e)
	}
	if _, e = h.db.Exec("UPDATE videos SET invalid_feed_fields=json_object('title',1) WHERE kvid=37"); e != nil {
		t.Fatal(e)
	}
	p, e := s.ReadForModeration(ctx, id, api.Remove)
	if e != nil || p.Source.EncodingError == nil {
		t.Fatal(p, e)
	}
	if e = h.Within(ctx, func(tx context.Context) error {
		_, e := s.FinalizeReview(tx, id, p, api.Remove, 1, "op", time.UnixMilli(65))
		return e
	}); e != nil {
		t.Fatal(e)
	}
	var parts, tags string
	if e = h.db.QueryRow(`SELECT doc_json -> '$.videoPart',doc_json -> '$.videoTagList' FROM video_archives WHERE kvid=37`).Scan(&parts, &tags); e != nil || parts != newParts || tags != newTags {
		t.Fatal(parts, tags, e)
	}
	var marker, root int
	if e = h.db.QueryRow(`SELECT json_extract(invalid_fields,'$.title'),EXISTS(SELECT 1 FROM json_each(typed_ids) WHERE value='$') FROM video_archive_metadata WHERE kvid=37`).Scan(&marker, &root); e != nil || marker != 1 || root != 1 {
		t.Fatal(marker, root, e)
	}
	// A pre-normalization import can contain a literal null or a missing array.
	if _, e = h.db.Exec(`INSERT INTO videos(kvid,uploader_uuid,pending_review,compat_ordinal,doc_json) VALUES(501,'u',0,501,'{"videoId":501,"uploaderUUID":"u","videoPart":null}')`); e != nil {
		t.Fatal(e)
	}
	row, ok, e = r.FindDetail(ctx, 501)
	if e != nil || !ok {
		t.Fatal(row, ok, e)
	}
	if value, found := row["videoPart"]; !found || value != nil {
		t.Fatal(row)
	}
	if _, found := row["videoTagList"]; found {
		t.Fatal(row)
	}
}
