package editions_test

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/reina0721/dokidoki/backend/tests/editions/testdata/communityfacts"
	"testing"
)

func (d identityDatabase) group(op, id string) communityfacts.State {
	return d.invoke(identityAction{Community: &communityfacts.Request{Op: op, Group: id, Paths: communityPaths}}).Community
}

var communityPaths = []string{"/feed/following", "/feed/createFeedGroup", "/feed/addNewUid2FeedGroup", "/feed/createOrEditFeedGroupInfo", "/feed/administratorApproveFeedGroupInfoChange", "/feed/administratorDeleteFeedGroup"}

func communitySQL(t *testing.T, db *sql.DB, a communityfacts.Request) (s communityfacts.State) {
	t.Helper()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(a.Op, err)
		}
	}
	read := func(query string, args []any, dest ...any) {
		t.Helper()
		err := db.QueryRow(query, args...).Scan(dest...)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			t.Fatal(a.Op, err)
		}
	}
	switch a.Op {
	case "seed", "seed-identities":
		exec("INSERT INTO rbac_roles(uuid,name) VALUES('community-role','community')")
		for i, path := range a.Paths {
			exec("INSERT INTO rbac_role_paths(role_id,ordinal,path) SELECT row_id,?,? FROM rbac_roles WHERE name='community'", i, path)
		}
		for i, name := range []string{"reader", "orphan", "second", "guest"} {
			exec("INSERT INTO accounts(uuid,uid,token,roles_form) VALUES(?,?,?,'array')", name, i+1, "session-"+name)
			exec("INSERT INTO account_role(account_key,role_key,ordinal) VALUES(?,'community',0)", name)
			if name != "orphan" {
				exec("INSERT INTO profiles(uuid,uid,username,doc_json) VALUES(?,?,?,json_object('_id',?,'UUID',?,'uid',?,'username',?))", name, i+1, name, name+"-row", name, i+1, name)
			}
		}
		exec("INSERT INTO profile_settings(uuid,uid,doc_json) VALUES('reader',1,'{}')")
		if a.Op == "seed-identities" {
			break
		}
		exec("INSERT INTO video_tags(tag_key,tag_id,doc_json) VALUES(3,3,'{\"_id\":\"tag-row\",\"tagId\":3,\"tagName\":\"topic\"}')")
		for _, v := range []struct {
			key     int
			owner   string
			pending bool
		}{{8, "orphan", false}, {9, "second", false}, {10, "second", true}} {
			exec(`INSERT INTO videos(kvid,uploader_uuid,pending_review,compat_ordinal,doc_json) VALUES(?,?,?,?,json_object('_id',?,'videoId',?,'title',?,'uploadDate',7,'privateSentinel','private'))`, v.key, v.owner, v.pending, v.key, fmt.Sprint("v", v.key), v.key, fmt.Sprint("title", v.key))
		}
	case "capacity":
		tx, err := db.BeginTx(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		for i := 1; i <= communityfacts.CapacityRows; i++ {
			value := communityfacts.CapacityValue(i)
			if _, err = tx.Exec("INSERT INTO block_rules(wire_id,owner_uuid,kind,value,created_ms) VALUES(json_quote(?),'reader','keyword',?,?)", value, value, i); err != nil {
				t.Fatal(err)
			}
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
	case "legacy-groups":
		exec(`INSERT INTO feed_groups(wire_id,doc_json,members_form) VALUES('9007199254740993','{"feedGroupUuid":"legacy","feedGroupCreatorUuid":"reader","customCover":null,"extra":{"n":9007199254740993}}','missing'),('"limit"','{"feedGroupUuid":"saturated","feedGroupCreatorUuid":"reader"}','array')`)
		exec(`WITH RECURSIVE n(i) AS(VALUES(0) UNION ALL SELECT i+1 FROM n WHERE i<9999) INSERT INTO feed_group_members(group_row,ordinal,uuid) SELECT g.row_id,i,printf('member-%d',i) FROM feed_groups g,n WHERE g.group_uuid='saturated'`)
	case "private":
		exec(`UPDATE profile_settings SET doc_json='{"userPrivaryVisibilitiesSetting":[{"privaryId":"privacy.follow","visibilitiesType":"private"}]}' WHERE uuid='reader'`)
	case "approve":
		exec("UPDATE videos SET pending_review=0 WHERE kvid=10")
	case "hide":
		exec("UPDATE videos SET pending_review=1 WHERE kvid=9")
	case "break-reference":
		exec("CREATE TRIGGER reject_group_reference BEFORE INSERT ON asset_references BEGIN SELECT RAISE(ABORT,'fixture'); END")
		exec("CREATE TRIGGER reject_group_reference_update BEFORE UPDATE ON asset_references BEGIN SELECT RAISE(ABORT,'fixture'); END")
	case "allow-reference":
		exec("DROP TRIGGER reject_group_reference")
		exec("DROP TRIGGER reject_group_reference_update")
	case "state":
		for table, n := range map[string]*int64{"follow_edges": &s.Follows, "follow_archive": &s.Unfollows, "block_rules": &s.Blocks, "block_archive": &s.Unblocks, "feed_groups": &s.Groups, "asset_reservations": &s.Reservations, "asset_references": &s.References} {
			read("SELECT count(*) FROM "+table, nil, n)
		}
		var raw string
		read("SELECT group_uuid,coalesce(custom_cover,''),(SELECT json_group_array(uuid ORDER BY ordinal) FROM feed_group_members WHERE group_row=g.row_id) FROM feed_groups g WHERE group_uuid=?", []any{a.Group}, &s.GroupID, &s.Cover, &raw)
		if raw != "" {
			if err := json.Unmarshal([]byte(raw), &s.Members); err != nil {
				t.Fatal(err)
			}
		}
		read("SELECT asset FROM asset_references WHERE entity=? AND slot='cover'", []any{"group/" + a.Group}, &s.Asset)
	default:
		t.Fatal("unexpected community operation", a.Op)
	}
	return
}
