package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
)

func (s *StudioStore) CreateSourceReplacement(ctx context.Context, in api.CreateSourceReplacementInput) (api.SourceReplacement, error) {
	if strings.TrimSpace(in.VideoUUID) == "" || strings.TrimSpace(in.AuthorAccountID) == "" || len(in.Parts) == 0 {
		return api.SourceReplacement{}, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return api.SourceReplacement{}, err
	}
	now := s.nowMillis(in.Now)
	repID, err := s.newID(now)
	if err != nil {
		return api.SourceReplacement{}, err
	}
	parts := make([]partSourceDoc, 0, len(in.Parts))
	for i, p := range in.Parts {
		link := strings.TrimSpace(p.Link)
		if link == "" || p.Duration < 0 {
			return api.SourceReplacement{}, api.ErrInvalidInput
		}
		pid := p.PartID
		if pid <= 0 {
			pid = i + 1
		}
		parts = append(parts, partSourceDoc{
			PartID:   pid,
			Title:    strings.TrimSpace(p.Title),
			Link:     link,
			Duration: p.Duration,
		})
	}
	doc := sourceReplacementDoc{
		ReplacementID:   repID,
		VideoUUID:       strings.ToLower(strings.TrimSpace(in.VideoUUID)),
		VideoID:         in.VideoID,
		ShortCode:       strings.TrimSpace(in.ShortCode),
		AuthorAccountID: strings.TrimSpace(in.AuthorAccountID),
		AuthorUID:       in.AuthorUID,
		Parts:           parts,
		ChangeSummary:   strings.TrimSpace(in.ChangeSummary),
		Status:          api.ReplacementStatusPending,
		CreatedAt:       now,
	}
	if err := ds.Collection(colSourceReplacements).InsertOne(ctx, doc); err != nil {
		return api.SourceReplacement{}, err
	}
	return toAPISourceReplacement(doc), nil
}

func (s *StudioStore) ListVideoSourceReplacements(ctx context.Context, videoUUID, authorAccountID string, page, pageSize int) ([]api.SourceReplacement, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := datastore.And(
		datastore.Eq("videoUuid", strings.ToLower(strings.TrimSpace(videoUUID))),
		datastore.Eq("authorAccountId", strings.TrimSpace(authorAccountID)),
	)
	col := ds.Collection(colSourceReplacements)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.SourceReplacement{}, 0, nil
	}
	var docs []sourceReplacementDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("replacementId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.SourceReplacement, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPISourceReplacement(d))
	}
	return out, total, nil
}

func (s *StudioStore) ListAdminSourceReplacements(ctx context.Context, status string, page, pageSize int) ([]api.SourceReplacement, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := datastore.All()
	if st := strings.TrimSpace(status); st != "" && st != "all" {
		filter = datastore.Eq("status", st)
	}
	col := ds.Collection(colSourceReplacements)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.SourceReplacement{}, 0, nil
	}
	var docs []sourceReplacementDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Asc("createdAt"), datastore.Asc("replacementId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.SourceReplacement, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPISourceReplacement(d))
	}
	return out, total, nil
}

func (s *StudioStore) GetSourceReplacement(ctx context.Context, replacementID string) (api.SourceReplacement, error) {
	ds, err := s.store()
	if err != nil {
		return api.SourceReplacement{}, err
	}
	var doc sourceReplacementDoc
	err = ds.Collection(colSourceReplacements).FindOne(ctx, datastore.Eq("replacementId", strings.TrimSpace(replacementID)), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.SourceReplacement{}, api.ErrNotFound
	}
	if err != nil {
		return api.SourceReplacement{}, err
	}
	return toAPISourceReplacement(doc), nil
}

