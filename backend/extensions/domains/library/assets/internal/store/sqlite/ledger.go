// Package store persists reservations and media reference slots in the selected business file.
package store

import (
	"context"
	"database/sql"
	"errors"
	"net/url"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
)

type Runner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type Database interface {
	Runner(context.Context) (Runner, error)
}
type Store struct {
	DB       Database
	Boundary transaction.Boundary
}

func Schema() []string {
	return []string{
		`CREATE TABLE asset_reservations (
  id TEXT PRIMARY KEY, name TEXT NOT NULL, owner TEXT NOT NULL, purpose TEXT NOT NULL,
  generation INTEGER NOT NULL CHECK (generation>0),
  status TEXT NOT NULL CHECK (status IN ('reserved','issued','issuing-unknown')),
  created_ms INTEGER NOT NULL, expires_ms INTEGER, declared_bytes INTEGER CHECK(declared_bytes>=0),
  correlation TEXT NOT NULL CHECK(correlation IN ('planned','unknown'))
 ) STRICT`,
		`CREATE INDEX asset_reservation_status ON asset_reservations(status,created_ms)`,
		`CREATE TABLE asset_references (
  entity TEXT NOT NULL, slot TEXT NOT NULL, owner TEXT NOT NULL, purpose TEXT NOT NULL,asset TEXT,
  source TEXT NOT NULL CHECK(source IN ('default','historical','external','pending','ownership-mismatch')),
  generation INTEGER, entity_stage TEXT CHECK(entity_stage IN ('approved','archived')),
  PRIMARY KEY (entity,slot)
 ) STRICT, WITHOUT ROWID`,
	}
}

// Signing performs two independently committed writes around the external request.
func (s Store) journal(ctx context.Context) (Runner, error) {
	v, err := s.Boundary.View(ctx)
	if err != nil {
		return nil, err
	}
	if v == transaction.Active {
		return nil, transaction.ErrAlreadyJoined
	}
	return s.DB.Runner(ctx)
}
func (s Store) Reserve(ctx context.Context, v api.Reservation) error {
	if !v.Valid() {
		return errors.New("invalid media reservation")
	}
	r, err := s.journal(ctx)
	if err != nil {
		return err
	}
	var expires *int64
	if !v.Expires.IsZero() {
		ms := v.Expires.UnixMilli()
		expires = &ms
	}
	correlation := "planned"
	if v.Name == "" {
		correlation = "unknown"
	}
	_, err = r.ExecContext(ctx, `INSERT INTO asset_reservations(id,name,owner,purpose,generation,status,created_ms,expires_ms,declared_bytes,correlation) VALUES(?,?,?,?,1,'reserved',?,?,?,?)`, media.Fingerprint(v.ID), v.Name, v.Owner, v.Purpose, v.Created.UnixMilli(), expires, v.DeclaredBytes, correlation)
	return err
}

func (s Store) Finish(ctx context.Context, id string, issued bool) error {
	r, err := s.journal(ctx)
	if err != nil {
		return err
	}
	status := "issuing-unknown"
	if issued {
		status = "issued"
	}
	result, err := r.ExecContext(ctx, `UPDATE asset_reservations SET status=? WHERE id=? AND generation=1 AND (status IN ('reserved','issuing-unknown') OR status=?)`, status, media.Fingerprint(id), status)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return errors.New("media reservation no longer current")
	}
	return err
}
func (s Store) writer(ctx context.Context) (Runner, error) {
	if err := s.Boundary.RequireJoined(ctx); err != nil {
		return nil, err
	}
	return s.DB.Runner(ctx)
}

func (s Store) Attach(ctx context.Context, owner, purpose, entity, slot, name string) error {
	r, err := s.writer(ctx)
	if err != nil {
		return err
	}
	if owner == "" || purpose == "" || entity == "" || slot == "" {
		return errors.New("invalid media reference")
	}
	var asset *string
	var generation *int64
	source := "default"
	if name != "" {
		fingerprint := media.Fingerprint(name)
		asset = &fingerprint
		var who, kind string
		var n int64
		err = r.QueryRowContext(ctx, "SELECT owner,purpose,generation FROM asset_reservations WHERE id=?", fingerprint).Scan(&who, &kind, &n)
		if errors.Is(err, sql.ErrNoRows) && purpose == "video-stream" {
			err = r.QueryRowContext(ctx, `SELECT a.owner,a.purpose,a.generation FROM asset_upload_receipts c JOIN asset_reservations a ON a.id=c.reservation WHERE c.object=? OR c.playback=?`, fingerprint, fingerprint).Scan(&who, &kind, &n)
		}
		switch {
		case errors.Is(err, sql.ErrNoRows):
			source = "historical"
			if u, e := url.Parse(name); e == nil && (u.Scheme == "http" || u.Scheme == "https") {
				source = "external"
			}
		case err != nil:
			return err
		case who != owner || kind != purpose:
			source = "ownership-mismatch"
		default:
			source = "pending"
		}
		generation = &n
	}
	_, err = r.ExecContext(ctx, `INSERT INTO asset_references(entity,slot,owner,purpose,asset,source,generation) VALUES(?,?,?,?,?,?,?)
 ON CONFLICT(entity,slot) DO UPDATE SET owner=excluded.owner,purpose=excluded.purpose,asset=excluded.asset,source=excluded.source,generation=excluded.generation`, entity, slot, owner, purpose, asset, source, generation)
	return err
}
func (s Store) Detach(ctx context.Context, owner, purpose, entity, slot string) error {
	r, err := s.writer(ctx)
	if err != nil {
		return err
	}
	if owner == "" || purpose == "" || entity == "" || slot == "" {
		return errors.New("invalid media reference")
	}
	_, err = r.ExecContext(ctx, `DELETE FROM asset_references WHERE owner=? AND purpose=? AND entity=? AND slot=?`, owner, purpose, entity, slot)
	return err
}
func (s Store) Mark(ctx context.Context, entity, stage string) error {
	r, err := s.writer(ctx)
	if err != nil {
		return err
	}
	if entity == "" || stage != "approved" && stage != "archived" {
		return errors.New("invalid media review")
	}
	_, err = r.ExecContext(ctx, `UPDATE asset_references SET entity_stage=? WHERE entity=?`, stage, entity)
	return err
}
