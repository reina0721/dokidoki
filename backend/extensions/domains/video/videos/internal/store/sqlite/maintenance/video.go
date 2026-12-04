// Package maintenance owns the SQLite video allocator and archive observations.
package maintenance

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"fmt"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"strings"
	"time"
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

const maximumKVID = int64(1<<53 - 1)

func Repair(db Database, tx Joined) (port.Repair, error) {
	definition := fmt.Sprintf("%x", sha256.Sum256([]byte("sqlite/videos.id/v1/live-then-archive/ordered-kvid/max-safe-integer/seed-empty/preserve-higher-counter")))
	valid := func(p port.Checkpoint) bool {
		return p.Phase <= 2 && p.Cursor == 0 && (len(p.Token) == 0 || (p.Phase < 2 && len(p.Token) == 8))
	}
	return port.NewRepair("videos.id", 1, definition, valid, func(ctx context.Context, p port.Checkpoint, b port.Batch) (port.Checkpoint, bool, error) {
		if err := tx.RequireJoined(ctx); err != nil {
			return p, false, err
		}
		r, err := db.Runner(ctx)
		if err != nil {
			return p, false, err
		}
		if p.Phase < 2 {
			table := [2]string{"videos", "video_archives"}[p.Phase]
			err = scanIDs(ctx, r, table, &p, b.Limit)
			return p, false, err
		}
		var current sql.NullInt64
		var highest int64
		err = r.QueryRowContext(ctx, `SELECT (SELECT value FROM video_number_counter WHERE singleton=1),
    max(coalesce((SELECT max(kvid) FROM videos),0),coalesce((SELECT max(kvid) FROM video_archives),0))`).Scan(&current, &highest)
		if err != nil {
			return p, false, err
		}
		if current.Valid && (current.Int64 < 0 || current.Int64 > maximumKVID) {
			p.Invalid++
		}
		if highest > maximumKVID && p.Invalid == 0 {
			p.Invalid++
		}
		if p.Invalid > 0 {
			return p, true, nil
		}
		p.Checked++
		if current.Valid && current.Int64 >= highest {
			return p, true, nil
		}
		p.Pending++
		if b.Apply {
			_, err = r.ExecContext(ctx, `INSERT INTO video_number_counter(singleton,value) VALUES(1,?) ON CONFLICT(singleton) DO UPDATE SET value=excluded.value WHERE value<excluded.value`, highest)
			if err != nil {
				return p, false, err
			}
			p.Changed++
		}
		return p, true, nil
	})
}
func scanIDs(ctx context.Context, r Runner, table string, p *port.Checkpoint, limit int) error {
	query := "SELECT kvid FROM " + table
	var args []any
	if len(p.Token) > 0 {
		query += " WHERE kvid>?"
		args = append(args, int64(binary.BigEndian.Uint64(p.Token)))
	}
	rows, err := r.QueryContext(ctx, query+" ORDER BY kvid LIMIT ?", append(args, limit)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	var last int64
	n := 0
	for rows.Next() {
		if err = rows.Scan(&last); err != nil {
			return err
		}
		if last < 1 || last > maximumKVID {
			p.Invalid++
		}
		n++
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if n == limit {
		p.Token = binary.BigEndian.AppendUint64(nil, uint64(last))
	} else {
		p.Token = nil
		p.Phase++
	}
	return nil
}
func Inspect(db Database) port.Inspection {
	return port.Inspection{ID: "videos", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		r, err := db.Runner(ctx)
		if err != nil {
			return nil, err
		}
		var out []port.Finding
		for _, owner := range []struct{ id, table string }{{"videos.active-id", "videos"}, {"videos.archive-id", "video_archives"}} {
			var primary, rows, invalid int64
			err = r.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM pragma_table_info(?) WHERE name='kvid' AND type='INTEGER' AND pk=1),count(*),coalesce(sum(kvid<1 OR kvid>?),0) FROM "+owner.table, owner.table, maximumKVID).Scan(&primary, &rows, &invalid)
			if err != nil {
				return nil, err
			}
			for _, f := range []struct {
				class string
				n     int64
			}{{"sqlite.primary-key", primary}, {"data.documents", rows}, {"data.invalid-kvid", invalid}} {
				out = append(out, port.Finding{ID: owner.id, Class: f.class, Count: f.n})
			}
		}
		var pending int64
		err = r.QueryRowContext(ctx, "SELECT count(*) FROM videos WHERE pending_review=1").Scan(&pending)
		if err != nil {
			return nil, err
		}
		// Observe the planner for the real review ordering. A same-name
		// index over different columns cannot satisfy this ordering.
		plan, err := r.QueryContext(ctx, `EXPLAIN QUERY PLAN SELECT kvid FROM videos
          WHERE pending_review=1 ORDER BY json_extract(doc_json,'$.editDateTime') DESC,compat_ordinal LIMIT 64`)
		if err != nil {
			return nil, err
		}
		defer plan.Close()
		var usesIndex, sorts bool
		for plan.Next() {
			var id, parent, unused int
			var detail string
			if err = plan.Scan(&id, &parent, &unused, &detail); err != nil {
				return nil, err
			}
			usesIndex = usesIndex || strings.Contains(detail, "USING INDEX") || strings.Contains(detail, "USING COVERING INDEX")
			sorts = sorts || strings.Contains(detail, "TEMP B-TREE")
		}
		if err = plan.Err(); err != nil {
			return nil, err
		}
		class := "query.no-full-candidate"
		if usesIndex && !sorts {
			class = "query.candidate"
		}
		out = append(out, port.Finding{ID: "videos.pending", Class: "data.pending", Count: pending}, port.Finding{ID: "videos.pending", Class: class, Count: 1})
		return out, nil
	}}
}
func Retention(db Database) port.Retention {
	return port.Retention{ID: "videos", Version: 1, Count: func(ctx context.Context, _ time.Time) ([]port.Tally, error) {
		r, err := db.Runner(ctx)
		if err != nil {
			return nil, err
		}
		var n [6]int64
		err = r.QueryRowContext(ctx, `SELECT count(*),coalesce(sum(json_type(doc_json,'$.videoId') IN('real','integer')),0),coalesce(sum(json_type(doc_json,'$._operatorUUID_')='text' AND json_extract(doc_json,'$._operatorUUID_')<>''),0),coalesce(sum(json_type(doc_json,'$._operatorUid_') IN('real','integer')),0),coalesce(sum(json_type(doc_json,'$.editDateTime') IN('real','integer')),0),coalesce(sum(json_type(doc_json,'$.title')='text' AND json_extract(doc_json,'$.title')<>''),0) FROM video_archives`).Scan(&n[0], &n[1], &n[2], &n[3], &n[4], &n[5])
		if err != nil {
			return nil, err
		}
		var out []port.Tally
		for i, k := range []string{"records", "numericId", "operatorPresent", "operatorUidNumeric", "editTimeNumeric", "contentPresent"} {
			out = append(out, port.Tally{Group: "retention-videos-archive", Class: k, Count: n[i]})
		}
		return out, nil
	}}
}
