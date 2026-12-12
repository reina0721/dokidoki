package store

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
)

func (p *Profiles) GetSettings(ctx context.Context, accountID string) (api.Settings, error) {
	var doc settingsDoc
	err := p.settingsCol().FindOne(ctx, datastore.Eq("UUID", accountID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return toAPISettings(settingsDoc{}), nil
	}
	if err != nil {
		return api.Settings{}, err
	}
	return toAPISettings(doc), nil
}

func (p *Profiles) UpdateSettings(ctx context.Context, accountID string, uid int64, fields map[string]any, now int64) (api.Settings, error) {
	mut := datastore.NewMutation().
		Set("editDateTime", now).
		SetOnInsert("UUID", accountID).
		SetOnInsert("uid", uid).
		SetOnInsert("createDateTime", now)

	explicitKeys := make([]string, 0, len(fields))
	for k, v := range fields {
		if k == "privacy" {
			if priv, ok := v.(api.PrivacySettings); ok {
				// Expand non-empty legacy struct fields into dotted paths so unspecified
				// privacy fields are never clobbered.
				if priv.Favorites != "" {
					mut = mut.Set("privacy.favorites", priv.Favorites)
				}
				if priv.Following != "" {
					mut = mut.Set("privacy.following", priv.Following)
				}
				if priv.Followers != "" {
					mut = mut.Set("privacy.followers", priv.Followers)
				}
				if priv.History != "" {
					mut = mut.Set("privacy.history", priv.History)
				}
				if priv.LinkedAccounts != "" {
					mut = mut.Set("privacy.linkedAccounts", priv.LinkedAccounts)
				}
				if priv.Website != "" {
					mut = mut.Set("privacy.website", priv.Website)
				}
				if priv.TimelineRange != "" {
					mut = mut.Set("privacy.timelineRange", priv.TimelineRange)
				}
				if priv.AllowDirectMessage != "" {
					mut = mut.Set("privacy.allowDirectMessage", priv.AllowDirectMessage)
				}
				if priv.AllowMention != "" {
					mut = mut.Set("privacy.allowMention", priv.AllowMention)
				}
				if priv.DefaultOriginalImageDownload != "" {
					mut = mut.Set("privacy.defaultOriginalImageDownload", priv.DefaultOriginalImageDownload)
				}
				if priv.DefaultWatermarkEnabled {
					mut = mut.Set("privacy.defaultWatermarkEnabled", true)
				}
				if priv.WatermarkText != "" {
					mut = mut.Set("privacy.watermarkText", priv.WatermarkText)
				}
				if priv.DisallowSearchIndexing {
					mut = mut.Set("privacy.disallowSearchIndexing", true)
				}
				if priv.DisallowAICrawling {
					mut = mut.Set("privacy.disallowAICrawling", true)
				}
				if priv.InvisibleVisit {
					mut = mut.Set("privacy.invisibleVisit", true)
				}
				if priv.ShowRecentVisitors != "" {
					mut = mut.Set("privacy.showRecentVisitors", priv.ShowRecentVisitors)
				}
				continue
			}
		}
		if !strings.HasPrefix(k, "privacy.") {
			explicitKeys = append(explicitKeys, k)
		}
		mut = mut.Set(k, v)
	}
	if len(explicitKeys) > 0 {
		slices.Sort(explicitKeys)
		explicitVals := make([]any, 0, len(explicitKeys))
		for _, key := range explicitKeys {
			explicitVals = append(explicitVals, key)
		}
		mut = mut.AddToSet("explicitFields", explicitVals...)
	}
	var doc settingsDoc
	err := p.settingsCol().FindOneAndUpdate(
		ctx,
		datastore.Eq("UUID", accountID),
		mut,
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&doc,
	)
	if err != nil {
		return api.Settings{}, err
	}
	return toAPISettings(doc), nil
}
