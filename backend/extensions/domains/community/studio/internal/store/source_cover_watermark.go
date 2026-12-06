package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (s *StudioStore) CreateSourceReplacement(ctx context.Context, in api.CreateSourceReplacementInput) (api.SourceReplacement, error) {
	if strings.TrimSpace(in.VideoUUID) == "" || strings.TrimSpace(in.AuthorAccountID) == "" || len(in.Parts) == 0 {
		return api.SourceReplacement{}, api.ErrInvalidInput
	}
	db, err := s.database()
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
	if _, err := s.primaryCol(db, colSourceReplacements).InsertOne(ctx, doc); err != nil {
		return api.SourceReplacement{}, err
	}
	return toAPISourceReplacement(doc), nil
}

func (s *StudioStore) ListVideoSourceReplacements(ctx context.Context, videoUUID, authorAccountID string, page, pageSize int) ([]api.SourceReplacement, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := bson.M{
		"videoUuid":       strings.ToLower(strings.TrimSpace(videoUUID)),
		"authorAccountId": strings.TrimSpace(authorAccountID),
	}
	col := s.primaryCol(db, colSourceReplacements)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.SourceReplacement{}, 0, nil
	}
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "replacementId", Value: -1}}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close failure after reading replacements does not invalidate decoded items.
		_ = cur.Close(ctx)
	}()
	var docs []sourceReplacementDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.SourceReplacement, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPISourceReplacement(d))
	}
	return out, total, nil
}

func (s *StudioStore) ListAdminSourceReplacements(ctx context.Context, status string, page, pageSize int) ([]api.SourceReplacement, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := bson.M{}
	if st := strings.TrimSpace(status); st != "" && st != "all" {
		filter["status"] = st
	}
	col := s.primaryCol(db, colSourceReplacements)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.SourceReplacement{}, 0, nil
	}
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: 1}, {Key: "replacementId", Value: 1}}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close failure after admin listing does not affect decoded items.
		_ = cur.Close(ctx)
	}()
	var docs []sourceReplacementDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.SourceReplacement, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPISourceReplacement(d))
	}
	return out, total, nil
}

func (s *StudioStore) GetSourceReplacement(ctx context.Context, replacementID string) (api.SourceReplacement, error) {
	db, err := s.database()
	if err != nil {
		return api.SourceReplacement{}, err
	}
	var doc sourceReplacementDoc
	err = s.primaryCol(db, colSourceReplacements).FindOne(ctx, bson.M{"replacementId": strings.TrimSpace(replacementID)}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.SourceReplacement{}, api.ErrNotFound
	}
	if err != nil {
		return api.SourceReplacement{}, err
	}
	return toAPISourceReplacement(doc), nil
}

func (s *StudioStore) MarkSourceReplacementApproved(ctx context.Context, replacementID, reviewerID, reviewNote string, videoID, now int64) (api.SourceReplacement, error) {
	db, err := s.database()
	if err != nil {
		return api.SourceReplacement{}, err
	}
	now = s.nowMillis(now)
	set := bson.M{
		"status":     api.ReplacementStatusApproved,
		"reviewerId": strings.TrimSpace(reviewerID),
		"reviewNote": strings.TrimSpace(reviewNote),
		"reviewedAt": now,
	}
	if videoID > 0 {
		set["videoId"] = videoID
	}
	var updated sourceReplacementDoc
	err = s.primaryCol(db, colSourceReplacements).FindOneAndUpdate(
		ctx,
		bson.M{"replacementId": strings.TrimSpace(replacementID), "status": api.ReplacementStatusPending},
		bson.M{"$set": set},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return api.SourceReplacement{}, err
	}
	now = s.nowMillis(now)
	var updated sourceReplacementDoc
	err = s.primaryCol(db, colSourceReplacements).FindOneAndUpdate(
		ctx,
		bson.M{"replacementId": strings.TrimSpace(replacementID), "status": api.ReplacementStatusPending},
		bson.M{"$set": bson.M{
			"status":     api.ReplacementStatusRejected,
			"reviewerId": strings.TrimSpace(reviewerID),
			"reviewNote": strings.TrimSpace(reviewNote),
			"reviewedAt": now,
		}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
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
	if _, err := s.primaryCol(db, colCoverExperiments).InsertOne(ctx, doc); err != nil {
		return api.CoverExperiment{}, err
	}
	return toAPICoverExperiment(doc), nil
}

func (s *StudioStore) ListCoverExperiments(ctx context.Context, authorAccountID, workKind, workRef string) ([]api.CoverExperiment, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	filter := bson.M{
		"authorAccountId": strings.TrimSpace(authorAccountID),
		"workKind":        strings.ToLower(strings.TrimSpace(workKind)),
		"workRef":         strings.TrimSpace(workRef),
		"status":          bson.M{"$ne": api.ExperimentStatusDeleted},
	}
	cur, err := s.primaryCol(db, colCoverExperiments).Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close failure after reading cover experiments does not affect decoded items.
		_ = cur.Close(ctx)
	}()
	var docs []coverExperimentDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.CoverExperiment, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICoverExperiment(d))
	}
	return out, nil
}