func (s *StudioStore) MarkSourceReplacementApproved(ctx context.Context, replacementID, reviewerID, reviewNote string, videoID, now int64) (api.SourceReplacement, error) {
	ds, err := s.store()
	if err != nil {
		return api.SourceReplacement{}, err
	}
	now = s.nowMillis(now)
	mut := datastore.NewMutation().
		Set("status", api.ReplacementStatusApproved).
		Set("reviewerId", strings.TrimSpace(reviewerID)).
		Set("reviewNote", strings.TrimSpace(reviewNote)).
		Set("reviewedAt", now)
	if videoID > 0 {
		mut = mut.Set("videoId", videoID)
	}
	var updated sourceReplacementDoc
	err = ds.Collection(colSourceReplacements).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("replacementId", strings.TrimSpace(replacementID)),
			datastore.Eq("status", api.ReplacementStatusPending),
		),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		if _, gErr := s.GetSourceReplacement(ctx, replacementID); errors.Is(gErr, api.ErrNotFound) {
			return api.SourceReplacement{}, api.ErrNotFound
		}
		return api.SourceReplacement{}, api.ErrInvalidState
	}
	if err != nil {
		return api.SourceReplacement{}, err
	}
	return toAPISourceReplacement(updated), nil
}

func (s *StudioStore) MarkSourceReplacementRejected(ctx context.Context, replacementID, reviewerID, reviewNote string, now int64) (api.SourceReplacement, error) {
	ds, err := s.store()
	if err != nil {
		return api.SourceReplacement{}, err
	}
	now = s.nowMillis(now)
	var updated sourceReplacementDoc
	err = ds.Collection(colSourceReplacements).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("replacementId", strings.TrimSpace(replacementID)),
			datastore.Eq("status", api.ReplacementStatusPending),
		),
		datastore.NewMutation().
			Set("status", api.ReplacementStatusRejected).
			Set("reviewerId", strings.TrimSpace(reviewerID)).
			Set("reviewNote", strings.TrimSpace(reviewNote)).
			Set("reviewedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		if _, gErr := s.GetSourceReplacement(ctx, replacementID); errors.Is(gErr, api.ErrNotFound) {
			return api.SourceReplacement{}, api.ErrNotFound
		}
		return api.SourceReplacement{}, api.ErrInvalidState
	}
	if err != nil {
		return api.SourceReplacement{}, err
	}
	return toAPISourceReplacement(updated), nil
}

func (s *StudioStore) CreateCoverExperiment(ctx context.Context, in api.CreateCoverExperimentInput) (api.CoverExperiment, error) {
	kind, ok := api.NormalizeDraftKind(in.WorkKind)
	if !ok || strings.TrimSpace(in.AuthorAccountID) == "" || strings.TrimSpace(in.WorkRef) == "" {
		return api.CoverExperiment{}, api.ErrInvalidInput
	}
	covA := strings.TrimSpace(in.VariantACoverKey)
	covB := strings.TrimSpace(in.VariantBCoverKey)
	if covA == "" || covB == "" || covA == covB {
		return api.CoverExperiment{}, api.ErrInvalidInput
	}
	targetSample := in.TargetSampleSize
	if targetSample < 10 {
		targetSample = 1000
	}
	ds, err := s.store()
	if err != nil {
		return api.CoverExperiment{}, err
	}
	now := s.nowMillis(in.Now)
	expID, err := s.newID(now)
	if err != nil {
		return api.CoverExperiment{}, err
	}
	doc := coverExperimentDoc{
		ExperimentID:     expID,
		AuthorAccountID:  strings.TrimSpace(in.AuthorAccountID),
		AuthorUID:        in.AuthorUID,
		WorkKind:         kind,
		WorkRef:          strings.TrimSpace(in.WorkRef),
		VariantACoverKey: covA,
		VariantBCoverKey: covB,
		TargetSampleSize: targetSample,
		Status:           api.ExperimentStatusRunning,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := ds.Collection(colCoverExperiments).InsertOne(ctx, doc); err != nil {
		return api.CoverExperiment{}, err
	}
	return toAPICoverExperiment(doc), nil
}

func (s *StudioStore) ListCoverExperiments(ctx context.Context, authorAccountID, workKind, workRef string) ([]api.CoverExperiment, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	var docs []coverExperimentDoc
	if err := ds.Collection(colCoverExperiments).Find(ctx, datastore.And(
		datastore.Eq("authorAccountId", strings.TrimSpace(authorAccountID)),
		datastore.Eq("workKind", strings.ToLower(strings.TrimSpace(workKind))),
		datastore.Eq("workRef", strings.TrimSpace(workRef)),
		datastore.Ne("status", api.ExperimentStatusDeleted),
	), datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Desc("createdAt")},
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.CoverExperiment, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICoverExperiment(d))
	}
	return out, nil
}

