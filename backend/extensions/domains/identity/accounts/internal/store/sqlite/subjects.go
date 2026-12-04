// Package sqlite owns relational persistence for the accounts domain.
package sqlite

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"math"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
)

// Runner is satisfied by the host's pool, pinned read connection or active transaction.
type Runner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type Database interface {
	Runner(context.Context) (Runner, error)
}

type Subjects struct{ DB Database }

type missingAccount struct{}

func (missingAccount) Error() string       { return "account not found" }
func (missingAccount) Unwrap() error       { return sql.ErrNoRows }
func (missingAccount) AccountAbsent() bool { return true }

func normalizeMissing(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return missingAccount{}
	}
	return err
}

func (s Subjects) HintUUID(ctx context.Context, uid int64, hint string) (string, error) {
	if uid <= 0 || uid > identifier.MaxUID || hint == "" {
		return "", nil
	}
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return "", err
	}
	var uuid string
	var saved sql.NullString
	err = run.QueryRowContext(ctx, "SELECT uuid, bootstrap_hint FROM accounts WHERE uid = ?", uid).Scan(&uuid, &saved)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !saved.Valid || subtle.ConstantTimeCompare([]byte(saved.String), []byte(hint)) != 1 {
		return "", nil
	}
	return uuid, nil
}

func (s Subjects) TargetUUID(ctx context.Context, uid float64) (string, error) {
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return "", err
	}
	var uuid string
	err = run.QueryRowContext(ctx, "SELECT uuid FROM accounts WHERE uid = ?", uid).Scan(&uuid)
	return uuid, normalizeMissing(err)
}

type uidPair = struct {
	UID  int64
	UUID string
}

func (s Subjects) UIDs(ctx context.Context, uids []float64) ([]uidPair, error) {
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	// One bound array avoids SQLite's host-parameter limit and keeps membership
	// a single snapshot. Fractional/non-finite numbers cannot match an INTEGER UID.
	ids := make([]int64, 0, len(uids))
	for _, v := range uids {
		if math.Trunc(v) == v && v >= -1<<63 && v < 1<<63 {
			ids = append(ids, int64(v))
		}
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := run.QueryContext(ctx, "SELECT uid, uuid FROM accounts WHERE uid IN (SELECT value FROM json_each(?)) ORDER BY uid", string(encoded))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []uidPair
	for rows.Next() {
		var pair uidPair
		if err := rows.Scan(&pair.UID, &pair.UUID); err != nil {
			return nil, err
		}
		result = append(result, pair)
	}
	return result, rows.Err()
}

func subjectColumn(subject api.Subject) (string, any) {
	if subject.UID != nil {
		if subject.UUID != "" || *subject.UID < 0 || *subject.UID > identifier.MaxUID {
			return "", nil
		}
		return "uid", *subject.UID
	}
	if subject.UUID != "" {
		return "uuid", subject.UUID
	}
	return "", nil
}

func (s Subjects) ValidSession(ctx context.Context, subject api.Subject, token string) (bool, error) {
	col, id := subjectColumn(subject)
	if col == "" || token == "" {
		return false, nil
	}
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return false, err
	}
	var ok bool
	err = run.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM accounts WHERE "+col+" = ? AND token = ?)", id, token).Scan(&ok)
	return ok, err
}

func (s Subjects) ProfileAccount(ctx context.Context, subject api.Subject, token string) (string, int64, error) {
	col, id := subjectColumn(subject)
	if col == "" {
		return "", 0, missingAccount{}
	}
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return "", 0, err
	}
	query := "SELECT uuid, coalesce(uid, 0) FROM accounts WHERE " + col + " = ?"
	args := []any{id}
	if token != "" {
		query += " AND token = ?"
		args = append(args, token)
	}
	var uuid string
	var uid int64
	err = run.QueryRowContext(ctx, query, args...).Scan(&uuid, &uid)
	return uuid, uid, normalizeMissing(err)
}

func (missingAccount) Is(err error) bool { return err == transaction.ErrNotFound }
