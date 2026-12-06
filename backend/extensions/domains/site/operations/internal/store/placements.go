package store

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type placementDoc struct {
	ID                string `bson:"id"`
	Kind              string `bson:"kind"`
	PartitionID       string `bson:"partitionId"`
	Title             string `bson:"title"`
	Subtitle          string `bson:"subtitle"`
	ImageURL          string `bson:"imageUrl"`
	LinkURL           string `bson:"linkUrl"`
	Priority          int    `bson:"priority"`
	Locale            string `bson:"locale"`
	Enabled           bool   `bson:"enabled"`
	StartAt           int64  `bson:"startAt"`
	EndAt             int64  `bson:"endAt"`
	Dismissible       bool   `bson:"dismissible"`
	FrequencyCapHours int    `bson:"frequencyCapHours"`
	CreatedAt         int64  `bson:"createdAt"`
	UpdatedAt         int64  `bson:"updatedAt"`
	UpdatedBy         string `bson:"updatedBy"`
}

func toPlacementModel(d placementDoc) api.Placement {
	return api.Placement{
		ID:                d.ID,
		Kind:              d.Kind,
		PartitionID:       d.PartitionID,
		Title:             d.Title,
		Subtitle:          d.Subtitle,
		ImageURL:          d.ImageURL,
		LinkURL:           d.LinkURL,
		Priority:          d.Priority,
		Locale:            d.Locale,
		Enabled:           d.Enabled,
		StartAt:           d.StartAt,
		EndAt:             d.EndAt,
		Dismissible:       d.Dismissible,
		FrequencyCapHours: d.FrequencyCapHours,
		CreatedAt:         d.CreatedAt,
		UpdatedAt:         d.UpdatedAt,
		UpdatedBy:         d.UpdatedBy,
	}
}

func validatePlacement(p api.Placement) error {
	if !api.ValidPlacementKind(p.Kind) {
		return api.ErrInvalidInput
	}
	if p.Title == "" || utf8.RuneCountInString(p.Title) > api.MaxTitleRunes {
		return api.ErrInvalidInput
	}
	if utf8.RuneCountInString(p.Subtitle) > api.MaxSubtitleRunes {
		return api.ErrInvalidInput
	}
	if !api.ValidSafeURL(p.ImageURL) || !api.ValidSafeURL(p.LinkURL) {
		return api.ErrInvalidInput
	}
	if len(p.PartitionID) > api.MaxSlugLen || len(p.Locale) > api.MaxLocaleLen {
		return api.ErrInvalidInput
	}
	if p.StartAt < 0 || p.EndAt < 0 {
		return api.ErrInvalidInput
	}
	if p.StartAt > 0 && p.EndAt > 0 && p.EndAt <= p.StartAt {
		return api.ErrInvalidInput
	}
	if p.FrequencyCapHours < 0 || p.FrequencyCapHours > api.MaxFrequencyCapHours {
		return api.ErrInvalidInput
	}
	return nil
}

// ListEnabledPlacements returns all enabled placements sorted by priority DESC, updatedAt DESC.
func (s *OperationsStore) ListEnabledPlacements(ctx context.Context) ([]api.Placement, error) {
	col, err := s.colRead(colPlacements)
	if err != nil {
		return nil, err
	}
	cur, err := col.Find(ctx, bson.M{"enabled": true}, options.Find().SetSort(bson.D{
		{Key: "priority", Value: -1},
		{Key: "updatedAt", Value: -1},
		{Key: "id", Value: 1},
	}))
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = cur.Close(ctx) // Cursor decoding finished; releasing server cursor preserves returned slice.
	}()

	var docs []placementDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.Placement, 0, len(docs))
	for _, d := range docs {
		out = append(out, toPlacementModel(d))
	}
	return out, nil
}

// ListPlacementsAdmin lists placements with optional administrative filters and pagination.
func (s *OperationsStore) ListPlacementsAdmin(ctx context.Context, q api.ListPlacementsQuery) ([]api.Placement, int64, error) {
	col, err := s.colPrimary(colPlacements)
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{}
	if kind := strings.TrimSpace(q.Kind); kind != "" {
		filter["kind"] = kind
	}
	if pid := strings.TrimSpace(q.PartitionID); pid != "" {
		filter["partitionId"] = pid
	}
	if loc := strings.TrimSpace(q.Locale); loc != "" {
		filter["locale"] = loc
	}
	if q.Enabled != nil {
		filter["enabled"] = *q.Enabled
	}

	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePagination(q.Page, q.PageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{
			{Key: "priority", Value: -1},
			{Key: "updatedAt", Value: -1},
			{Key: "id", Value: 1},
		}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = cur.Close(ctx) // Cursor decoding finished; releasing server cursor preserves returned slice.
	}()

	var docs []placementDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Placement, 0, len(docs))
	for _, d := range docs {
		out = append(out, toPlacementModel(d))
	}
	return out, total, nil
}

