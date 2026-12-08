package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/api"
)

// AssetReferences matches assets.references@1 without cross-leaf Go imports.
type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}

type Store struct {
	store      datastore.Store
	references AssetReferences
}

func New(st datastore.Store, refs AssetReferences) *Store {
	return &Store{store: st, references: refs}
}

func (s *Store) requireStore() (datastore.Store, error) {
	if s == nil || s.store == nil {
		return nil, api.ErrStoreUnavailable
	}
	return s.store, nil
}

type subtitleDoc struct {
	SubtitleID           string `store:"subtitleId"`
	VideoUUID            string `store:"videoUuid"`
	PartID               string `store:"partId"`
	Language             string `store:"language"`
	Label                string `store:"label"`
	Format               string `store:"format"`
	Source               string `store:"source"`
	ContributorAccountID string `store:"contributorAccountId"`
	ContributorUID       int64  `store:"contributorUid"`
	RawObjectKey         string `store:"rawObjectKey"`
	VTTObjectKey         string `store:"vttObjectKey"`
	CueCount             int    `store:"cueCount"`
	CreatedAt            int64  `store:"createdAt"`
	UpdatedAt            int64  `store:"updatedAt"`
}

type submissionDoc struct {
	SubmissionID         string `store:"submissionId"`
	VideoUUID            string `store:"videoUuid"`
	PartID               string `store:"partId"`
	Language             string `store:"language"`
	Label                string `store:"label"`
	Format               string `store:"format"`
	ContributorAccountID string `store:"contributorAccountId"`
	ContributorUID       int64  `store:"contributorUid"`
	RawObjectKey         string `store:"rawObjectKey"`
	VTTObjectKey         string `store:"vttObjectKey"`
	CueCount             int    `store:"cueCount"`
	Note                 string `store:"note,omitempty"`
	Status               string `store:"status"`
	ReviewNote           string `store:"reviewNote,omitempty"`
	ReviewerAccountID    string `store:"reviewerAccountId,omitempty"`
	CreatedAt            int64  `store:"createdAt"`
	ReviewedAt           *int64 `store:"reviewedAt,omitempty"`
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
	st, err := s.requireStore()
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
	return st.WithinTx(ctx, func(txCtx context.Context) error {
		if err := st.Collection(collectionSubtitles).InsertOne(txCtx, doc); err != nil {
			return err
		}
		return s.attachSubtitleAssets(txCtx, sub.ContributorAccountID, "subtitle/"+sub.SubtitleID, sub.RawObjectKey, sub.VTTObjectKey)
	})
}

func (s *Store) ListSubtitles(ctx context.Context, videoUUID, partID string) ([]api.Subtitle, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	var docs []subtitleDoc
	if err := st.Collection(collectionSubtitles).Find(
		ctx,
		datastore.And(
			datastore.Eq("videoUuid", videoUUID),
			datastore.Eq("partId", partID),
		),
		datastore.FindOptions{
			Sort: []datastore.SortField{datastore.Asc("language"), datastore.Asc("createdAt")},
		},
		&docs,
	); err != nil {
		return nil, err
	}
	out := make([]api.Subtitle, 0, len(docs))
	for _, d := range docs {
		out = append(out, toSubtitleAPI(d))
	}
	return out, nil
}

func (s *Store) FindSubtitle(ctx context.Context, videoUUID, subtitleID string) (api.Subtitle, bool, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Subtitle{}, false, err
	}
	var doc subtitleDoc
	err = st.Collection(collectionSubtitles).FindOne(
		ctx,
		datastore.And(
			datastore.Eq("videoUuid", videoUUID),
			datastore.Eq("subtitleId", subtitleID),
		),
		datastore.FindOneOptions{},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Subtitle{}, false, nil
	}
	if err != nil {
		return api.Subtitle{}, false, err
	}
	return toSubtitleAPI(doc), true, nil
}

func (s *Store) DeleteSubtitle(ctx context.Context, videoUUID, subtitleID string) (api.Subtitle, bool, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Subtitle{}, false, err
	}
	var deleted subtitleDoc
	found := false
	err = st.WithinTx(ctx, func(txCtx context.Context) error {
		findErr := st.Collection(collectionSubtitles).FindOneAndDelete(
			txCtx,
			datastore.And(
				datastore.Eq("videoUuid", videoUUID),
				datastore.Eq("subtitleId", subtitleID),
			),
			datastore.FindOneOptions{},
			&deleted,
		)
		if errors.Is(findErr, datastore.ErrNotFound) {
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
	st, err := s.requireStore()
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
	return st.Collection(collectionSubmissions).InsertOne(ctx, doc)
}

func (s *Store) ListSubmissions(ctx context.Context, videoUUID, status string, page, pageSize int) ([]api.Submission, int64, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	filter := datastore.Eq("videoUuid", videoUUID)
	if status != "" && status != "all" {
		filter = datastore.And(filter, datastore.Eq("status", status))
	}
	col := st.Collection(collectionSubmissions)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Submission{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	var docs []submissionDoc
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("submissionId")},
			Skip:  skip,
			Limit: int64(pageSize),
		},
		&docs,
	); err != nil {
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
	st, err := s.requireStore()
	if err != nil {
		return api.Submission{}, api.Subtitle{}, err
	}
	var updatedSubm submissionDoc
	var promoted subtitleDoc
	err = st.WithinTx(ctx, func(txCtx context.Context) error {
		submCol := st.Collection(collectionSubmissions)
		findErr := submCol.FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("submissionId", in.SubmissionID),
				datastore.Eq("videoUuid", in.VideoUUID),
				datastore.Eq("status", api.SubmissionPending),
			),
			datastore.NewMutation().
				Set("status", api.SubmissionApproved).
				Set("reviewNote", in.ReviewNote).
				Set("reviewerAccountId", in.ReviewerAccountID).
				Set("reviewedAt", in.Now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updatedSubm,
		)
		if errors.Is(findErr, datastore.ErrNotFound) {
			var existing submissionDoc
			checkErr := submCol.FindOne(
				txCtx,
				datastore.And(
					datastore.Eq("submissionId", in.SubmissionID),
					datastore.Eq("videoUuid", in.VideoUUID),
				),
				datastore.FindOneOptions{},
				&existing,
			)
			if errors.Is(checkErr, datastore.ErrNotFound) {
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
		if insErr := st.Collection(collectionSubtitles).InsertOne(txCtx, promoted); insErr != nil {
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
	st, err := s.requireStore()
	if err != nil {
		return api.Submission{}, err
	}
	submCol := st.Collection(collectionSubmissions)
	var updated submissionDoc
	err = submCol.FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("submissionId", in.SubmissionID),
			datastore.Eq("videoUuid", in.VideoUUID),
			datastore.Eq("status", api.SubmissionPending),
		),
		datastore.NewMutation().
			Set("status", api.SubmissionRejected).
			Set("reviewNote", in.ReviewNote).
			Set("reviewerAccountId", in.ReviewerAccountID).
			Set("reviewedAt", in.Now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		var existing submissionDoc
		checkErr := submCol.FindOne(
			ctx,
			datastore.And(
				datastore.Eq("submissionId", in.SubmissionID),
				datastore.Eq("videoUuid", in.VideoUUID),
			),
			datastore.FindOneOptions{},
			&existing,
		)
		if errors.Is(checkErr, datastore.ErrNotFound) {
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
