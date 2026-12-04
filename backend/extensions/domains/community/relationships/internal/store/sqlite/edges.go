package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/relations"
	"modernc.org/sqlite"
	lib "modernc.org/sqlite/lib"
	"regexp"
)

type Runner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type Database interface {
	Runner(context.Context) (Runner, error)
}
type ProfileSource interface{ CommunityProfileSourceV1() string }
type Joined interface{ RequireJoined(context.Context) error }
type Feed struct {
	Boundary Joined
	DB       Database
	Profiles ProfileSource
}

func Schema() []string {
	return []string{
		`CREATE TABLE follow_edges(edge_key INTEGER PRIMARY KEY,wire_id TEXT NOT NULL UNIQUE DEFAULT (json_quote(lower(hex(randomblob(12))))) CHECK(json_valid(wire_id)),follower_uuid TEXT,following_uuid TEXT,kind TEXT,favorite INTEGER,created_ms INTEGER,edited_ms INTEGER,created_json TEXT CHECK(json_valid(created_json))) STRICT`,
		`CREATE INDEX follow_edges_actor ON follow_edges(follower_uuid,following_uuid)`,
		`CREATE INDEX follow_edges_following_page ON follow_edges(follower_uuid,created_ms DESC)`,
		`CREATE INDEX follow_edges_fans_page ON follow_edges(following_uuid,created_ms DESC)`,
		`CREATE TABLE follow_archive(wire_id TEXT PRIMARY KEY,follower_uuid TEXT,following_uuid TEXT,kind TEXT,favorite INTEGER,created_ms INTEGER,edited_ms INTEGER,created_json TEXT,removal_reason TEXT NOT NULL,removed_ms INTEGER NOT NULL,removal_edit_ms INTEGER NOT NULL,removal_create_ms INTEGER NOT NULL,version INTEGER NOT NULL) STRICT`}
}
func (f *Feed) ReserveWrite(ctx context.Context) error {
	if err := f.Boundary.RequireJoined(ctx); err != nil {
		return err
	}
	db, err := f.DB.Runner(ctx)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "UPDATE follow_edges SET edge_key=edge_key WHERE 0")
	return err
}
func (f *Feed) ChangeEdge(ctx context.Context, actor, target string, remove bool, now int64) error {
	if err := f.Boundary.RequireJoined(ctx); err != nil {
		return err
	}
	db, err := f.DB.Runner(ctx)
	if err != nil {
		return err
	}
	var key, count int64
	err = db.QueryRowContext(ctx, `SELECT coalesce(min(edge_key),0),count(*) FROM (SELECT edge_key FROM follow_edges WHERE follower_uuid=? AND following_uuid=? LIMIT 2)`, actor, target).Scan(&key, &count)
	if err != nil {
		return err
	}
	if !remove {
		if count != 0 {
			return relations.ErrFollowExists
		}
		_, err = db.ExecContext(ctx, `INSERT INTO follow_edges(follower_uuid,following_uuid,kind,favorite,created_ms,edited_ms) VALUES(?,?,'normal',0,?,?)`, actor, target, now, now)
		return err
	}
	if count != 1 {
		return relations.ErrFollowMissing
	}
	_, err = db.ExecContext(ctx, `INSERT INTO follow_archive(wire_id,follower_uuid,following_uuid,kind,favorite,created_ms,edited_ms,created_json,removal_reason,removed_ms,removal_edit_ms,removal_create_ms,version) SELECT wire_id,follower_uuid,following_uuid,kind,favorite,created_ms,edited_ms,created_json,'normal',?,?,?,0 FROM follow_edges WHERE edge_key=?`, now, now, now, key)
	var cause *sqlite.Error
	if errors.As(err, &cause) && (cause.Code() == lib.SQLITE_CONSTRAINT_PRIMARYKEY || cause.Code() == lib.SQLITE_CONSTRAINT_UNIQUE) {
		return relations.ErrFollowArchive
	}
	if err != nil {
		return err
	}
	res, err := db.ExecContext(ctx, "DELETE FROM follow_edges WHERE edge_key=?", key)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n != 1 {
		return relations.ErrFollowMissing
	}
	return err
}
func (f *Feed) AnyFollowing(ctx context.Context, actor, target string) (bool, error) {
	db, err := f.DB.Runner(ctx)
	if err != nil {
		return false, err
	}
	var yes bool
	err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM follow_edges WHERE follower_uuid=? AND following_uuid=?)`, actor, target).Scan(&yes)
	return yes, err
}
func (f *Feed) IsFollowing(ctx context.Context, actor, target string) (bool, error) {
	db, err := f.DB.Runner(ctx)
	if err != nil {
		return false, err
	}
	var n int
	err = db.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT 1 FROM follow_edges WHERE follower_uuid=? AND following_uuid=? LIMIT 2)`, actor, target).Scan(&n)
	return n == 1, err
}
func (f *Feed) FollowingAuthors(ctx context.Context, actor string) ([]string, error) {
	db, err := f.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	cur, err := db.QueryContext(ctx, `SELECT following_uuid FROM follow_edges WHERE follower_uuid=? AND following_uuid<>'' ORDER BY edge_key`, actor)
	if err != nil {
		return nil, err
	}
	defer cur.Close()
	var authors []string
	for cur.Next() {
		var id string
		if err = cur.Scan(&id); err != nil {
			return nil, err
		}
		authors = append(authors, id)
	}
	return authors, cur.Err()
}
func (f *Feed) Stats(ctx context.Context, owner string) (int64, int64, error) {
	db, err := f.DB.Runner(ctx)
	if err != nil {
		return 0, 0, err
	}
	var following, fans int64
	err = db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM follow_edges WHERE follower_uuid=?),(SELECT count(*) FROM follow_edges WHERE following_uuid=?)`, owner, owner).Scan(&following, &fans)
	return following, fans, err
}

var sourceName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func (f *Feed) Window(ctx context.Context, owner string, fans bool, offset, size int64) (int64, []relations.Row, error) {
	db, err := f.DB.Runner(ctx)
	if err != nil {
		return 0, nil, err
	}
	view := f.Profiles.CommunityProfileSourceV1()
	if !sourceName.MatchString(view) {
		return 0, nil, errors.New("invalid community profile source")
	}
	a, b := "follower_uuid", "following_uuid"
	if fans {
		a, b = b, a
	}
	var count int64
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM follow_edges WHERE "+a+"=?", owner).Scan(&count); err != nil {
		return 0, nil, err
	}
	sql := `SELECT e.wire_id,coalesce(e.created_json,cast(e.created_ms AS text)),p.uid_json,p.username_json,p.nickname_json,p.avatar_json FROM follow_edges e LEFT JOIN "` + view + `" p ON e.` + b + ` IS p.uuid WHERE e.` + a + `=? ORDER BY e.created_ms DESC,e.edge_key LIMIT ? OFFSET ?`
	cur, err := db.QueryContext(ctx, sql, owner, size, offset)
	if err != nil {
		return 0, nil, err
	}
	defer cur.Close()
	out := make([]relations.Row, 0)
	for cur.Next() {
		var row relations.Row
		var id, created, uid, username, nickname, avatar []byte
		if err = cur.Scan(&id, &created, &uid, &username, &nickname, &avatar); err != nil {
			return 0, nil, err
		}
		row = relations.Row{ID: id, Created: created, UID: uid, Username: username, Nickname: nickname, Avatar: avatar}
		out = append(out, row)
	}
	return count, out, cur.Err()
}
