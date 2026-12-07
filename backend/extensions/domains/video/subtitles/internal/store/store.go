package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// AssetReferences matches assets.references@1 without cross-leaf Go imports.
type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}

type Store struct {
	conn       docconn.Connection
	tx         transaction.Transactor
	references AssetReferences
}

func New(conn docconn.Connection, tx transaction.Transactor, refs AssetReferences) *Store {
	return &Store{conn: conn, tx: tx, references: refs}
}

func (s *Store) db() (*mongo.Database, error) {
	if s == nil || s.conn == nil {
		return nil, api.ErrStoreUnavailable
	}
	db := docconn.Database(s.conn)
	if db == nil {
		return nil, api.ErrStoreUnavailable
	}
	return db, nil
}

func (s *Store) withinTx(ctx context.Context, fn func(context.Context) error) error {
	if s.tx != nil {
		return s.tx.Within(ctx, fn)
	}
	return fn(ctx)
}

type subtitleDoc struct {
	SubtitleID           string `bson:"subtitleId"`
	VideoUUID            string `bson:"videoUuid"`
	PartID               string `bson:"partId"`
	Language             string `bson:"language"`
	Label                string `bson:"label"`
	Format               string `bson:"format"`
	Source               string `bson:"source"`
	ContributorAccountID string `bson:"contributorAccountId"`
	ContributorUID       int64  `bson:"contributorUid"`
	RawObjectKey         string `bson:"rawObjectKey"`
	VTTObjectKey         string `bson:"vttObjectKey"`
	CueCount             int    `bson:"cueCount"`
	CreatedAt            int64  `bson:"createdAt"`
	UpdatedAt            int64  `bson:"updatedAt"`
}

type submissionDoc struct {
	SubmissionID         string `bson:"submissionId"`
	VideoUUID            string `bson:"videoUuid"`
	PartID               string `bson:"partId"`
	Language             string `bson:"language"`
	Label                string `bson:"label"`
	Format               string `bson:"format"`
	ContributorAccountID string `bson:"contributorAccountId"`
	ContributorUID       int64  `bson:"contributorUid"`
	RawObjectKey         string `bson:"rawObjectKey"`
	VTTObjectKey         string `bson:"vttObjectKey"`
	CueCount             int    `bson:"cueCount"`
	Note                 string `bson:"note,omitempty"`
	Status               string `bson:"status"`
	ReviewNote           string `bson:"reviewNote,omitempty"`
	ReviewerAccountID    string `bson:"reviewerAccountId,omitempty"`
	CreatedAt            int64  `bson:"createdAt"`
	ReviewedAt           *int64 `bson:"reviewedAt,omitempty"`
}

func toSubtitleAPI(d subtitleDoc) api.Subtitle {
	return api.Subtitle{
		SubtitleID:           d.SubtitleID,
		VideoUUID:            d.VideoUUID,
		PartID:               d.PartID,
		Language:             d.Language,
		Label:                d.Label,
		Format:               d.Format,
		Source:               d.Source,
		ContributorAccountID: d.ContributorAccountID,
		ContributorUID:       d.ContributorUID,
		RawObjectKey:         d.RawObjectKey,
		VTTObjectKey:         d.VTTObjectKey,
		CueCount:             d.CueCount,
		CreatedAt:            d.CreatedAt,
		UpdatedAt:            d.UpdatedAt,
	}
}

func toSubmissionAPI(d submissionDoc) api.Submission {
	return api.Submission{
		SubmissionID:         d.SubmissionID,
		VideoUUID:            d.VideoUUID,
		PartID:               d.PartID,
		Language:             d.Language,
		Label:                d.Label,
		Format:               d.Format,
		ContributorAccountID: d.ContributorAccountID,
		ContributorUID:       d.ContributorUID,
		RawObjectKey:         d.RawObjectKey,
		VTTObjectKey:         d.VTTObjectKey,
		CueCount:             d.CueCount,
		Note:                 d.Note,
		Status:               d.Status,
		ReviewNote:           d.ReviewNote,
		ReviewerAccountID:    d.ReviewerAccountID,
		CreatedAt:            d.CreatedAt,
		ReviewedAt:           d.ReviewedAt,
	}
}

