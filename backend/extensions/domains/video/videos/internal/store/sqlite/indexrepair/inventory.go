package indexrepair

import (
	"context"
	"database/sql"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexstate"
	"math"
	"time"
)

type Enrollment interface {
	Enroll(context.Context, int64) error
}
type Inventory struct {
	DB   Database
	Tx   transaction.Transactor
	Work Enrollment
}
type checkpoint struct {
	source      int
	after, high float64
	revision    int64
	advanced    int64
}

var sources = []struct{ wire, relation, key, filter string }{
	{"videos", "videos", "json_extract(doc_json,'$.videoId')", "json_type(doc_json,'$.videoId') IN('integer','real')"},
	{"removed-videos", "video_archives", "kvid", "1"},
	{"video-index-repairs", "video_index_repairs", "kvid", "1"},
}

func checkpointAt(ctx context.Context, r Runner) (checkpoint, error) {
	var c checkpoint
	e := r.QueryRowContext(ctx, "SELECT source,after_id,high,revision,advanced_ms FROM video_index_inventory WHERE slot=1").Scan(&c.source, &c.after, &c.high, &c.revision, &c.advanced)
	if errors.Is(e, sql.ErrNoRows) {
		return checkpoint{}, nil
	}
	if e != nil {
		return c, e
	}
	if c.source < 0 || c.source >= len(sources) || c.revision < 1 || !(c.after >= 0 && c.after <= c.high && c.high <= float64(maximumID)) {
		return checkpoint{}, errors.New("invalid video index inventory checkpoint")
	}
	return c, nil
}
func (i Inventory) Progress(ctx context.Context) (indexstate.Progress, error) {
	r, e := i.DB.Runner(ctx)
	if e != nil {
		return indexstate.Progress{}, e
	}
	p, e := checkpointAt(ctx, r)
	if e != nil {
		return indexstate.Progress{}, e
	}
	out := indexstate.Progress{Source: sources[p.source].wire, Revision: p.revision}
	if p.revision != 0 {
		at := time.UnixMilli(p.advanced).UTC()
		out.AdvancedAt = &at
	}
	return out, nil
}
func (i Inventory) Page(ctx context.Context) (out indexstate.Page, err error) {
	const limit = 64
	r, e := i.DB.Runner(ctx)
	if e != nil {
		return out, e
	}
	p, e := checkpointAt(ctx, r)
	if e != nil {
		return out, e
	}
	s := sources[p.source]
	out.Source = s.wire
	if p.high == 0 {
		var top sql.NullFloat64
		e = r.QueryRowContext(ctx, "SELECT max("+s.key+") FROM "+s.relation+" WHERE "+s.filter+" AND "+s.key+">0 AND "+s.key+"<=?", maximumID).Scan(&top)
		if e != nil {
			return out, e
		}
		p.high = top.Float64
	}
	type item struct {
		id       float64
		eligible bool
	}
	var items []item
	if p.high > 0 {
		eligible := "1"
		if p.source == 2 {
			eligible = "state='clean'"
		}
		rows, e := r.QueryContext(ctx, "SELECT "+s.key+","+eligible+" FROM "+s.relation+" WHERE "+s.filter+" AND "+s.key+">? AND "+s.key+"<=? ORDER BY "+s.key+" LIMIT ?", p.after, p.high, limit)
		if e != nil {
			return out, e
		}
		for rows.Next() {
			var it item
			if e = rows.Scan(&it.id, &it.eligible); e != nil {
				rows.Close()
				return out, e
			}
			items = append(items, it)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return out, e
		}
	}
	// Enrollment is independently durable. An interrupted page safely repeats
	// completed enrollments, and only the matching revision advances the cursor.
	for _, it := range items {
		out.Examined++
		p.after = it.id
		if math.Trunc(it.id) != it.id {
			out.Invalid++
			continue
		}
		if !it.eligible {
			continue
		}
		if e = i.Work.Enroll(ctx, int64(it.id)); e != nil {
			return out, e
		}
		out.Submitted++
	}
	end := len(items) < limit || p.after >= p.high
	if end {
		p.source = (p.source + 1) % len(sources)
		p.after = 0
		p.high = 0
	}
	err = i.Tx.Within(ctx, func(tx context.Context) error {
		rr, e := i.DB.Runner(tx)
		if e != nil {
			return e
		}
		q := "UPDATE video_index_inventory SET source=?,after_id=?,high=?,revision=revision+1,advanced_ms=" + dbNow + " WHERE slot=1 AND revision=?"
		var result sql.Result
		if p.revision == 0 {
			result, e = rr.ExecContext(tx, "INSERT INTO video_index_inventory(source,after_id,high,revision,advanced_ms,slot) VALUES(?,?,?,1,"+dbNow+",1) ON CONFLICT(slot) DO NOTHING", p.source, p.after, p.high)
		} else {
			result, e = rr.ExecContext(tx, q, p.source, p.after, p.high, p.revision)
		}
		if e != nil {
			return e
		}
		n, e := result.RowsAffected()
		out.Advanced = n == 1
		out.CycleComplete = out.Advanced && end && p.source == 0
		return e
	})
	return out, err
}
