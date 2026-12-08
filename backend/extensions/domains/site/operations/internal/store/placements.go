package store

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
)

type placementDoc struct {
	ID                string `store:"id"`
	Kind              string `store:"kind"`
	PartitionID       string `store:"partitionId"`
	Title             string `store:"title"`
	Subtitle          string `store:"subtitle"`
	ImageURL          string `store:"imageUrl"`
	LinkURL           string `store:"linkUrl"`
	Priority          int    `store:"priority"`
	Locale            string `store:"locale"`
	Enabled           bool   `store:"enabled"`
	StartAt           int64  `store:"startAt"`
	EndAt             int64  `store:"endAt"`
	Dismissible       bool   `store:"dismissible"`
	FrequencyCapHours int    `store:"frequencyCapHours"`
	CreatedAt         int64  `store:"createdAt"`
	UpdatedAt         int64  `store:"updatedAt"`
	UpdatedBy         string `store:"updatedBy"`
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
	col, err := s.col(colPlacements)
	if err != nil {
		return nil, err
	}
	var docs []placementDoc
	err = col.Find(ctx, datastore.Eq("enabled", true), datastore.FindOptions{
		Sort: []datastore.SortField{
			datastore.Desc("priority"),
			datastore.Desc("updatedAt"),
			datastore.Asc("id"),
		},
	}, &docs)
	if err != nil {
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
	col, err := s.col(colPlacements)
	if err != nil {
		return nil, 0, err
	}
	var conds []datastore.Filter
	if kind := strings.TrimSpace(q.Kind); kind != "" {
		conds = append(conds, datastore.Eq("kind", kind))
	}
	if pid := strings.TrimSpace(q.PartitionID); pid != "" {
		conds = append(conds, datastore.Eq("partitionId", pid))
	}
	if loc := strings.TrimSpace(q.Locale); loc != "" {
		conds = append(conds, datastore.Eq("locale", loc))
	}
	if q.Enabled != nil {
		conds = append(conds, datastore.Eq("enabled", *q.Enabled))
	}
	filter := datastore.And(conds...)

	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePagination(q.Page, q.PageSize)
	var docs []placementDoc
	err = col.Find(ctx, filter, datastore.FindOptions{
		Sort: []datastore.SortField{
			datastore.Desc("priority"),
			datastore.Desc("updatedAt"),
			datastore.Asc("id"),
		},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs)
	if err != nil {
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
	col, err := s.col(colPlacements)
	if err != nil {
		return api.Placement{}, err
	}
	if err := col.InsertOne(ctx, doc); err != nil {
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
	col, err := s.col(colPlacements)
	if err != nil {
		return api.Placement{}, err
	}
	var existing placementDoc
	if err := col.FindOne(ctx, datastore.Eq("id", placementID), datastore.FindOneOptions{}, &existing); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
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

	mut := datastore.NewMutation().
		Set("kind", merged.Kind).
		Set("partitionId", merged.PartitionID).
		Set("title", merged.Title).
		Set("subtitle", merged.Subtitle).
		Set("imageUrl", merged.ImageURL).
		Set("linkUrl", merged.LinkURL).
		Set("priority", merged.Priority).
		Set("locale", merged.Locale).
		Set("enabled", merged.Enabled).
		Set("startAt", merged.StartAt).
		Set("endAt", merged.EndAt).
		Set("dismissible", merged.Dismissible).
		Set("frequencyCapHours", merged.FrequencyCapHours).
		Set("updatedAt", merged.UpdatedAt).
		Set("updatedBy", merged.UpdatedBy)
	if _, err := col.UpdateOne(ctx, datastore.Eq("id", placementID), mut, false); err != nil {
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
	col, err := s.col(colPlacements)
	if err != nil {
		return err
	}
	deleted, err := col.DeleteOne(ctx, datastore.Eq("id", placementID))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrPlacementNotFound
	}
	return nil
}