func (s *Store) attachSubtitleAssets(ctx context.Context, owner, entity, rawKey, vttKey string) error {
	if s.references == nil {
		return nil
	}
	if rawKey != "" {
		if err := s.references.Attach(ctx, owner, "subtitle-file", entity, "raw", rawKey); err != nil {
			return err
		}
	}
	if vttKey != "" && vttKey != rawKey {
		if err := s.references.Attach(ctx, owner, "subtitle-file", entity, "vtt", vttKey); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) detachSubtitleAssets(ctx context.Context, owner, entity, rawKey, vttKey string) error {
	if s.references == nil {
		return nil
	}
	if rawKey != "" {
		if err := s.references.Detach(ctx, owner, "subtitle-file", entity, "raw"); err != nil {
			return err
		}
	}
	if vttKey != "" && vttKey != rawKey {
		if err := s.references.Detach(ctx, owner, "subtitle-file", entity, "vtt"); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) CreateSubtitle(ctx context.Context, sub api.Subtitle) error {
	db, err := s.db()
	if err != nil {
		return err
	}
	doc := subtitleDoc{
		SubtitleID:           sub.SubtitleID,
		VideoUUID:            sub.VideoUUID,
		PartID:               sub.PartID,
		Language:             sub.Language,
		Label:                sub.Label,
		Format:               sub.Format,
		Source:               sub.Source,
		ContributorAccountID: sub.ContributorAccountID,
		ContributorUID:       sub.ContributorUID,
		RawObjectKey:         sub.RawObjectKey,
		VTTObjectKey:         sub.VTTObjectKey,
		CueCount:             sub.CueCount,
		CreatedAt:            sub.CreatedAt,
		UpdatedAt:            sub.UpdatedAt,
	}
	return s.withinTx(ctx, func(txCtx context.Context) error {
		if _, err := db.Collection(collectionSubtitles).InsertOne(txCtx, doc); err != nil {
			return err
		}
		return s.attachSubtitleAssets(txCtx, sub.ContributorAccountID, "subtitle/"+sub.SubtitleID, sub.RawObjectKey, sub.VTTObjectKey)
	})
}

func (s *Store) ListSubtitles(ctx context.Context, videoUUID, partID string) ([]api.Subtitle, error) {
	db, err := s.db()
	if err != nil {
		return nil, err
	}
	cur, err := db.Collection(collectionSubtitles).Find(
		ctx,
		bson.M{"videoUuid": videoUUID, "partId": partID},
		options.Find().SetSort(bson.D{{Key: "language", Value: 1}, {Key: "createdAt", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = cur.Close(ctx) // Cursor already drained or failed; close error does not alter decoded tracks.
	}()
	var docs []subtitleDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.Subtitle, 0, len(docs))
	for _, d := range docs {
		out = append(out, toSubtitleAPI(d))
	}
	return out, nil
}

func (s *Store) FindSubtitle(ctx context.Context, videoUUID, subtitleID string) (api.Subtitle, bool, error) {
	db, err := s.db()
	if err != nil {
		return api.Subtitle{}, false, err
	}
	var doc subtitleDoc
	err = db.Collection(collectionSubtitles).FindOne(ctx, bson.M{"videoUuid": videoUUID, "subtitleId": subtitleID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Subtitle{}, false, nil
	}
	if err != nil {
		return api.Subtitle{}, false, err
	}
	return toSubtitleAPI(doc), true, nil
}

func (s *Store) DeleteSubtitle(ctx context.Context, videoUUID, subtitleID string) (api.Subtitle, bool, error) {
	db, err := s.db()
	if err != nil {
		return api.Subtitle{}, false, err
	}
	var deleted subtitleDoc
	found := false
	err = s.withinTx(ctx, func(txCtx context.Context) error {
		findErr := db.Collection(collectionSubtitles).FindOneAndDelete(txCtx, bson.M{
			"videoUuid":  videoUUID,
			"subtitleId": subtitleID,
		}).Decode(&deleted)
		if errors.Is(findErr, mongo.ErrNoDocuments) {
			found = false
			return nil
		}
		if findErr != nil {
			return findErr
		}
		found = true
		return s.detachSubtitleAssets(txCtx, deleted.ContributorAccountID, "subtitle/"+deleted.SubtitleID, deleted.RawObjectKey, deleted.VTTObjectKey)
	})
	if err != nil {
		return api.Subtitle{}, false, err
	}
	if !found {
		return api.Subtitle{}, false, nil
	}
	return toSubtitleAPI(deleted), true, nil
}

func (s *Store) CreateSubmission(ctx context.Context, sub api.Submission) error {
	db, err := s.db()
	if err != nil {
		return err
	}
	doc := submissionDoc{
		SubmissionID:         sub.SubmissionID,
		VideoUUID:            sub.VideoUUID,
		PartID:               sub.PartID,
		Language:             sub.Language,
		Label:                sub.Label,
		Format:               sub.Format,
		ContributorAccountID: sub.ContributorAccountID,
		ContributorUID:       sub.ContributorUID,
		RawObjectKey:         sub.RawObjectKey,
		VTTObjectKey:         sub.VTTObjectKey,
		CueCount:             sub.CueCount,
		Note:                 sub.Note,
		Status:               sub.Status,
		ReviewNote:           sub.ReviewNote,
		ReviewerAccountID:    sub.ReviewerAccountID,
		CreatedAt:            sub.CreatedAt,
		ReviewedAt:           sub.ReviewedAt,
	}
	_, err = db.Collection(collectionSubmissions).InsertOne(ctx, doc)
	return err
}

func (s *Store) ListSubmissions(ctx context.Context, videoUUID, status string, page, pageSize int) ([]api.Submission, int64, error) {
	db, err := s.db()
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{"videoUuid": videoUUID}
	if status != "" && status != "all" {
		filter["status"] = status
	}
	col := db.Collection(collectionSubmissions)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Submission{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "submissionId", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = cur.Close(ctx) // Cursor drained or errored; close failure cannot affect decoded submissions.
	}()
	var docs []submissionDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Submission, 0, len(docs))
	for _, d := range docs {
		out = append(out, toSubmissionAPI(d))
	}
	return out, total, nil
}

// ApproveSubmission atomically transitions a pending submission to approved and promotes it to video-subtitles.
func (s *Store) ApproveSubmission(ctx context.Context, in api.ApproveInput) (api.Submission, api.Subtitle, error) {
	db, err := s.db()
	if err != nil {
		return api.Submission{}, api.Subtitle{}, err
	}
	var updatedSubm submissionDoc
	var promoted subtitleDoc
	err = s.withinTx(ctx, func(txCtx context.Context) error {
		submCol := db.Collection(collectionSubmissions)
		findErr := submCol.FindOneAndUpdate(
			txCtx,
			bson.M{"submissionId": in.SubmissionID, "videoUuid": in.VideoUUID, "status": api.SubmissionPending},
			bson.M{"$set": bson.M{
				"status":            api.SubmissionApproved,
				"reviewNote":        in.ReviewNote,
				"reviewerAccountId": in.ReviewerAccountID,
				"reviewedAt":        in.Now,
			}},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updatedSubm)
		if errors.Is(findErr, mongo.ErrNoDocuments) {
			var existing submissionDoc
			checkErr := submCol.FindOne(txCtx, bson.M{"submissionId": in.SubmissionID, "videoUuid": in.VideoUUID}).Decode(&existing)
			if errors.Is(checkErr, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			if checkErr != nil {
				return checkErr
			}
			return api.ErrSubmissionNotPending
		}
		if findErr != nil {
			return findErr
		}

		promoted = subtitleDoc{
			SubtitleID:           in.NewSubtitleID,
			VideoUUID:            updatedSubm.VideoUUID,
			PartID:               updatedSubm.PartID,
			Language:             updatedSubm.Language,
			Label:                updatedSubm.Label,
			Format:               updatedSubm.Format,
			Source:               api.SourceCrowd,
			ContributorAccountID: updatedSubm.ContributorAccountID,
			ContributorUID:       updatedSubm.ContributorUID,
			RawObjectKey:         updatedSubm.RawObjectKey,
			VTTObjectKey:         updatedSubm.VTTObjectKey,
			CueCount:             updatedSubm.CueCount,
			CreatedAt:            in.Now,
			UpdatedAt:            in.Now,
		}
		if _, insErr := db.Collection(collectionSubtitles).InsertOne(txCtx, promoted); insErr != nil {
			return insErr
		}
		return s.attachSubtitleAssets(txCtx, promoted.ContributorAccountID, "subtitle/"+promoted.SubtitleID, promoted.RawObjectKey, promoted.VTTObjectKey)
	})
	if err != nil {
		return api.Submission{}, api.Subtitle{}, err
	}
	return toSubmissionAPI(updatedSubm), toSubtitleAPI(promoted), nil
}

func (s *Store) RejectSubmission(ctx context.Context, in api.RejectInput) (api.Submission, error) {
	db, err := s.db()
	if err != nil {
		return api.Submission{}, err
	}
	submCol := db.Collection(collectionSubmissions)
	var updated submissionDoc
	err = submCol.FindOneAndUpdate(
		ctx,
		bson.M{"submissionId": in.SubmissionID, "videoUuid": in.VideoUUID, "status": api.SubmissionPending},
		bson.M{"$set": bson.M{
			"status":            api.SubmissionRejected,
			"reviewNote":        in.ReviewNote,
			"reviewerAccountId": in.ReviewerAccountID,
			"reviewedAt":        in.Now,
		}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		var existing submissionDoc
		checkErr := submCol.FindOne(ctx, bson.M{"submissionId": in.SubmissionID, "videoUuid": in.VideoUUID}).Decode(&existing)
		if errors.Is(checkErr, mongo.ErrNoDocuments) {
			return api.Submission{}, api.ErrNotFound
		}
		if checkErr != nil {
			return api.Submission{}, checkErr
		}
		return api.Submission{}, api.ErrSubmissionNotPending
	}
	if err != nil {
		return api.Submission{}, err
	}
	return toSubmissionAPI(updated), nil
}
