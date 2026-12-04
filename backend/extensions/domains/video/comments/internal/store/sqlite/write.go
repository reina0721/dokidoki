package sqlite

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
)

const maxFloor = 1<<53 - 1

func nextFloor(ctx context.Context, r Runner, video float64) (int64, error) {
	var floor int64
	err := r.QueryRowContext(ctx, `UPDATE comment_floors SET floor=floor+1 WHERE video_id=? AND floor<? RETURNING floor`, video, maxFloor).Scan(&floor)
	if !errors.Is(err, sql.ErrNoRows) {
		return floor, err
	}
	var exists bool
	err = r.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM comment_floors WHERE video_id=?)", video).Scan(&exists)
	if err != nil {
		return 0, err
	}
	if exists {
		return 0, errors.New("comment floor exceeds supported range")
	}
	err = r.QueryRowContext(ctx, `SELECT max(0,coalesce((SELECT max(comment_index) FROM video_comments WHERE video_id=?),0),coalesce((SELECT max(comment_index) FROM removed_video_comments WHERE video_id=?),0))`, video, video).Scan(&floor)
	if err != nil {
		return 0, err
	}
	if floor >= maxFloor {
		return 0, errors.New("comment floor exceeds supported range")
	}
	floor++
	_, err = r.ExecContext(ctx, "INSERT INTO comment_floors(video_id,floor) VALUES(?,?)", video, floor)
	return floor, err
}
func (s Store) InsertComment(ctx context.Context, uuid string, uid int64, video float64, text string, now int64) (api.Comment, error) {
	r, e := s.DB.Runner(ctx)
	if e != nil {
		return api.Comment{}, e
	}
	floor, e := nextFloor(ctx, r, video)
	if e != nil {
		return api.Comment{}, e
	}
	route := strconv.FormatFloat(video, 'f', -1, 64) + "." + strconv.FormatInt(floor, 10)
	doc, e := json.Marshal(map[string]any{"commentRoute": route, "videoId": video, "uid": uid, "UUID": uuid, "text": text, "commentIndex": floor, "emitTime": now, "upvoteCount": 0, "downvoteCount": 0, "subComments": []any{}, "subCommentsCount": 0, "editDateTime": now, "__v": 0})
	if e != nil {
		return api.Comment{}, e
	}
	var id string
	e = r.QueryRowContext(ctx, `INSERT INTO video_comments(video_id,comment_index,comment_route,doc_json) VALUES(?,?,?,?) RETURNING id`, video, floor, route, string(doc)).Scan(&id)
	if e != nil {
		return api.Comment{}, e
	}
	row, e := project(id, doc)
	return row, e
}
func (s Store) RemoveComment(ctx context.Context, uuid string, uid int64, video float64, route string, admin bool) error {
	return s.Tx.Within(ctx, func(tx context.Context) error {
		r, e := s.DB.Runner(tx)
		if e != nil {
			return e
		}
		var id string
		var own bool
		var doc []byte
		var floor sql.NullInt64
		e = r.QueryRowContext(tx, `SELECT id,coalesce(json_extract(doc_json,'$.uid')=?,0),doc_json,comment_index FROM video_comments WHERE video_id=? AND comment_route=?`, uid, video, route).Scan(&id, &own, &doc, &floor)
		if errors.Is(e, sql.ErrNoRows) {
			return api.ErrCommentNotFound
		}
		if e != nil {
			return e
		}
		if !admin && !own {
			return api.ErrCommentOwner
		}
		var fields map[string]json.RawMessage
		if e = json.Unmarshal(doc, &fields); e != nil {
			return e
		}
		archived := map[string]any{"_operatorUUID_": uuid, "_operatorUid_": uid, "editDateTime": clock.Now(s.Clock).UnixMilli(), "__v": 0}
		for _, k := range []string{"_id", "commentRoute", "videoId", "UUID", "uid", "emitTime", "text", "upvoteCount", "downvoteCount", "commentIndex", "subComments", "subCommentsCount"} {
			if v, ok := fields[k]; ok {
				archived[k] = v
			}
		}
		saved, e := json.Marshal(archived)
		if e != nil {
			return e
		}
		if _, e = r.ExecContext(tx, "INSERT INTO removed_video_comments(id,video_id,comment_index,comment_route,doc_json) VALUES(?,?,?,?,?)", id, video, floor, route, string(saved)); e != nil {
			return e
		}
		result, e := r.ExecContext(tx, "DELETE FROM video_comments WHERE id=?", id)
		if e != nil {
			return e
		}
		n, e := result.RowsAffected()
		if e == nil && n != 1 {
			return api.ErrCommentNotFound
		}
		return e
	})
}
func (s Store) Vote(ctx context.Context, video, uid int64, uuid, id string, down, active bool) (bool, error) {
	if len(id) != 24 {
		return false, errors.New("invalid comment identifier")
	}
	if _, e := hex.DecodeString(id); e != nil {
		return false, e
	}
	id = strings.ToLower(id)
	var changed bool
	e := s.Tx.Within(ctx, func(tx context.Context) error {
		r, e := s.DB.Runner(tx)
		if e != nil {
			return e
		}
		gate, e := r.ExecContext(tx, "UPDATE video_comments SET vote_revision=vote_revision+1 WHERE id=? AND video_id=?", id, video)
		if e != nil {
			return e
		}
		n, e := gate.RowsAffected()
		if e != nil {
			return e
		}
		if n != 1 {
			return api.ErrCommentNotFound
		}
		const own = "video_id=? AND comment_id=? COLLATE NOCASE AND invalid=0 AND deleted=0 AND uid=?"
		var previous int64
		e = r.QueryRowContext(tx, "SELECT ballot_id FROM comment_ballots WHERE "+own+" AND down=? ORDER BY ballot_id LIMIT 1", video, id, uid, down).Scan(&previous)
		had := e == nil
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return e
		}
		now := clock.Now(s.Clock).UnixMilli()
		if _, e = r.ExecContext(tx, "UPDATE comment_ballots SET invalid=1,edited_ms=? WHERE "+own+" AND (down=? OR ?)", now, video, id, uid, down, active); e != nil {
			return e
		}
		if active {
			if had {
				_, e = r.ExecContext(tx, "UPDATE comment_ballots SET invalid=0,comment_id=?,edited_ms=? WHERE ballot_id=?", id, now, previous)
			} else {
				_, e = r.ExecContext(tx, "INSERT INTO comment_ballots(video_id,comment_id,uid,uuid,down,invalid,deleted,edited_ms) VALUES(?,?,?,?,?,0,0,?)", video, id, uid, uuid, down, now)
			}
			if e != nil {
				return e
			}
		}
		var up, against int64
		e = r.QueryRowContext(tx, `SELECT count(*) FILTER(WHERE down=0),count(*) FILTER(WHERE down=1) FROM comment_ballots WHERE video_id=? AND comment_id=? COLLATE NOCASE AND invalid=0 AND deleted=0`, video, id).Scan(&up, &against)
		if e != nil {
			return e
		}
		_, e = r.ExecContext(tx, "UPDATE video_comments SET doc_json=json_set(doc_json,'$.upvoteCount',?,'$.downvoteCount',?) WHERE id=?", up, against, id)
		changed = active != had
		return e
	})
	if e != nil {
		return false, e
	}
	return changed, nil
}