func (s *StudioStore) DeleteCoverExperiments(ctx context.Context, authorAccountID, workKind, workRef string, now int64) (int, error) {
	db, err := s.database()
	if err != nil {
		return 0, err
	}
	res, err := s.primaryCol(db, colCoverExperiments).UpdateMany(
		ctx,
		bson.M{
			"authorAccountId": strings.TrimSpace(authorAccountID),
			"workKind":        strings.ToLower(strings.TrimSpace(workKind)),
			"workRef":         strings.TrimSpace(workRef),
			"status":          bson.M{"$ne": api.ExperimentStatusDeleted},
		},
		bson.M{"$set": bson.M{"status": api.ExperimentStatusDeleted, "updatedAt": s.nowMillis(now)}},
	)
	if err != nil {
		return 0, err
	}
	return int(res.ModifiedCount), nil
}

func (s *StudioStore) GetCoverExperiment(ctx context.Context, experimentID string) (api.CoverExperiment, error) {
	db, err := s.database()
	if err != nil {
		return api.CoverExperiment{}, err
	}
	var doc coverExperimentDoc
	err = s.primaryCol(db, colCoverExperiments).FindOne(ctx, bson.M{"experimentId": strings.TrimSpace(experimentID)}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return api.CoverExperiment{}, err
	}
	var updated coverExperimentDoc
	err = s.primaryCol(db, colCoverExperiments).FindOneAndUpdate(
		ctx,
		bson.M{"experimentId": strings.TrimSpace(experimentID), "status": api.ExperimentStatusRunning},
		bson.M{
			"$inc": bson.M{incField: int64(1)},
			"$set": bson.M{"updatedAt": s.nowMillis(now)},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return api.CoverExperiment{}, err
	}
	var updated coverExperimentDoc
	err = s.primaryCol(db, colCoverExperiments).FindOneAndUpdate(
		ctx,
		bson.M{"experimentId": strings.TrimSpace(experimentID), "status": api.ExperimentStatusRunning},
		bson.M{
			"$inc": bson.M{incField: int64(1)},
			"$set": bson.M{"updatedAt": s.nowMillis(now)},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return api.CoverExperiment{}, err
	}
	now = s.nowMillis(now)
	col := s.primaryCol(db, colCoverExperiments)
	var cur coverExperimentDoc
	if err := col.FindOne(ctx, bson.M{"experimentId": strings.TrimSpace(experimentID)}).Decode(&cur); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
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
		bson.M{"experimentId": cur.ExperimentID, "authorAccountId": cur.AuthorAccountID, "status": api.ExperimentStatusRunning},
		bson.M{"$set": bson.M{
			"status":        api.ExperimentStatusConcluded,
			"winnerVariant": winner,
			"ctrA":          ctrA,
			"ctrB":          ctrB,
			"zScore":        zScore,
			"confidence":    confidence,
			"concludedAt":   now,
			"updatedAt":     now,
		}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.CoverExperiment{}, api.ErrInvalidState
	}
	if err != nil {
		return api.CoverExperiment{}, err
	}
	return toAPICoverExperiment(updated), nil
}

func (s *StudioStore) GetWatermarkTemplate(ctx context.Context, authorAccountID string) (api.WatermarkTemplate, error) {
	authorAccountID = strings.TrimSpace(authorAccountID)
	db, err := s.database()
	if err != nil {
		return api.WatermarkTemplate{}, err
	}
	var doc watermarkTemplateDoc
	err = s.primaryCol(db, colWatermarkTemplates).FindOne(ctx, bson.M{"authorAccountId": authorAccountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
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
	_, err = s.primaryCol(db, colWatermarkTemplates).UpdateOne(
		ctx,
		bson.M{"authorAccountId": authorID},
		bson.M{"$set": doc},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return api.WatermarkTemplate{}, err
	}
	return toAPIWatermarkTemplate(doc), nil
}
