package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/internal/sqlconn"
)

type sqlPrimary struct {
	conn  sqlconn.Connection
	days  int
	clock clock.Source
}

func isPostgresDriver(driver string) bool {
	d := strings.ToLower(strings.TrimSpace(driver))
	return d == "postgresql" || d == "postgres"
}

func rebindAuditSQL(driver, query string) string {
	if !isPostgresDriver(driver) {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 16)
	idx := 1
	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(idx))
			idx++
			continue
		}
		b.WriteByte(query[i])
	}
	return b.String()
}

func setupSQL(ctx context.Context, conn sqlconn.Connection, cfg Settings, source clock.Source) (*sqlPrimary, error) {
	db := sqlconn.DB(conn)
	if db == nil {
		return nil, errors.New("audit relational store unavailable")
	}
	opCtx := sqlconn.Independent(ctx)
	ddl := []string{
		`CREATE TABLE IF NOT EXISTS audit_facts (
			id TEXT PRIMARY KEY,
			correlation_id TEXT NOT NULL,
			action TEXT NOT NULL,
			actor TEXT NOT NULL DEFAULT '',
			object TEXT NOT NULL DEFAULT '',
			outcome TEXT NOT NULL,
			occurred_at BIGINT NOT NULL,
			confirmed_at BIGINT NOT NULL,
			expires_at BIGINT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS audit_facts_occurred_desc ON audit_facts (occurred_at DESC)`,
		`CREATE INDEX IF NOT EXISTS audit_facts_action_occurred_desc ON audit_facts (action, occurred_at DESC)`,
		`CREATE INDEX IF NOT EXISTS audit_facts_actor_occurred_desc ON audit_facts (actor, occurred_at DESC)`,
		`CREATE INDEX IF NOT EXISTS audit_facts_object_occurred_desc ON audit_facts (object, occurred_at DESC)`,
		`CREATE INDEX IF NOT EXISTS audit_facts_expires_at ON audit_facts (expires_at)`,
	}
	for _, stmt := range ddl {
		if _, err := db.ExecContext(opCtx, stmt); err != nil {
			return nil, errors.New("audit relational schema unavailable")
		}
	}
	days := cfg.Days
	if days <= 0 {
		days = 365
	}
	return &sqlPrimary{conn: conn, days: days, clock: source}, nil
}

func (p *sqlPrimary) sameTransaction(context.Context) bool { return false }

func (p *sqlPrimary) put(ctx context.Context, f audit.Fact) error {
	db := sqlconn.DB(p.conn)
	if db == nil {
		return errors.New("audit relational store unavailable")
	}
	driver := sqlconn.Driver(p.conn)
	doc := entry(f, p.days, clock.Now(p.clock))
	opCtx := sqlconn.Independent(ctx)

	ins := rebindAuditSQL(driver, `INSERT INTO audit_facts (
		id, correlation_id, action, actor, object, outcome, occurred_at, confirmed_at, expires_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (id) DO NOTHING`)
	res, err := db.ExecContext(opCtx, ins,
		doc.ID, doc.Correlation, doc.Action, doc.Actor, doc.Object, doc.Outcome,
		doc.Occurred.UnixMilli(), doc.Confirmed.UnixMilli(), doc.Expires.UnixMilli(),
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 1 {
		return nil
	}

	var found document
	var occurredMs, confirmedMs, expiresMs int64
	sel := rebindAuditSQL(driver, `SELECT id, correlation_id, action, actor, object, outcome, occurred_at, confirmed_at, expires_at FROM audit_facts WHERE id = ?`)
	if err := db.QueryRowContext(opCtx, sel, doc.ID).Scan(
		&found.ID, &found.Correlation, &found.Action, &found.Actor, &found.Object, &found.Outcome,
		&occurredMs, &confirmedMs, &expiresMs,
	); err != nil {
		return err
	}
	found.Occurred = time.UnixMilli(occurredMs).UTC()
	found.Confirmed = time.UnixMilli(confirmedMs).UTC()
	found.Expires = time.UnixMilli(expiresMs).UTC()
	if !doc.same(found) {
		return errConflict
	}
	return nil
}

func (p *sqlPrimary) query(ctx context.Context, filter audit.QueryFilter) (audit.QueryPage, error) {
	db := sqlconn.DB(p.conn)
	if db == nil {
		return audit.QueryPage{}, errReaderUnavailable
	}
	driver := sqlconn.Driver(p.conn)
	_, pageSize, skip := normalizePagination(filter.Page, filter.PageSize)
	opCtx := sqlconn.Independent(ctx)

	var conds []string
	var args []any
	if action := strings.TrimSpace(filter.Action); action != "" {
		conds = append(conds, "action = ?")
		args = append(args, action)
	}
	if actor := strings.TrimSpace(filter.Actor); actor != "" {
		conds = append(conds, "actor = ?")
		args = append(args, actor)
	}
	if object := strings.TrimSpace(filter.Object); object != "" {
		conds = append(conds, "object = ?")
		args = append(args, object)
	}
	if outcome := strings.TrimSpace(filter.Outcome); outcome != "" {
		conds = append(conds, "outcome = ?")
		args = append(args, outcome)
	}
	if filter.From != nil {
		conds = append(conds, "occurred_at >= ?")
		args = append(args, filter.From.UTC().UnixMilli())
	}
	if filter.To != nil {
		conds = append(conds, "occurred_at <= ?")
		args = append(args, filter.To.UTC().UnixMilli())
	}
	whereClause := ""
	if len(conds) > 0 {
		whereClause = " WHERE " + strings.Join(conds, " AND ")
	}

	var total int64
	countSQL := rebindAuditSQL(driver, "SELECT COUNT(*) FROM audit_facts"+whereClause)
	if err := db.QueryRowContext(opCtx, countSQL, args...).Scan(&total); err != nil {
		return audit.QueryPage{}, err
	}
	if total == 0 || skip >= total {
		return audit.QueryPage{Items: []audit.Fact{}, Total: total}, nil
	}

	pageArgs := append(append([]any{}, args...), pageSize, skip)
	listSQL := rebindAuditSQL(driver, "SELECT id, correlation_id, action, actor, object, outcome, occurred_at FROM audit_facts"+
		whereClause+" ORDER BY occurred_at DESC LIMIT ? OFFSET ?")
	rows, err := db.QueryContext(opCtx, listSQL, pageArgs...)
	if err != nil {
		return audit.QueryPage{}, err
	}
	defer func() {
		// Rows already consumed or primary query error returned; close error does not alter page result.
		_ = rows.Close()
	}()

	items := make([]audit.Fact, 0, pageSize)
	for rows.Next() {
		var f audit.Fact
		var occurredMs int64
		if err := rows.Scan(&f.ID, &f.CorrelationID, &f.Action, &f.Actor, &f.Object, &f.Outcome, &occurredMs); err != nil {
			return audit.QueryPage{}, err
		}
		f.OccurredAt = time.UnixMilli(occurredMs).UTC()
		items = append(items, f)
	}
	if err := rows.Err(); err != nil {
		return audit.QueryPage{}, err
	}
	return audit.QueryPage{Items: items, Total: total}, nil
}

func (p *sqlPrimary) pruneExpired(ctx context.Context) {
	db := sqlconn.DB(p.conn)
	if db == nil {
		return
	}
	nowMs := clock.Now(p.clock).UTC().UnixMilli()
	q := rebindAuditSQL(sqlconn.Driver(p.conn), `DELETE FROM audit_facts WHERE expires_at <= ?`)
	_, _ = db.ExecContext(sqlconn.Independent(ctx), q, nowMs)
}
