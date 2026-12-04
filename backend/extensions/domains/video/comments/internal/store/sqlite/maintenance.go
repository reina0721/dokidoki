package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"time"
)

func Inspection(db Database) maintenance.Inspection {
	return maintenance.Inspection{ID: "comments", Version: 1, Inspect: func(ctx context.Context) ([]maintenance.Finding, error) {
		r, e := db.Runner(ctx)
		if e != nil {
			return nil, e
		}
		var out []maintenance.Finding
		for _, i := range []struct {
			id, tab, columns string
			unique           bool
		}{{"comments.route", "video_comments", "comment_route", true}, {"comments.archive-route", "removed_video_comments", "comment_route", true}, {"comments.list", "video_comments", "video_id,comment_index", false}, {"comments.up", "comment_ballots", "comment_id,uuid,invalid,down", false}, {"comments.down", "comment_ballots", "comment_id,uuid,invalid,down", false}} {
			var n int64
			e = r.QueryRowContext(ctx, `SELECT count(*) FROM pragma_index_list(?) i WHERE i."unique"=? AND i.partial=0 AND (SELECT group_concat(name,',' ORDER BY seqno) FROM pragma_index_info(i.name))=?`, i.tab, i.unique, i.columns).Scan(&n)
			if e != nil {
				return nil, e
			}
			out = append(out, maintenance.Finding{ID: i.id, Class: "sqlite.index", Dimension: i.columns, Count: n})
		}
		return out, nil
	}}
}
func Retention(db Database) maintenance.Retention {
	return maintenance.Retention{ID: "comments", Version: 1, Count: func(ctx context.Context, _ time.Time) ([]maintenance.Tally, error) {
		r, e := db.Runner(ctx)
		if e != nil {
			return nil, e
		}
		var n [7]int64
		e = r.QueryRowContext(ctx, `SELECT count(*),count(*) FILTER(WHERE numeric_video),count(*) FILTER(WHERE numeric_floor),count(*) FILTER(WHERE operator_present),count(*) FILTER(WHERE numeric_operator),count(*) FILTER(WHERE route_present),count(*) FILTER(WHERE content_present) FROM comment_retention`).Scan(&n[0], &n[1], &n[2], &n[3], &n[4], &n[5], &n[6])
		if e != nil {
			return nil, e
		}
		var out []maintenance.Tally
		for i, k := range []string{"records", "numericVideoId", "numericFloor", "operatorPresent", "operatorUidNumeric", "routePresent", "contentPresent"} {
			out = append(out, maintenance.Tally{Group: "retention-comments-archive", Class: k, Count: n[i]})
		}
		return out, nil
	}}
}

type Joined interface{ RequireJoined(context.Context) error }

const floorGroups = `WITH all_floors(video,floor) AS (SELECT video_id,comment_index FROM video_comments UNION ALL SELECT video_id,comment_index FROM removed_video_comments) `

func Repair(db Database, tx Joined) (maintenance.Repair, error) {
	definition := fmt.Sprintf("%x", sha256.Sum256([]byte("sqlite/comments.floor/v1/active+archive/positive-video-ascending/bounded-integer/preserve-high-water")))
	valid := func(p maintenance.Checkpoint) bool {
		return p.Phase <= 3 && ((p.Phase < 3 && p.Cursor == 0 && (len(p.Token) == 0 || len(p.Token) == 8)) || (p.Phase == 3 && len(p.Token) == 0))
	}
	return maintenance.NewRepair("comments.floor", 1, definition, valid, func(ctx context.Context, p maintenance.Checkpoint, b maintenance.Batch) (maintenance.Checkpoint, bool, error) {
		if e := tx.RequireJoined(ctx); e != nil {
			return p, false, e
		}
		r, e := db.Runner(ctx)
		if e != nil {
			return p, false, e
		}
		if p.Phase < 3 {
			e = checkFloorPage(ctx, r, &p, b.Limit)
			return p, p.Phase == 3 && p.Invalid > 0, e
		}
		rows, e := r.QueryContext(ctx, floorGroups+`SELECT cast(video AS integer),max(floor), (SELECT c.floor FROM comment_floors c WHERE c.video_id=video) FROM all_floors WHERE video>? GROUP BY video ORDER BY video LIMIT ?`, p.Cursor, b.Limit)
		if e != nil {
			return p, false, e
		}
		type group struct {
			id, maximum int64
			tracked     sql.NullInt64
		}
		var groups []group
		for rows.Next() {
			var g group
			if e = rows.Scan(&g.id, &g.maximum, &g.tracked); e != nil {
				rows.Close()
				return p, false, e
			}
			groups = append(groups, g)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return p, false, e
		}
		for _, g := range groups {
			p.Cursor = g.id
			p.Checked++
			if g.tracked.Valid && g.tracked.Int64 >= g.maximum {
				continue
			}
			p.Pending++
			if b.Apply {
				_, e = r.ExecContext(ctx, `INSERT INTO comment_floors(video_id,floor) VALUES(?,?) ON CONFLICT(video_id) DO UPDATE SET floor=excluded.floor WHERE floor<excluded.floor`, g.id, g.maximum)
				if e != nil {
					return p, false, e
				}
				p.Changed++
			}
		}
		return p, len(groups) < b.Limit, nil
	})
}

// Each invocation validates at most limit persisted records. Counters may start
// at zero, while floors attached to an active or archived comment start at one.
func checkFloorPage(ctx context.Context, r Runner, p *maintenance.Checkpoint, limit int) error {
	source := []string{"video_comments", "removed_video_comments", "comment_floors"}[p.Phase]
	value := "comment_index"
	minimum := 1
	if p.Phase == 2 {
		value = "floor"
		minimum = 0
	}
	q := "SELECT rowid,coalesce(typeof(video_id) IN ('integer','real') AND video_id=cast(video_id AS integer) AND video_id BETWEEN 1 AND ? AND " + value + " BETWEEN ? AND ?,0) FROM " + source
	args := []any{maxFloor, minimum, maxFloor}
	if len(p.Token) > 0 {
		q += " WHERE rowid>?"
		args = append(args, int64(binary.BigEndian.Uint64(p.Token)))
	}
	rows, e := r.QueryContext(ctx, q+" ORDER BY rowid LIMIT ?", append(args, limit)...)
	if e != nil {
		return e
	}
	defer rows.Close()
	n := 0
	var key int64
	for rows.Next() {
		var ok bool
		if e = rows.Scan(&key, &ok); e != nil {
			return e
		}
		if !ok {
			p.Invalid++
		}
		n++
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if n == limit {
		p.Token = binary.BigEndian.AppendUint64(nil, uint64(key))
	} else {
		p.Phase++
		p.Token = nil
	}
	return nil
}
