package editions_test

import (
	"database/sql"
	"github.com/reina0721/dokidoki/backend/tests/editions/testdata/libraryfacts"
	"testing"
)

var libraryPaths = []string{"/video/upvote", "/video/upvote/cancel", "/video/downvote", "/video/downvote/cancel", "/user/update/info", "/video/tus", "/video/tag/create", "/video/comment/emit", "/video/comment/upvote", "/video/comment/downvote", "/video/comment/upvote/cancel", "/video/comment/downvote/cancel", "/video/comment/deleteSelfComment", "/video/comment/adminDeleteComment", "/video/danmaku/emit", "/video/cover/preUpload"}

func (d identityDatabase) library(op string) libraryfacts.State {
	return d.invoke(identityAction{Library: &libraryfacts.Request{Op: op, Paths: libraryPaths}}).Library
}
func librarySQL(t *testing.T, db *sql.DB, a libraryfacts.Request) (s libraryfacts.State) {
	t.Helper()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(a.Op, err)
		}
	}
	read := func(q string, dest ...any) {
		t.Helper()
		if err := db.QueryRow(q).Scan(dest...); err != nil {
			t.Fatal(a.Op, err)
		}
	}
	switch a.Op {
	case "break-reference":
		exec("CREATE TRIGGER reject_avatar_reference BEFORE INSERT ON asset_references BEGIN SELECT RAISE(ABORT,'fixture'); END")
	case "allow-reference":
		exec("DROP TRIGGER reject_avatar_reference")
	case "seed":
		exec("UPDATE accounts SET bootstrap_hint='hint-reader' WHERE uuid='reader'")
		for i, path := range a.Paths {
			exec("INSERT INTO rbac_role_paths(role_id,ordinal,path) SELECT row_id,?,? FROM rbac_roles WHERE name='community'", 100+i, path)
		}
		exec("UPDATE videos SET doc_json=json_set(doc_json,'$.uploaderId',3) WHERE kvid IN(9,10)")
		exec("INSERT INTO video_votes(direction,video_id,uuid,uid,invalid,voted_ms,edited_ms) VALUES(0,9,'foreign',1,0,14,14),(0,9,NULL,1,0,21,21)")
	case "clear-floor":
		exec("DELETE FROM comment_floors WHERE video_id=9")
	case "rotate":
		exec("UPDATE accounts SET token='rotated' WHERE uuid='reader'")
	case "state":
		rows, err := db.Query("SELECT direction,video_id,uuid,uid,invalid,voted_ms,edited_ms FROM video_votes ORDER BY video_id,direction,uuid")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var v libraryfacts.Vote
			var uuid sql.NullString
			if err = rows.Scan(&v.Down, &v.Video, &uuid, &v.UID, &v.Invalid, &v.Voted, &v.Edited); err != nil {
				t.Fatal(err)
			}
			v.UUID = uuid.String
			s.Votes = append(s.Votes, v)
		}
		if err = rows.Err(); err != nil {
			t.Fatal(err)
		}
		for table, n := range map[string]*int64{"video_comments": &s.Comments, "removed_video_comments": &s.Removed, "comment_ballots": &s.Ballots, "danmaku_messages": &s.Danmaku, "favorites": &s.Favorites, "history_entries": &s.Histories, "video_tags": &s.Tags, "asset_references": &s.References, "asset_reservations": &s.Reservations} {
			read("SELECT count(*) FROM "+table, n)
		}
		read("SELECT coalesce(max(floor),0) FROM comment_floors WHERE video_id=9", &s.Floors)
		read("SELECT coalesce(json_extract(doc_json,'$.avatar'),'') FROM profiles WHERE uuid='reader'", &s.Avatar)
		read("SELECT coalesce((SELECT asset FROM asset_references WHERE slot='avatar' AND owner='1'),'')", &s.Asset)
		read("SELECT coalesce((SELECT anchor_json FROM history_entries WHERE owner_uuid='reader' AND category='video' AND entry_id='9'),''),coalesce((SELECT json_extract(wire_id,'$') FROM history_entries WHERE owner_uuid='reader' AND category='video' AND entry_id='9'),'')", &s.Anchor, &s.HistoryID)
	default:
		t.Fatal("unknown library observation", a.Op)
	}
	return
}
