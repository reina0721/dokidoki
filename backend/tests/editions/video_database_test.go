package editions_test

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/reina0721/dokidoki/backend/tests/editions/testdata/communityfacts"
	"github.com/reina0721/dokidoki/backend/tests/editions/testdata/videofacts"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func (d identityDatabase) video(op string, id int64) videofacts.State {
	return d.invoke(identityAction{Video: &videofacts.Request{Op: op, ID: id}}).Video
}
func (d identityDatabase) seedVideo(t *testing.T) {
	t.Helper()
	paths := slices.Concat(communityPaths, libraryPaths, []string{"/video/upload", "/video/pending", "/video/pending/approved", "/video/delete"})
	d.invoke(identityAction{Community: &communityfacts.Request{Op: "seed-identities", Paths: paths}})
	raw, err := os.ReadFile(filepath.Join("..", "..", "tools", "retentionviews", "views.json"))
	if err != nil {
		t.Fatal(err)
	}
	var views []json.RawMessage
	if err = json.Unmarshal(raw, &views); err != nil {
		t.Fatal(err)
	}
	for _, raw := range views {
		var v struct{ Create string }
		if err = json.Unmarshal(raw, &v); err != nil {
			t.Fatal(err)
		}
		if v.Create == "retention-videos-archive" {
			d.invoke(identityAction{Video: &videofacts.Request{Op: "setup", View: string(raw)}})
			return
		}
	}
	t.Fatal("archive view not found")
}
func videoSQL(t *testing.T, db *sql.DB, q videofacts.Request) (s videofacts.State) {
	t.Helper()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(q.Op, err)
		}
	}
	row := func(query string, args []any, out ...any) bool {
		t.Helper()
		err := db.QueryRow(query, args...).Scan(out...)
		if errors.Is(err, sql.ErrNoRows) {
			return false
		}
		if err != nil {
			t.Fatal(q.Op, err)
		}
		return true
	}
	id := q.ID
	switch q.Op {
	case "upload-evidence":
		f := q.Receipt
		row("SELECT count(*) FROM asset_upload_receipts c JOIN asset_reservations a ON a.id=c.reservation WHERE a.owner='1' AND a.purpose='video-stream' AND c.version=? AND c.bytes=? AND c.object=? AND c.playback=?", []any{f.Version, f.Bytes, f.Object, f.Playback}, &s.Confirmed)
		row("SELECT count(*) FROM asset_references WHERE asset=?", []any{f.Playback}, &s.References)
	case "setup":
		exec("UPDATE accounts SET bootstrap_hint='hint-reader' WHERE uuid='reader'")
	case "expire":
		exec("UPDATE video_index_repairs SET due_ms=0,sync_until=0 WHERE kvid=? AND state IN('waiting','running')", id)
	case "reject-stream-reference":
		exec("CREATE TRIGGER reject_video_part BEFORE INSERT ON asset_references WHEN NEW.purpose='video-stream' BEGIN SELECT RAISE(ABORT,'fixture'); END")
	case "allow-stream-reference":
		exec("DROP TRIGGER reject_video_part")
	case "lower-counter":
		exec("UPDATE video_number_counter SET value=0 WHERE singleton=1")
	case "revoke":
		exec("UPDATE accounts SET token='changed' WHERE uuid='reader'")
	case "restore":
		exec("UPDATE accounts SET token='session-reader' WHERE uuid='reader'")
	case "state":
		args := []any{id}
		s.Live = row("SELECT pending_review,coalesce(json_extract(doc_json,'$.image'),''),coalesce(json_extract(doc_json,'$.videoPart[0].link'),'') FROM videos WHERE kvid=?", args, &s.Pending, &s.Image, &s.Part)
		s.Archived = row("SELECT coalesce(json_extract(doc_json,'$._operatorUid_'),0),coalesce(json_extract(doc_json,'$._operatorUUID_'),'') FROM video_archives WHERE kvid=?", args, &s.ArchiveActor, &s.Actor)
		row("SELECT value FROM video_number_counter WHERE singleton=1", nil, &s.Counter)
		row("SELECT count(*) FROM video_archives", nil, &s.Archives)
		row("SELECT generation,state,attempts,dirty FROM video_index_repairs WHERE kvid=?", args, &s.Generation, &s.Intent, &s.Attempts, &s.Dirty)
		row("SELECT count(*),coalesce(sum(entity_stage='archived'),0),coalesce(max(CASE WHEN slot='cover' THEN source END),''),coalesce(max(CASE WHEN slot='part/0' THEN source END),'') FROM asset_references WHERE entity=?", []any{fmt.Sprintf("video/%d", id)}, &s.References, &s.ArchivedRefs, &s.ImageSource, &s.PartSource)
		row("SELECT count(*),coalesce(max(anchor_json),'') FROM history_entries WHERE category='video' AND owner_uuid='reader' AND entry_id=?", []any{fmt.Sprint(id)}, &s.History, &s.Anchor)
		row("SELECT count(*) FROM watch_facts WHERE owner_uuid='reader' AND kvid=?", args, &s.Watch)
		row("SELECT revision FROM video_index_inventory WHERE slot=1", nil, &s.InventoryRevision)
	default:
		t.Fatal("unknown video witness", q.Op)
	}
	return
}
