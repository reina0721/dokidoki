package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
)

func CompletionSchema() []string {
	return []string{`CREATE TABLE asset_upload_receipts (
 reservation TEXT PRIMARY KEY REFERENCES asset_reservations(id), object TEXT UNIQUE NOT NULL,
 playback TEXT UNIQUE NOT NULL, version TEXT NOT NULL, bytes INTEGER NOT NULL CHECK(bytes>=0)
 ) STRICT, WITHOUT ROWID`}
}
func (s Store) RecordCompletion(ctx context.Context, c media.Completion) error {
	if !api.ValidCompletion(c) {
		return api.ErrCompletion
	}
	run, err := s.writer(ctx)
	if err != nil {
		return err
	}
	id, object, playback := media.Fingerprint(c.ReservationID), media.Fingerprint(c.Object), media.Fingerprint(c.Playback)
	var generation int64
	err = run.QueryRowContext(ctx, `SELECT generation FROM asset_reservations WHERE id=? AND owner=? AND purpose=? AND (declared_bytes IS NULL OR declared_bytes=?) AND generation=1`, id, c.Owner, c.Purpose, c.Bytes).Scan(&generation)
	if errors.Is(err, sql.ErrNoRows) {
		return api.ErrCompletion
	}
	if err != nil {
		return err
	}
	_, err = run.ExecContext(ctx, `INSERT INTO asset_upload_receipts(reservation,object,playback,version,bytes) VALUES(?,?,?,?,?) ON CONFLICT DO NOTHING`, id, object, playback, c.Version, c.Bytes)
	if err != nil {
		return err
	}
	var confirmed bool
	err = run.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM asset_upload_receipts WHERE reservation=? AND object=? AND playback=? AND version=? AND bytes=?)`, id, object, playback, c.Version, c.Bytes).Scan(&confirmed)
	if err != nil {
		return err
	}
	if !confirmed {
		return api.ErrCompletion
	}
	_, err = run.ExecContext(ctx, `UPDATE asset_references SET source=CASE WHEN owner=? THEN 'pending' ELSE 'ownership-mismatch' END,generation=? WHERE purpose=? AND asset IN (?,?)`, c.Owner, generation, c.Purpose, object, playback)
	return err
}
