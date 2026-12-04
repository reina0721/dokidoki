package indexrepair

import (
	"context"
	"database/sql"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexstate"
	"time"
)

func (l Ledger) Claim(ctx context.Context) (indexstate.Claim, bool, error) {
	var c indexstate.Claim
	r, e := l.DB.Runner(ctx)
	if e != nil {
		return c, false, e
	}
	const due = `kvid>0 AND kvid<=9007199254740991 AND state IN('waiting','running') AND (state='running' OR dirty OR sync_until IS NULL OR sync_until<=` + dbNow + `) AND due_ms<=` + dbNow
	var state string
	q := `UPDATE video_index_repairs SET dirty=1,state=CASE WHEN attempts>=?1 THEN 'manual' ELSE 'running' END,token=CASE WHEN attempts>=?1 THEN '' ELSE lower(hex(randomblob(12))) END,reason=CASE WHEN attempts>=?1 THEN 'expired' ELSE '' END,due_ms=CASE WHEN attempts>=?1 THEN NULL ELSE ` + dbNow + `+?2 END,attempts=attempts+(attempts<?1) WHERE kvid=(SELECT kvid FROM video_index_repairs WHERE ` + due + ` ORDER BY due_ms,kvid LIMIT 1) RETURNING kvid,generation,token,attempts,state`
	e = r.QueryRowContext(ctx, q, l.Cfg.MaxAttempts, l.Cfg.Lease.Milliseconds()).Scan(&c.ID, &c.Generation, &c.Token, &c.Attempts, &state)
	if errors.Is(e, sql.ErrNoRows) || e == nil && state == "manual" {
		return indexstate.Claim{}, false, nil
	}
	if e != nil {
		return indexstate.Claim{}, false, e
	}
	return c, true, nil
}

const owned = "kvid=? AND generation=? AND token=? AND attempts=? AND state='running' AND due_ms>" + dbNow

func (c Ledger) Owns(ctx context.Context, claim indexstate.Claim) (bool, error) {
	r, e := c.DB.Runner(ctx)
	if e != nil {
		return false, e
	}
	var yes bool
	e = r.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM video_index_repairs WHERE "+owned+")", claim.ID, claim.Generation, claim.Token, claim.Attempts).Scan(&yes)
	return yes, e
}
func (l Ledger) Finish(ctx context.Context, c indexstate.Claim) (bool, error) {
	return l.update(ctx, clean, owned, c.ID, c.Generation, c.Token, c.Attempts)
}
func (l Ledger) Fail(ctx context.Context, c indexstate.Claim, reason string) (bool, error) {
	reason = indexstate.Reason(reason)
	if c.Attempts >= l.Cfg.MaxAttempts {
		return l.update(ctx, "state='manual',token='',due_ms=NULL,waiting_ms="+dbNow+",reason=?", owned, reason, c.ID, c.Generation, c.Token, c.Attempts)
	}
	return l.update(ctx, "state='waiting',token='',due_ms="+dbNow+"+?,waiting_ms="+dbNow+",reason=?", owned, l.Cfg.Delay(c.Attempts).Milliseconds(), reason, c.ID, c.Generation, c.Token, c.Attempts)
}
func (l Ledger) Stats(ctx context.Context) (indexstate.Stats, error) {
	var out indexstate.Stats
	r, e := l.DB.Runner(ctx)
	if e != nil {
		return out, e
	}
	rows, e := r.QueryContext(ctx, "SELECT state,count(*),min(waiting_ms) FROM video_index_repairs GROUP BY state")
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var state string
		var num int64
		var oldest sql.NullInt64
		if e = rows.Scan(&state, &num, &oldest); e != nil {
			return out, e
		}
		switch state {
		case "waiting":
			out.Waiting = num
			if oldest.Valid {
				out.OldestWaiting = time.UnixMilli(oldest.Int64).UTC()
			}
		case "running":
			out.Running = num
		case "clean":
			out.Clean = num
		case "manual":
			out.Manual = num
		default:
			return out, errors.New("unexpected video index repair state")
		}
	}
	return out, rows.Err()
}
func (l Ledger) Manual(ctx context.Context, after int64) ([]indexstate.ManualItem, error) {
	if after < 0 || after > maximumID {
		return nil, errID
	}
	r, e := l.DB.Runner(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := r.QueryContext(ctx, `SELECT kvid,attempts,CASE WHEN reason IN('upstream','timeout','canceled','database','uncertain','expired') THEN reason ELSE 'unknown' END FROM video_index_repairs WHERE state='manual' AND kvid>? ORDER BY kvid LIMIT 33`, after)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []indexstate.ManualItem{}
	for rows.Next() {
		var v indexstate.ManualItem
		if e = rows.Scan(&v.ID, &v.Attempts, &v.Reason); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
