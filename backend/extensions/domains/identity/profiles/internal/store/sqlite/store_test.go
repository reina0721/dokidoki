package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	_ "modernc.org/sqlite"
)

type host struct{ db *sql.DB }
type key struct{}

func (h host) Runner(ctx context.Context) (Runner, error) {
	if tx, ok := ctx.Value(key{}).(*sql.Tx); ok {
		return tx, nil
	}
	return h.db, nil
}
func (h host) RequireJoined(ctx context.Context) error {
	if _, ok := ctx.Value(key{}).(*sql.Tx); !ok {
		return transaction.ErrNotJoined
	}
	return nil
}
func (h host) Within(ctx context.Context, f func(context.Context) error) error {
	if h.RequireJoined(ctx) == nil {
		return f(ctx)
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(context.WithValue(ctx, key{}, tx)); err != nil {
		return err
	}
	return tx.Commit()
}

type references struct {
	host
	err error
}

func (r references) Attach(ctx context.Context, owner, purpose, entity, slot, name string) error {
	if err := r.RequireJoined(ctx); err != nil {
		return err
	}
	q, _ := r.Runner(ctx)
	_, err := q.ExecContext(ctx, "INSERT INTO avatar_refs VALUES(?,?,?,?,?)", owner, purpose, entity, slot, name)
	if err != nil {
		return err
	}
	return r.err
}

type source struct {
	profile.AccountSource
	profile.InvitationLinks
}

func (source) ReviewProfileSourceV1() string     { return "review_facts" }
func (source) ProfileInvitationSourceV1() string { return "invitation_facts" }
func fixture(t *testing.T) (Store, host) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "profiles.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, stmt := range append(Schema(), AliasSchema()...) {
		if _, err = db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	h := host{db}
	return Store{DB: h, Transactions: h, Boundary: h}, h
}
func TestSQLiteAvatarAndSettingsUseAtomicProfileWrites(t *testing.T) {
	s, h := fixture(t)
	ctx := t.Context()
	if err := s.Seed(ctx, "actor", 1, "A", nil, 7); !errors.Is(err, transaction.ErrNotJoined) {
		t.Fatal("seed outside transaction", err)
	}
	abort := errors.New("stop")
	if err := h.Within(ctx, func(tx context.Context) error {
		if err := s.Seed(tx, "actor", 1, "A", nil, 7); err != nil {
			return err
		}
		return abort
	}); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	if err := h.Within(ctx, func(tx context.Context) error { return s.Seed(tx, "actor", 1, "A", nil, 7) }); err != nil {
		t.Fatal(err)
	}
	_, err := h.db.Exec("CREATE TABLE avatar_refs(owner,purpose,entity,slot,name)")
	if err != nil {
		t.Fatal(err)
	}
	s.References = references{h, abort}
	if _, err := s.SaveUpdatedProfile(ctx, "actor", 1, profile.Fields{"avatar": "fixture", "signature": nil}); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	row, err := s.read(ctx, "SELECT doc_json FROM profiles WHERE uid=?", 1)
	if err != nil || row["avatar"] != nil {
		t.Fatal(row, err)
	}
	var count int
	if err := h.db.QueryRow("SELECT count(*) FROM avatar_refs").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	s.References = references{host: h}
	row, err = s.SaveUpdatedProfile(ctx, "actor", 1, profile.Fields{"avatar": "second", "signature": nil, "label": []map[string]any{{"labelName": "one"}}})
	if err != nil || row["avatar"] != "second" {
		t.Fatal(row, err)
	}
	if v, ok := row["signature"]; !ok || v != nil {
		t.Fatal("lost explicit null", row)
	}
	if _, ok := row["_publicDetailRevision"]; ok {
		t.Fatal("leaked internal revision")
	}
	var childID string
	if err := h.db.QueryRow(`SELECT json_extract(doc_json,'$.label[0]._id') FROM profiles WHERE uid=1`).Scan(&childID); err != nil || len(childID) != 24 {
		t.Fatal(childID, err)
	}
	if err := s.SaveSettings(ctx, "actor", 1, profile.Fields{"themeType": nil, "userPrivaryVisibilitiesSetting": []map[string]any{{"privaryId": "privary.follow", "visibilitiesType": "private"}}}); err != nil {
		t.Fatal(err)
	}
	settings, err := s.Settings(ctx, "actor")
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := settings["themeType"]; !ok || v != nil {
		t.Fatal("missing explicit null", settings)
	}
	privacy, err := s.RelationshipPrivacy(ctx, "actor")
	if err != nil || len(privacy) != 1 || privacy[0].Visibility != "private" {
		t.Fatal(privacy, err)
	}
	if _, err := s.SaveProfile(ctx, "actor", 1, profile.Fields{"label": []map[string]any{{"_id": "broken"}}}); err == nil {
		t.Fatal("accepted malformed displayed child key")
	}
	if err := s.Approve(ctx, "absent"); !errors.Is(err, profile.ErrMissing) {
		t.Fatalf("approval absence: %v", err)
	}
}
func TestSQLiteReviewCountsBeforeInvitationExpansionFiltersAfterPaging(t *testing.T) {
	s, h := fixture(t)
	ctx := t.Context()
	for _, stmt := range []string{
		"CREATE TABLE review_rows(uuid,uid,roles_json,doc_json)", "CREATE VIEW review_facts AS SELECT * FROM review_rows",
		"CREATE TABLE invitation_rows(assignee_uuid,code_json)", "CREATE VIEW invitation_facts AS SELECT * FROM invitation_rows",
		`INSERT INTO review_rows VALUES('u1',1,'["user"]','{"_id":9007199254740993,"UUID":"u1","uid":1}'),('u2',2,'["blocked"]','{"UUID":"u2","uid":2}'),('u3',3,'["user"]','{"UUID":"u3","uid":3}')`,
		`INSERT INTO invitation_rows VALUES('u1','"code"'),('u1','null')`,
	} {
		if _, err := h.db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.Within(ctx, func(tx context.Context) error {
		if err := s.Seed(tx, "u1", 1, "Alpha", nil, 3); err != nil {
			return err
		}
		return s.Seed(tx, "u2", 2, "Zed", nil, 4)
	}); err != nil {
		t.Fatal(err)
	}
	c := Composite{DB: h, PrivateViews: profile.PrivateViews{Tx: h, Accounts: source{}, Invitations: source{}}}
	rows, count, err := c.ReviewPage(ctx, api.ReviewQuery{Page: 1, Size: 6, Sort: "username"})
	if err != nil || count != 3 || len(rows) != 4 || rows[0].Username != nil {
		t.Fatalf("missing profile/expanded rows %v %d %v", len(rows), count, err)
	}
	if id, _ := json.Marshal(rows[1].ID); string(id) != "9007199254740993" {
		t.Fatalf("large id %s", id)
	}
	code1, _ := json.Marshal(rows[1].InvitationCode)
	code2, _ := json.Marshal(rows[2].InvitationCode)
	if string(code1) == string(code2) || (string(code1) != "null" && string(code2) != "null") {
		t.Fatal("explicit null/code collapsed", string(code1), string(code2))
	}
	uid := int64(2)
	rows, count, err = c.ReviewPage(ctx, api.ReviewQuery{Page: 1, Size: 1, Sort: "username", UID: &uid, PendingOnly: true})
	if err != nil || count != 1 || len(rows) != 0 {
		t.Fatal("filtered before historical page window", len(rows), count, err)
	}
	rows, count, err = c.ReviewPage(ctx, api.ReviewQuery{Page: 1, Size: 5, Sort: "username", BlockedOnly: true})
	if err != nil || count != 1 || len(rows) != 1 || rows[0].InvitationCode != nil {
		t.Fatal("blocked list expanded invitations", len(rows), count, err)
	}
}

func TestVideoProfileProofPreservesIdentityRevisionAndPublicFields(t *testing.T) {
	s, h := fixture(t)
	ctx := t.Context()
	for _, stmt := range VideoSchema() {
		if _, e := h.db.Exec(stmt); e != nil {
			t.Fatal(e)
		}
	}
	seed := func() {
		t.Helper()
		if err := h.Within(ctx, func(tx context.Context) error { return s.Seed(tx, "u", 1, "name", nil, 7) }); err != nil {
			t.Fatal(err)
		}
	}
	seed()
	proof := func() (string, int64, string) {
		t.Helper()
		var proof, raw string
		var rev int64
		if e := h.db.QueryRow("SELECT identity,revision,doc_json FROM profile_video_detail_v1 WHERE uuid='u'").Scan(&proof, &rev, &raw); e != nil {
			t.Fatal(e)
		}
		return proof, rev, raw
	}
	id, rev, _ := proof()
	if id == "" || rev != 1 {
		t.Fatal(id, rev)
	}
	updated, e := s.SaveUpdatedProfile(ctx, "u", 1, profile.Fields{"userBannerImage": "banner", "signature": nil})
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := updated["_publicDetailRevision"]; ok {
		t.Fatal(updated)
	}
	next, nextRev, raw := proof()
	if id != next || nextRev != 2 {
		t.Fatal(next, nextRev)
	}
	var projected map[string]json.RawMessage
	if e = json.Unmarshal([]byte(raw), &projected); e != nil || string(projected["signature"]) != "null" || string(projected["userBannerImage"]) != "\"banner\"" || projected["_publicDetailRevision"] != nil {
		t.Fatal(projected, e)
	}
	if _, e = h.db.Exec("DELETE FROM profiles WHERE uuid='u'"); e != nil {
		t.Fatal(e)
	}
	if _, e = h.db.Exec("DELETE FROM profile_settings WHERE uuid='u'"); e != nil {
		t.Fatal(e)
	}
	seed()
	newID, rev, _ := proof()
	if newID == id || rev != 1 {
		t.Fatal(newID, rev)
	}
	if _, e = h.db.Exec(`INSERT INTO profiles(uuid,uid,doc_json) VALUES('legacy',2,'{"_id":"legacy","uid":2}')`); e != nil {
		t.Fatal(e)
	}
	var legacy sql.NullString
	if e = h.db.QueryRow("SELECT identity FROM profile_video_detail_v1 WHERE uuid='legacy'").Scan(&legacy); e != nil || legacy.Valid {
		t.Fatal(legacy, e)
	}
}

func TestLegacyTagPayloadPreservesUnknownFieldsAndAliasTypes(t *testing.T) {
	s, h := fixture(t)
	ctx := t.Context()
	for _, stmt := range VideoTagPayloadSchema() {
		if _, e := h.db.Exec(stmt); e != nil {
			t.Fatal(e)
		}
	}
	const old = "{\"_id\":\"123456789012345678901234\",\"uid\":7,\"olderUnlistedKey\":{\"number\":9007199254740993},\"_publicDetailRevision\":1}"
	if _, e := h.db.Exec("INSERT INTO profiles(uuid,uid,doc_json) VALUES('legacy',7,?)", old); e != nil {
		t.Fatal(e)
	}
	var raw string
	if e := h.db.QueryRow("SELECT payload FROM profile_video_tag_payload_v1 WHERE uid=7").Scan(&raw); e != nil || raw != old {
		t.Fatal(raw, e)
	}
	if e := h.Within(ctx, func(tx context.Context) error { return s.Seed(tx, "new", 8, "New", nil, 7) }); e != nil {
		t.Fatal(e)
	}
	patch := profile.Fields{"label": []map[string]any{{"name": "one"}}}
	if _, e := s.SaveUpdatedProfile(ctx, "new", 8, patch); e != nil {
		t.Fatal(e)
	}
	if e := h.db.QueryRow("SELECT payload FROM profile_video_tag_payload_v1 WHERE uid=8").Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var row map[string]any
	if e := json.Unmarshal([]byte(raw), &row); e != nil {
		t.Fatal(e)
	}
	child := row["label"].([]any)[0].(map[string]any)
	if row["id"] == nil || row["id"] != row["_id"] || child["id"] == nil || child["id"] != child["_id"] {
		t.Fatal(row)
	}
}