// CreatePlacement inserts a validated placement configuration.
func (s *OperationsStore) CreatePlacement(ctx context.Context, in api.Placement) (api.Placement, error) {
	now := s.nowMilli(in.UpdatedAt)
	in.Kind = strings.TrimSpace(in.Kind)
	in.PartitionID = strings.TrimSpace(in.PartitionID)
	in.Title = strings.TrimSpace(in.Title)
	in.Subtitle = strings.TrimSpace(in.Subtitle)
	in.ImageURL = strings.TrimSpace(in.ImageURL)
	in.LinkURL = strings.TrimSpace(in.LinkURL)
	in.Locale = strings.TrimSpace(in.Locale)
	in.UpdatedBy = strings.TrimSpace(in.UpdatedBy)
	if err := validatePlacement(in); err != nil {
		return api.Placement{}, err
	}

	id, err := newID(now)
	if err != nil {
		return api.Placement{}, err
	}
	doc := placementDoc{
		ID:                id,
		Kind:              in.Kind,
		PartitionID:       in.PartitionID,
		Title:             in.Title,
		Subtitle:          in.Subtitle,
		ImageURL:          in.ImageURL,
		LinkURL:           in.LinkURL,
		Priority:          in.Priority,
		Locale:            in.Locale,
		Enabled:           in.Enabled,
		StartAt:           in.StartAt,
		EndAt:             in.EndAt,
		Dismissible:       in.Dismissible,
		FrequencyCapHours: in.FrequencyCapHours,
		CreatedAt:         now,
		UpdatedAt:         now,
		UpdatedBy:         in.UpdatedBy,
	}
	col, err := s.colPrimary(colPlacements)
	if err != nil {
		return api.Placement{}, err
	}
	if _, err := col.InsertOne(ctx, doc); err != nil {
		return api.Placement{}, err
	}
	return toPlacementModel(doc), nil
}

// UpdatePlacement patches an existing placement after validating the merged document.
func (s *OperationsStore) UpdatePlacement(ctx context.Context, placementID string, patch api.PlacementPatch) (api.Placement, error) {
	placementID = strings.TrimSpace(placementID)
	if placementID == "" {
		return api.Placement{}, api.ErrPlacementNotFound
	}
	col, err := s.colPrimary(colPlacements)
	if err != nil {
		return api.Placement{}, err
	}
	var existing placementDoc
	if err := col.FindOne(ctx, bson.M{"id": placementID}).Decode(&existing); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.Placement{}, api.ErrPlacementNotFound
		}
		return api.Placement{}, err
	}

	merged := toPlacementModel(existing)
	if patch.Kind != nil {
		merged.Kind = strings.TrimSpace(*patch.Kind)
	}
	if patch.PartitionID != nil {
		merged.PartitionID = strings.TrimSpace(*patch.PartitionID)
	}
	if patch.Title != nil {
		merged.Title = strings.TrimSpace(*patch.Title)
	}
	if patch.Subtitle != nil {
		merged.Subtitle = strings.TrimSpace(*patch.Subtitle)
	}
	if patch.ImageURL != nil {
		merged.ImageURL = strings.TrimSpace(*patch.ImageURL)
	}
	if patch.LinkURL != nil {
		merged.LinkURL = strings.TrimSpace(*patch.LinkURL)
	}
	if patch.Priority != nil {
		merged.Priority = *patch.Priority
	}
	if patch.Locale != nil {
		merged.Locale = strings.TrimSpace(*patch.Locale)
	}
	if patch.Enabled != nil {
		merged.Enabled = *patch.Enabled
	}
	if patch.StartAt != nil {
		merged.StartAt = *patch.StartAt
	}
	if patch.EndAt != nil {
		merged.EndAt = *patch.EndAt
	}
	if patch.Dismissible != nil {
		merged.Dismissible = *patch.Dismissible
	}
	if patch.FrequencyCapHours != nil {
		merged.FrequencyCapHours = *patch.FrequencyCapHours
	}
	merged.UpdatedAt = s.nowMilli(patch.UpdatedAt)
	merged.UpdatedBy = strings.TrimSpace(patch.UpdatedBy)

	if err := validatePlacement(merged); err != nil {
		return api.Placement{}, err
	}

	update := bson.M{
		"$set": bson.M{
			"kind":              merged.Kind,
			"partitionId":       merged.PartitionID,
			"title":             merged.Title,
			"subtitle":          merged.Subtitle,
			"imageUrl":          merged.ImageURL,
			"linkUrl":           merged.LinkURL,
			"priority":          merged.Priority,
			"locale":            merged.Locale,
			"enabled":           merged.Enabled,
			"startAt":           merged.StartAt,
			"endAt":             merged.EndAt,
			"dismissible":       merged.Dismissible,
			"frequencyCapHours": merged.FrequencyCapHours,
			"updatedAt":         merged.UpdatedAt,
			"updatedBy":         merged.UpdatedBy,
		},
	}
	if _, err := col.UpdateOne(ctx, bson.M{"id": placementID}, update); err != nil {
		return api.Placement{}, err
	}
	return merged, nil
}

// DeletePlacement deletes one placement by ID.
func (s *OperationsStore) DeletePlacement(ctx context.Context, placementID string) error {
	placementID = strings.TrimSpace(placementID)
	if placementID == "" {
		return api.ErrPlacementNotFound
	}
	col, err := s.colPrimary(colPlacements)
	if err != nil {
		return err
	}
	res, err := col.DeleteOne(ctx, bson.M{"id": placementID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return api.ErrPlacementNotFound
	}
	return nil
}
