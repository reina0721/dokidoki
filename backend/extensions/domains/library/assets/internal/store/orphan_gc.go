package store

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/gc"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	orphanCandidatesCol = "orphan-asset-candidates"
	orphanGCLedgerCol   = "orphan-asset-gc-ledger"
)

type orphanCandidateDoc struct {
	ObjectKey   string    `bson:"objectKey"`
	Size        int64     `bson:"size"`
	Round       int       `bson:"round"`
	FirstSeenAt time.Time `bson:"firstSeenAt"`
	LastSeenAt  time.Time `bson:"lastSeenAt"`
}

type orphanGCLedgerDoc struct {
	ObjectKey   string    `bson:"objectKey"`
	Size        int64     `bson:"size"`
	Driver      string    `bson:"driver"`
	Action      string    `bson:"action"`
	Round       int       `bson:"round"`
	FirstSeenAt time.Time `bson:"firstSeenAt"`
	RecordedAt  time.Time `bson:"recordedAt"`
}

// ActiveReservationFingerprints returns fingerprints for all unexpired or in-flight asset reservations.
func (s Store) ActiveReservationFingerprints(ctx context.Context, now time.Time) ([]string, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	filter := bson.M{
		"$or": bson.A{
			bson.M{"expiresAt": bson.M{"$gt": now.UTC()}},
			bson.M{"expiresAt": bson.M{"$exists": false}, "status": bson.M{"$in": bson.A{"reserved", "issuing-unknown"}}},
		},
	}
	cur, err := db.Collection(reservations).Find(
		ctx,
		filter,
		options.Find().SetProjection(bson.M{"_id": 1, "name": 1}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors do not invalidate already decoded reservation rows.
		_ = cur.Close(ctx)
	}()
	var out []string
	for cur.Next(ctx) {
		var row struct {
			ID   string `bson:"_id"`
			Name string `bson:"name"`
		}
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		if row.ID != "" {
			out = append(out, row.ID)
		}
		if row.Name != "" {
			out = append(out, media.Fingerprint(row.Name))
		}
	}
	return out, cur.Err()
}

// ActiveMultipartFingerprints returns fingerprints for all open or unexpired multipart upload sessions.
func (s Store) ActiveMultipartFingerprints(ctx context.Context, now time.Time) ([]string, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	filter := bson.M{
		"$or": bson.A{
			bson.M{"status": "open"},
			bson.M{"expiresAt": bson.M{"$gt": now.UTC()}},
		},
	}
	cur, err := db.Collection(multipartSessionsCol).Find(
		ctx,
		filter,
		options.Find().SetProjection(bson.M{"objectKey": 1}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors do not invalidate already decoded multipart session rows.
		_ = cur.Close(ctx)
	}()
	var out []string
	for cur.Next(ctx) {
		var row struct {
			ObjectKey string `bson:"objectKey"`
		}
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		if row.ObjectKey != "" {
			out = append(out, media.Fingerprint(row.ObjectKey))
		}
	}
	return out, cur.Err()
}

// UpsertOrphanCandidate records a Round 1 shadow candidate while preserving original firstSeenAt.
func (s Store) UpsertOrphanCandidate(ctx context.Context, cand gc.Candidate) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	round := cand.Round
	if round <= 0 {
		round = 1
	}
	_, err = db.Collection(orphanCandidatesCol).UpdateOne(
		ctx,
		bson.M{"objectKey": cand.ObjectKey},
		bson.M{
			"$setOnInsert": bson.M{
				"objectKey":   cand.ObjectKey,
				"round":       round,
				"firstSeenAt": cand.FirstSeenAt.UTC(),
			},
			"$set": bson.M{
				"size":       cand.Size,
				"lastSeenAt": cand.LastSeenAt.UTC(),
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	return err
}

// DeleteOrphanCandidate removes a rescued or destroyed candidate from orphan-asset-candidates.
func (s Store) DeleteOrphanCandidate(ctx context.Context, objectKey string) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	_, err = db.Collection(orphanCandidatesCol).DeleteOne(ctx, bson.M{"objectKey": objectKey})
	return err
}

// MarkOrphanCandidateRound updates a candidate's round number and lastSeenAt timestamp.
func (s Store) MarkOrphanCandidateRound(ctx context.Context, objectKey string, round int, seenAt time.Time) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	_, err = db.Collection(orphanCandidatesCol).UpdateOne(
		ctx,
		bson.M{"objectKey": objectKey},
		bson.M{"$set": bson.M{"round": round, "lastSeenAt": seenAt.UTC()}},
	)
	return err
}

// ListAllOrphanCandidates lists existing candidates so Round 1 can immediately rescue newly referenced objects.
func (s Store) ListAllOrphanCandidates(ctx context.Context, limit int) ([]gc.Candidate, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	opts := options.Find().SetSort(bson.D{{Key: "firstSeenAt", Value: 1}})
	if limit > 0 {
		opts.SetLimit(int64(limit))
	}
	cur, err := db.Collection(orphanCandidatesCol).Find(ctx, bson.M{}, opts)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors do not invalidate already decoded candidate rows.
		_ = cur.Close(ctx)
	}()
	return decodeCandidates(ctx, cur)
}

// ListMaturedOrphanCandidates returns candidates whose firstSeenAt is at or before cutoff.
func (s Store) ListMaturedOrphanCandidates(ctx context.Context, cutoff time.Time, limit int) ([]gc.Candidate, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	opts := options.Find().SetSort(bson.D{{Key: "firstSeenAt", Value: 1}})
	if limit > 0 {
		opts.SetLimit(int64(limit))
	}
	cur, err := db.Collection(orphanCandidatesCol).Find(
		ctx,
		bson.M{"firstSeenAt": bson.M{"$lte": cutoff.UTC()}},
		opts,
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors do not invalidate already decoded candidate rows.
		_ = cur.Close(ctx)
	}()
	return decodeCandidates(ctx, cur)
}

func decodeCandidates(ctx context.Context, cur interface {
	Next(context.Context) bool
	Decode(any) error
	Err() error
}) ([]gc.Candidate, error) {
	var out []gc.Candidate
	for cur.Next(ctx) {
		var doc orphanCandidateDoc
		if err := cur.Decode(&doc); err != nil {
			return nil, err
		}
		out = append(out, gc.Candidate{
			ObjectKey:   doc.ObjectKey,
			Size:        doc.Size,
			Round:       doc.Round,
			FirstSeenAt: doc.FirstSeenAt.UTC(),
			LastSeenAt:  doc.LastSeenAt.UTC(),
		})
	}
	return out, cur.Err()
}

// AppendOrphanGCLedger writes one immutable audit entry into orphan-asset-gc-ledger.
func (s Store) AppendOrphanGCLedger(ctx context.Context, entry gc.LedgerEntry) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	_, err = db.Collection(orphanGCLedgerCol).InsertOne(ctx, orphanGCLedgerDoc{
		ObjectKey:   entry.ObjectKey,
		Size:        entry.Size,
		Driver:      entry.Driver,
		Action:      entry.Action,
		Round:       entry.Round,
		FirstSeenAt: entry.FirstSeenAt.UTC(),
		RecordedAt:  entry.RecordedAt.UTC(),
	})
	return err
}
