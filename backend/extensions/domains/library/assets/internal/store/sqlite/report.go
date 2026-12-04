package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

// Report group names are stable operator output. SQL identifiers stay private.
func (s Store) Tallies(ctx context.Context, asOf time.Time) ([]maintenance.Tally, error) {
	db, err := s.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	const reservations = "media-asset-reservations"
	const references = "media-asset-references"
	var out []maintenance.Tally
	for _, q := range []struct {
		group, query string
		labels       []string
	}{
		{reservations, "SELECT status,count(*) FROM asset_reservations GROUP BY status", []string{"reserved", "issued", "issuing-unknown"}},
		{references, "SELECT source,count(*) FROM asset_references GROUP BY source", []string{"pending", "default", "external", "historical", "ownership-mismatch"}},
		{reservations, "SELECT correlation,count(*) FROM asset_reservations a WHERE NOT EXISTS (SELECT 1 FROM asset_upload_receipts c WHERE c.reservation=a.id) GROUP BY correlation", []string{"unknown"}},
		{references, "SELECT entity_stage,count(*) FROM asset_references WHERE entity_stage IS NOT NULL GROUP BY entity_stage", []string{"approved", "archived"}},
	} {
		rows, err := db.QueryContext(ctx, q.query)
		if err != nil {
			return nil, err
		}
		counts := map[string]int64{}
		for rows.Next() {
			var label string
			var n int64
			if err := rows.Scan(&label, &n); err != nil {
				rows.Close()
				return nil, err
			}
			counts[label] = n
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		for _, label := range q.labels {
			out = append(out, maintenance.Tally{Group: q.group, Class: label, Count: counts[label]})
		}
	}
	var expired int64
	var oldest sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE expires_ms<=?),min(created_ms) FILTER(WHERE status IN ('reserved','issuing-unknown')) FROM asset_reservations`, asOf.UnixMilli()).Scan(&expired, &oldest); err != nil {
		return nil, err
	}
	var seconds int64
	if oldest.Valid {
		seconds = max(0, int64(asOf.Sub(time.UnixMilli(oldest.Int64))/time.Second))
	}
	return append(out, maintenance.Tally{Group: reservations, Class: "past-ticket-expiry", Count: expired}, maintenance.Tally{Group: reservations, Class: "oldest-pending-age-seconds", Count: seconds}), nil
}
func (s Store) Untracked(ctx context.Context, uses []media.Use) (int64, error) {
	db, err := s.DB.Runner(ctx)
	if err != nil {
		return 0, err
	}
	payload, err := json.Marshal(uses)
	if err != nil {
		return 0, err
	}
	var n int64
	err = db.QueryRowContext(ctx, `SELECT count(*) FROM json_each(?) AS input WHERE NOT EXISTS(
 SELECT 1 FROM asset_references AS ref WHERE ref.entity=input.value->>'$.Entity'
 AND ref.slot=input.value->>'$.Slot' AND coalesce(ref.asset,'')=input.value->>'$.Fingerprint')`, string(payload)).Scan(&n)
	return n, err
}