func (s *StudioStore) DeleteCoverExperiments(ctx context.Context, authorAccountID, workKind, workRef string, now int64) (int, error) {
	ds, err := s.store()
	if err != nil {
		return 0, err
	}
	res, err := ds.Collection(colCoverExperiments).UpdateMany(
		ctx,
		datastore.And(
			datastore.Eq("authorAccountId", strings.TrimSpace(authorAccountID)),
			datastore.Eq("workKind", strings.ToLower(strings.TrimSpace(workKind))),
			datastore.Eq("workRef", strings.TrimSpace(workRef)),
			datastore.Ne("status", api.ExperimentStatusDeleted),
		),
		datastore.NewMutation().Set("status", api.ExperimentStatusDeleted).Set("updatedAt", s.nowMillis(now)),
	)
	if err != nil {
		return 0, err
	}
	return int(res.Modified), nil
}

func (s *StudioStore) GetCoverExperiment(ctx context.Context, experimentID string) (api.CoverExperiment, error) {
	ds, err := s.store()
	if err != nil {
		return api.CoverExperiment{}, err
	}
	var doc coverExperimentDoc
	err = ds.Collection(colCoverExperiments).FindOne(ctx, datastore.Eq("experimentId", strings.TrimSpace(experimentID)), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.CoverExperiment{}, api.ErrNotFound
	}
	if err != nil {
		return api.CoverExperiment{}, err
	}
	return toAPICoverExperiment(doc), nil
}

func (s *StudioStore) RecordCoverExposure(ctx context.Context, experimentID, variant string, now int64) (api.CoverExperiment, error) {
	incField := "exposuresA"
	switch variant {
	case api.VariantA:
		incField = "exposuresA"
	case api.VariantB:
		incField = "exposuresB"
	default:
		return api.CoverExperiment{}, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return api.CoverExperiment{}, err
	}
	var updated coverExperimentDoc
	err = ds.Collection(colCoverExperiments).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("experimentId", strings.TrimSpace(experimentID)),
			datastore.Eq("status", api.ExperimentStatusRunning),
		),
		datastore.NewMutation().Inc(incField, int64(1)).Set("updatedAt", s.nowMillis(now)),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		if _, gErr := s.GetCoverExperiment(ctx, experimentID); errors.Is(gErr, api.ErrNotFound) {
			return api.CoverExperiment{}, api.ErrNotFound
		}
		return api.CoverExperiment{}, api.ErrInvalidState
	}
	if err != nil {
		return api.CoverExperiment{}, err
	}
	return toAPICoverExperiment(updated), nil
}

func (s *StudioStore) RecordCoverClick(ctx context.Context, experimentID, variant string, now int64) (api.CoverExperiment, error) {
	incField := "clicksA"
	switch variant {
	case api.VariantA:
		incField = "clicksA"
	case api.VariantB:
		incField = "clicksB"
	default:
		return api.CoverExperiment{}, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return api.CoverExperiment{}, err
	}
	var updated coverExperimentDoc
	err = ds.Collection(colCoverExperiments).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("experimentId", strings.TrimSpace(experimentID)),
			datastore.Eq("status", api.ExperimentStatusRunning),
		),
		datastore.NewMutation().Inc(incField, int64(1)).Set("updatedAt", s.nowMillis(now)),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		if _, gErr := s.GetCoverExperiment(ctx, experimentID); errors.Is(gErr, api.ErrNotFound) {
			return api.CoverExperiment{}, api.ErrNotFound
		}
		return api.CoverExperiment{}, api.ErrInvalidState
	}
	if err != nil {
		return api.CoverExperiment{}, err
	}
	return toAPICoverExperiment(updated), nil
}

