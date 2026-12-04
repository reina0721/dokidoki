package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/ballot"
)

type Runner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type Database interface {
	Runner(context.Context) (Runner, error)
}
type Joined interface{ RequireJoined(context.Context) error }
type Reader struct{ DB Database }
type Facts struct {
	Reader
	Boundary Joined
}

func (s Facts) writer(ctx context.Context) (Runner, error) {
	if err := s.Boundary.RequireJoined(ctx); err != nil {
		return nil, err
	}
	return s.DB.Runner(ctx)
}
func (s Reader) Direction(ctx context.Context, id, uid int64, down bool) (int64, bool, error) {
	r, err := s.DB.Runner(ctx)
	if err != nil {
		return 0, false, err
	}
	var n int64
	var mine bool
	err = r.QueryRowContext(ctx, `SELECT count(*),coalesce(max(coalesce(uid=? AND ?>0,0)),0) FROM video_votes WHERE direction=? AND video_id=? AND invalid=0`, uid, uid, down, id).Scan(&n, &mine)
	return n, mine, err
}

const owned = `direction=? AND video_id=? AND (uuid=? OR (uid=? AND coalesce(uuid,'')=''))`

func (s Facts) Active(ctx context.Context, o ballot.Owner, down bool) (bool, error) {
	r, err := s.writer(ctx)
	if err != nil {
		return false, err
	}
	var exists bool
	err = r.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM video_votes WHERE `+owned+` AND invalid=0)`, down, o.Video, o.UUID, o.UID).Scan(&exists)
	return exists, err
}
func (s Facts) Deactivate(ctx context.Context, o ballot.Owner, down bool, now int64) (int64, error) {
	r, err := s.writer(ctx)
	if err != nil {
		return 0, err
	}
	res, err := r.ExecContext(ctx, `UPDATE video_votes SET invalid=1,edited_ms=? WHERE `+owned+` AND invalid=0`, now, down, o.Video, o.UUID, o.UID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
func (s Facts) Activate(ctx context.Context, o ballot.Owner, down bool, now int64) (bool, error) {
	r, err := s.writer(ctx)
	if err != nil {
		return false, err
	}
	var id int64
	var invalid sql.NullBool
	err = r.QueryRowContext(ctx, `SELECT row_id,invalid FROM video_votes WHERE `+owned+` ORDER BY uuid DESC,row_id LIMIT 1`, down, o.Video, o.UUID, o.UID).Scan(&id, &invalid)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = r.ExecContext(ctx, `INSERT INTO video_votes(direction,video_id,uuid,uid,invalid,voted_ms,edited_ms,version) VALUES(?,?,?,?,0,?,?,0)`, down, o.Video, o.UUID, o.UID, now, now)
		return false, err
	}
	if err != nil {
		return false, err
	}
	prior := !invalid.Valid || !invalid.Bool
	_, err = r.ExecContext(ctx, `UPDATE video_votes SET uuid=?,uid=?,invalid=0,voted_ms=CASE WHEN invalid=1 THEN ? ELSE voted_ms END,edited_ms=CASE WHEN invalid=1 THEN ? ELSE edited_ms END WHERE row_id=?`, o.UUID, o.UID, now, now, id)
	if err != nil {
		return false, err
	}
	_, err = r.ExecContext(ctx, `UPDATE video_votes SET invalid=1,edited_ms=? WHERE `+owned+` AND row_id<>? AND invalid=0`, now, down, o.Video, o.UUID, o.UID, id)
	return prior, err
}
func (s Facts) Count(ctx context.Context, id int64, down bool) (int64, error) {
	r, err := s.writer(ctx)
	if err != nil {
		return 0, err
	}
	var n int64
	err = r.QueryRowContext(ctx, `SELECT count(*) FROM video_votes WHERE direction=? AND video_id=? AND invalid=0`, down, id).Scan(&n)
	return n, err
}
