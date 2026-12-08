package store

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/gc"
)

const (
	orphanCandidatesCol = "orphan-asset-candidates"
	orphanGCLedgerCol   = "orphan-asset-gc-ledger"
)

type orphanCandidateDoc struct {
	ObjectKey   string    `store:"objectKey"`
	Size        int64     `store:"size"`
	Round       int       `store:"round"`
	FirstSeenAt time.Time `store:"firstSeenAt"`
	LastSeenAt  time.Time `store:"lastSeenAt"`
}

type orphanGCLedgerDoc struct {
	ObjectKey   string    `store:"objectKey"`
	Size        int64     `store:"size"`
	Driver      string    `store:"driver"`
	Action      string    `store:"action"`
	Round       int       `store:"round"`
	FirstSeenAt time.Time `store:"firstSeenAt"`
	RecordedAt  time.Time `store:"recordedAt"`
}

// ActiveReservationFingerprints returns fingerprints for all unexpired or in-flight asset reservations.
func (s Store) ActiveReservationFingerprints(ctx context.Context, now time.Time) ([]string, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	filter := datastore.Or(
		datastore.Gt("expiresAt", now.UTC()),
		datastore.And(
			datastore.Exists("expiresAt", false),
			datastore.In("status", []string{"reserved", "issuing-unknown"}),
		),
	)
	var rows []struct {
		ID   string `store:"_id"`
		Name string `store:"name"`
	}
	if err := ds.Collection(reservations).Find(
		ctx,
		filter,
		datastore.FindOptions{Projection: []string{"_id", "name"}},
		&rows,
	); err != nil {
		return nil, err
	}
	var out []string
	for _, row := range rows {
		if row.ID != "" {
			out = append(out, row.ID)
		}
		if row.Name != "" {
			out = append(out, media.Fingerprint(row.Name))
		}
	}
	return out, nil
}

// ActiveMultipartFingerprints returns fingerprints for all open or unexpired multipart upload sessions.
func (s Store) ActiveMultipartFingerprints(ctx context.Context, now time.Time) ([]string, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	filter := datastore.Or(
		datastore.Eq("status", "open"),
		datastore.Gt("expiresAt", now.UTC()),
	)
	var rows []struct {
		ObjectKey string `store:"objectKey"`
	}
	if err := ds.Collection(multipartSessionsCol).Find(
		ctx,
		filter,
		datastore.FindOptions{Projection: []string{"objectKey"}},
		&rows,
	); err != nil {
		return nil, err
	}
	var out []string
	for _, row := range rows {
		if row.ObjectKey != "" {
			out = append(out, media.Fingerprint(row.ObjectKey))
		}
	}
	return out, nil
}

// UpsertOrphanCandidate records a Round 1 shadow candidate while preserving original firstSeenAt.
func (s Store) UpsertOrphanCandidate(ctx context.Context, cand gc.Candidate) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	round := cand.Round
	if round <= 0 {
		round = 1
	}
	_, err = ds.Collection(orphanCandidatesCol).UpdateOne(
		ctx,
		datastore.Eq("objectKey", cand.ObjectKey),
		datastore.NewMutation().
			SetOnInsert("objectKey", cand.ObjectKey).
			SetOnInsert("round", round).
			SetOnInsert("firstSeenAt", cand.FirstSeenAt.UTC()).
			Set("size", cand.Size).
			Set("lastSeenAt", cand.LastSeenAt.UTC()),
		true,
	)
	return err
}

// DeleteOrphanCandidate removes a rescued or destroyed candidate from orphan-asset-candidates.
func (s Store) DeleteOrphanCandidate(ctx context.Context, objectKey string) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	_, err = ds.Collection(orphanCandidatesCol).DeleteOne(ctx, datastore.Eq("objectKey", objectKey))
	return err
}

// MarkOrphanCandidateRound updates a candidate's round number and lastSeenAt timestamp.
func (s Store) MarkOrphanCandidateRound(ctx context.Context, objectKey string, round int, seenAt time.Time) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	_, err = ds.Collection(orphanCandidatesCol).UpdateOne(
		ctx,
		datastore.Eq("objectKey", objectKey),
		datastore.NewMutation().Set("round", round).Set("lastSeenAt", seenAt.UTC()),
		false,
	)
	return err
}

// ListAllOrphanCandidates lists existing candidates so Round 1 can immediately rescue newly referenced objects.
func (s Store) ListAllOrphanCandidates(ctx context.Context, limit int) ([]gc.Candidate, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	opts := datastore.FindOptions{Sort: []datastore.SortField{{Field: "firstSeenAt"}}}
	if limit > 0 {
		opts.Limit = int64(limit)
	}
	var docs []orphanCandidateDoc
	if err := ds.Collection(orphanCandidatesCol).Find(ctx, datastore.All(), opts, &docs); err != nil {
		return nil, err
	}
	return toCandidates(docs), nil
}

// ListMaturedOrphanCandidates returns candidates whose firstSeenAt is at or before cutoff.
func (s Store) ListMaturedOrphanCandidates(ctx context.Context, cutoff time.Time, limit int) ([]gc.Candidate, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	opts := datastore.FindOptions{Sort: []datastore.SortField{{Field: "firstSeenAt"}}}
	if limit > 0 {
		opts.Limit = int64(limit)
	}
	var docs []orphanCandidateDoc
	if err := ds.Collection(orphanCandidatesCol).Find(ctx, datastore.Lte("firstSeenAt", cutoff.UTC()), opts, &docs); err != nil {
		return nil, err
	}
	return toCandidates(docs), nil
}

func toCandidates(docs []orphanCandidateDoc) []gc.Candidate {
	out := make([]gc.Candidate, 0, len(docs))
	for _, doc := range docs {
		out = append(out, gc.Candidate{
			ObjectKey:   doc.ObjectKey,
			Size:        doc.Size,
			Round:       doc.Round,
			FirstSeenAt: doc.FirstSeenAt.UTC(),
			LastSeenAt:  doc.LastSeenAt.UTC(),
		})
	}
	return out
}

// AppendOrphanGCLedger writes one immutable audit entry into orphan-asset-gc-ledger.
func (s Store) AppendOrphanGCLedger(ctx context.Context, entry gc.LedgerEntry) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	return ds.Collection(orphanGCLedgerCol).InsertOne(ctx, orphanGCLedgerDoc{
		ObjectKey:   entry.ObjectKey,
		Size:        entry.Size,
		Driver:      entry.Driver,
		Action:      entry.Action,
		Round:       entry.Round,
		FirstSeenAt: entry.FirstSeenAt.UTC(),
		RecordedAt:  entry.RecordedAt.UTC(),
	})
}