func (s *StudioStore) ConcludeCoverExperiment(ctx context.Context, experimentID, authorAccountID, winner string, ctrA, ctrB, zScore, confidence float64, now int64) (api.CoverExperiment, error) {
	ds, err := s.store()
	if err != nil {
		return api.CoverExperiment{}, err
	}
	now = s.nowMillis(now)
	col := ds.Collection(colCoverExperiments)
	var cur coverExperimentDoc
	if err := col.FindOne(ctx, datastore.Eq("experimentId", strings.TrimSpace(experimentID)), datastore.FindOneOptions{}, &cur); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.CoverExperiment{}, api.ErrNotFound
		}
		return api.CoverExperiment{}, err
	}
	if cur.AuthorAccountID != strings.TrimSpace(authorAccountID) {
		return api.CoverExperiment{}, api.ErrForbidden
	}
	if cur.Status != api.ExperimentStatusRunning {
		return api.CoverExperiment{}, api.ErrInvalidState
	}
	var updated coverExperimentDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("experimentId", cur.ExperimentID),
			datastore.Eq("authorAccountId", cur.AuthorAccountID),
			datastore.Eq("status", api.ExperimentStatusRunning),
		),
		datastore.NewMutation().
			Set("status", api.ExperimentStatusConcluded).
			Set("winnerVariant", winner).
			Set("ctrA", ctrA).
			Set("ctrB", ctrB).
			Set("zScore", zScore).
			Set("confidence", confidence).
			Set("concludedAt", now).
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.CoverExperiment{}, api.ErrInvalidState
	}
	if err != nil {
		return api.CoverExperiment{}, err
	}
	return toAPICoverExperiment(updated), nil
}

func (s *StudioStore) GetWatermarkTemplate(ctx context.Context, authorAccountID string) (api.WatermarkTemplate, error) {
	authorAccountID = strings.TrimSpace(authorAccountID)
	ds, err := s.store()
	if err != nil {
		return api.WatermarkTemplate{}, err
	}
	var doc watermarkTemplateDoc
	err = ds.Collection(colWatermarkTemplates).FindOne(ctx, datastore.Eq("authorAccountId", authorAccountID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.WatermarkTemplate{
			AuthorAccountID: authorAccountID,
			Enabled:         false,
			Position:        api.WatermarkPosBottomRight,
			Opacity:         0.6,
			Scale:           1.0,
		}, nil
	}
	if err != nil {
		return api.WatermarkTemplate{}, err
	}
	return toAPIWatermarkTemplate(doc), nil
}

func (s *StudioStore) UpsertWatermarkTemplate(ctx context.Context, tpl api.WatermarkTemplate) (api.WatermarkTemplate, error) {
	authorID := strings.TrimSpace(tpl.AuthorAccountID)
	pos, ok := api.NormalizeWatermarkPosition(tpl.Position)
	if authorID == "" || !ok || tpl.Opacity < 0.1 || tpl.Opacity > 1.0 || tpl.Scale < 0.1 || tpl.Scale > 2.0 {
		return api.WatermarkTemplate{}, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return api.WatermarkTemplate{}, err
	}
	now := s.nowMillis(tpl.UpdatedAt)
	doc := watermarkTemplateDoc{
		AuthorAccountID: authorID,
		Enabled:         tpl.Enabled,
		Position:        pos,
		Text:            strings.TrimSpace(tpl.Text),
		ImageAssetKey:   strings.TrimSpace(tpl.ImageAssetKey),
		Opacity:         tpl.Opacity,
		Scale:           tpl.Scale,
		UpdatedAt:       now,
	}
	_, err = ds.Collection(colWatermarkTemplates).UpdateOne(
		ctx,
		datastore.Eq("authorAccountId", authorID),
		datastore.NewMutation().
			Set("authorAccountId", doc.AuthorAccountID).
			Set("enabled", doc.Enabled).
			Set("position", doc.Position).
			Set("text", doc.Text).
			Set("imageAssetKey", doc.ImageAssetKey).
			Set("opacity", doc.Opacity).
			Set("scale", doc.Scale).
			Set("updatedAt", doc.UpdatedAt),
		true,
	)
	if err != nil {
		return api.WatermarkTemplate{}, err
	}
	return toAPIWatermarkTemplate(doc), nil
}
