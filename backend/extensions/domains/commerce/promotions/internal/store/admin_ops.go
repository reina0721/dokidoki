package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/api"
)

// AdminPauseCampaign performs an emergency circuit-breaker pause on an active native ad campaign.
func (s *PromotionStore) AdminPauseCampaign(ctx context.Context, campaignID, _, reason string, now int64) (api.Campaign, error) {
	id := strings.TrimSpace(campaignID)
	if id == "" {
		return api.Campaign{}, api.ErrInvalidInput
	}
	col, err := s.col(colCampaigns)
	if err != nil {
		return api.Campaign{}, err
	}
	var cur campaignDoc
	err = col.FindOne(ctx, datastore.Eq("campaignId", id), datastore.FindOneOptions{}, &cur)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Campaign{}, api.ErrCampaignNotFound
	}
	if err != nil {
		return api.Campaign{}, err
	}
	if cur.Status != api.CampaignStatusActive {
		return api.Campaign{}, api.ErrInvalidCampaignState
	}
	ts := s.nowMilli(now)
	mut := datastore.NewMutation().
		Set("status", api.CampaignStatusPaused).
		Set("updatedAt", ts)
	if trimmed := strings.TrimSpace(reason); trimmed != "" {
		mut = mut.Set("rejectionReason", trimmed)
	}
	var updated campaignDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("campaignId", id), datastore.Eq("status", api.CampaignStatusActive)),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Campaign{}, api.ErrInvalidCampaignState
	}
	if err != nil {
		return api.Campaign{}, err
	}
	return updated.toAPI(), nil
}

// AdminTakedownBrief force-closes a violating brand-deal recruitment brief.
func (s *PromotionStore) AdminTakedownBrief(ctx context.Context, briefID, _, _ string, now int64) (api.BrandBrief, error) {
	id := strings.TrimSpace(briefID)
	if id == "" {
		return api.BrandBrief{}, api.ErrBriefNotFound
	}
	col, err := s.col(colBrandBriefs)
	if err != nil {
		return api.BrandBrief{}, err
	}
	var updated brandBriefDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.Eq("briefId", id),
		datastore.NewMutation().
			Set("status", api.BriefStatusClosed).
			Set("updatedAt", s.nowMilli(now)),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.BrandBrief{}, api.ErrBriefNotFound
	}
	if err != nil {
		return api.BrandBrief{}, err
	}
	return updated.toAPI(), nil
}
