package sqlite

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/naturalkey"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"strconv"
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
type Writer struct {
	Database Database
	Tx       transaction.Transactor
	Boundary transaction.Boundary
}

func Schema() []string {
	return []string{
		`CREATE TABLE history_entries(history_key INTEGER PRIMARY KEY,wire_id TEXT NOT NULL UNIQUE CHECK(json_valid(wire_id)),owner_uuid TEXT,uid INTEGER,category TEXT,entry_id TEXT,entry_id_json TEXT CHECK(json_valid(entry_id_json)),anchor_json TEXT CHECK(json_valid(anchor_json)),updated_ms INTEGER,edited_ms INTEGER,extras_json TEXT NOT NULL DEFAULT '{}' CHECK(json_valid(extras_json) AND json_type(extras_json)='object'),invalid_fields TEXT NOT NULL DEFAULT '{}' CHECK(json_valid(invalid_fields) AND json_type(invalid_fields)='object')) STRICT`,
		`CREATE INDEX history_entry_natural ON history_entries(owner_uuid,uid,category,entry_id)`, `CREATE INDEX history_filter ON history_entries(uid,category)`,
		`CREATE TABLE watch_facts(wire_id TEXT PRIMARY KEY,owner_uuid TEXT,uid INTEGER,kvid INTEGER,watched_ms INTEGER,created_ms INTEGER,edited_ms INTEGER,created_by TEXT,edited_by TEXT,version INTEGER NOT NULL DEFAULT 0) STRICT`,
		`CREATE INDEX watch_fact_range ON watch_facts(owner_uuid,uid,kvid,watched_ms)`, `CREATE INDEX watch_fact_uid ON watch_facts(uid)`, `CREATE INDEX watch_fact_kvid ON watch_facts(kvid)`, `CREATE INDEX watch_fact_time ON watch_facts(watched_ms)`,
	}
}
func stableID(parts ...string) string {
	id := naturalkey.Digest12(parts...)
	return hex.EncodeToString(id[:])
}
func (s Writer) save(ctx context.Context, uuid string, uid int64, category, id string, anchor *string, setAnchor bool, now int64) (json.RawMessage, error) {
	var out json.RawMessage
	err := s.Tx.Within(ctx, func(tx context.Context) error {
		db, err := s.Database.Runner(tx)
		if err != nil {
			return err
		}
		if _, err = db.ExecContext(tx, "UPDATE history_entries SET history_key=history_key WHERE 0"); err != nil {
			return err
		}
		var key int64
		var wire, extras, invalid string
		var prev []byte
		err = db.QueryRowContext(tx, `SELECT history_key,wire_id,anchor_json,extras_json,invalid_fields FROM history_entries WHERE owner_uuid=? AND uid=? AND category=? AND entry_id=? AND entry_id_json IS NULL ORDER BY history_key LIMIT 1`, uuid, uid, category, id).Scan(&key, &wire, &prev, &extras, &invalid)
		missing := errors.Is(err, sql.ErrNoRows)
		if err != nil && !missing {
			return err
		}
		if setAnchor {
			prev, err = json.Marshal(anchor)
			if err != nil {
				return err
			}
		}
		var anchorArg any
		if prev != nil {
			anchorArg = string(prev)
		}
		if missing {
			wire = strconv.Quote(stableID(uuid, strconv.FormatInt(uid, 10), category, id))
			extras = `{"__v":0}`
			invalid = "{}"
			_, err = db.ExecContext(tx, `INSERT INTO history_entries(wire_id,owner_uuid,uid,category,entry_id,anchor_json,updated_ms,edited_ms,extras_json) VALUES(?,?,?,?,?,?,?,?,?)`, wire, uuid, uid, category, id, anchorArg, now, now, extras)
		} else {
			_, err = db.ExecContext(tx, `UPDATE history_entries SET anchor_json=?,updated_ms=?,edited_ms=?,invalid_fields=json_remove(invalid_fields,'$.lastUpdateDateTime','$.editDateTime') WHERE history_key=?`, anchorArg, now, now, key)
			if err == nil && setAnchor {
				_, err = db.ExecContext(tx, "UPDATE history_entries SET invalid_fields=json_remove(invalid_fields,'$.anchor') WHERE history_key=?", key)
			}
		}
		if err != nil {
			return err
		}
		if !setAnchor {
			return nil
		}
		var fields map[string]json.RawMessage
		if err = json.Unmarshal([]byte(extras), &fields); err != nil {
			return err
		}
		fields["_id"] = json.RawMessage(wire)
		fields["UUID"], _ = json.Marshal(uuid)
		fields["uid"], _ = json.Marshal(uid)
		fields["category"], _ = json.Marshal(category)
		fields["id"], _ = json.Marshal(id)
		fields["lastUpdateDateTime"], _ = json.Marshal(now)
		fields["editDateTime"], _ = json.Marshal(now)
		fields["anchor"] = prev
		var broken map[string]json.RawMessage
		if err = json.Unmarshal([]byte(invalid), &broken); err != nil {
			return err
		}
		delete(broken, "lastUpdateDateTime")
		delete(broken, "editDateTime")
		delete(broken, "anchor")
		if len(broken) > 0 {
			out = json.RawMessage{0xff}
			return nil
		}
		out, err = json.Marshal(fields)
		if err == nil {
			out, err = canonical(out)
		}
		return err
	})
	return out, err
}
func (s Writer) MergeBrowsingHistory(ctx context.Context, uuid string, uid int64, category, id string, anchor *string, now int64) (json.RawMessage, error) {
	return s.save(ctx, uuid, uid, category, id, anchor, true, now)
}
func (s Writer) RecordHistory(ctx context.Context, uuid string, uid, kvid int64, now time.Time) error {
	_, err := s.save(ctx, uuid, uid, "video", strconv.FormatInt(kvid, 10), nil, false, now.UnixMilli())
	return err
}
func (s Writer) RecordWatch(ctx context.Context, uuid string, uid, kvid int64, now time.Time) error {
	return s.Write(ctx, api.Observation{UUID: uuid, UID: uid, Video: kvid, At: now})
}
func (s Writer) Independent(ctx context.Context) bool {
	v, err := s.Boundary.View(ctx)
	return err != nil || v != transaction.Public
}
func facts(ctx context.Context, db Runner, o api.Observation) (int, error) {
	var count int
	start, end := o.Window()
	err := db.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT 1 FROM watch_facts WHERE owner_uuid=? AND uid=? AND kvid=? AND watched_ms BETWEEN ? AND ? LIMIT 2)`, o.UUID, o.UID, o.Video, start, end).Scan(&count)
	return count, err
}
func (s Writer) observe(tx context.Context, o api.Observation) (bool, error) {
	db, err := s.Database.Runner(tx)
	if err != nil {
		return false, err
	}
	if _, err = db.ExecContext(tx, "UPDATE watch_facts SET wire_id=wire_id WHERE 0"); err != nil {
		return false, err
	}
	count, err := facts(tx, db, o)
	if err != nil || count > 0 {
		return false, err
	}
	start, _ := o.Window()
	id := stableID(o.UUID, strconv.FormatInt(o.UID, 10), strconv.FormatInt(o.Video, 10), strconv.FormatInt(start, 10))
	now := o.At.UnixMilli()
	_, err = db.ExecContext(tx, `INSERT INTO watch_facts(wire_id,owner_uuid,uid,kvid,watched_ms,created_ms,edited_ms,created_by,edited_by) VALUES(?,?,?,?,?,?,?,?,?)`, id, o.UUID, o.UID, o.Video, now, now, now, o.UUID, o.UUID)
	return err == nil, err
}
func (s Writer) Write(ctx context.Context, o api.Observation) error {
	return s.Tx.Within(ctx, func(tx context.Context) error { _, err := s.observe(tx, o); return err })
}
func (s Writer) Shared(ctx context.Context, o api.Observation, seal func() bool) (bool, error) {
	var inserted bool
	write, cancel := context.WithTimeout(ctx, 8*time.Second)
	err := s.Boundary.OwnCommit(write, func(tx context.Context) error { var e error; inserted, e = s.observe(tx, o); return e })
	cancel()
	joined := seal()
	if err == nil && (inserted || !joined) {
		return true, nil
	}
	if err != nil && !errors.Is(err, transaction.ErrCommitUnknown) && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, transaction.ErrUnique) {
		return false, err
	}
	read, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	db, e := s.Database.Runner(read)
	if e != nil {
		return false, e
	}
	n, e := facts(read, db, o)
	if e != nil {
		return false, e
	}
	if n == 0 {
		if err != nil {
			return false, err
		}
		return false, errors.New("watch disappeared before confirmation")
	}
	if n > 1 && err != nil {
		retry, done := context.WithTimeout(ctx, 8*time.Second)
		defer done()
		return false, s.Write(retry, o)
	}
	return n == 1, nil
}
