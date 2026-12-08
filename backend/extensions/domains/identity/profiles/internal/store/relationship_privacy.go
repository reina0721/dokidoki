package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
)

type RelationshipPrivacy struct{ Store datastore.Store }

func (p RelationshipPrivacy) RelationshipPrivacy(ctx context.Context, uuid string) ([]struct{ Key, Visibility string }, error) {
	if p.Store == nil {
		return nil, errors.New("profiles datastore unavailable")
	}
	var doc struct {
		Privacy privacyDoc `store:"privacy"`
	}
	err := p.Store.Collection("user-settings").FindOne(
		ctx,
		datastore.Eq("UUID", uuid),
		datastore.FindOneOptions{Projection: []string{"privacy"}},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return nil, missingPrivacy{err}
	}
	if err != nil {
		return nil, err
	}
	var entries []struct{ Key, Visibility string }
	add := func(k, v string) {
		if v != "" {
			entries = append(entries, struct{ Key, Visibility string }{Key: k, Visibility: v})
		}
	}
	add("following", doc.Privacy.Following)
	add("followers", doc.Privacy.Followers)
	add("favorites", doc.Privacy.Favorites)
	add("likes", doc.Privacy.Likes)
	add("coins", doc.Privacy.Coins)
	add("history", doc.Privacy.History)
	return entries, nil
}

func defaultInteractionPrivacy(d privacyDoc) api.InteractionPrivacy {
	out := api.InteractionPrivacy{
		TimelineRange:                d.TimelineRange,
		AllowDirectMessage:           d.AllowDirectMessage,
		AllowMention:                 d.AllowMention,
		DefaultOriginalImageDownload: d.DefaultOriginalImageDownload,
		DefaultWatermarkEnabled:      d.DefaultWatermarkEnabled,
		WatermarkText:                d.WatermarkText,
		DisallowSearchIndexing:       d.DisallowSearchIndexing,
		DisallowAICrawling:           d.DisallowAICrawling,
	}
	if out.TimelineRange == "" {
		out.TimelineRange = "all"
	}
	if out.AllowDirectMessage == "" {
		out.AllowDirectMessage = "everyone"
	}
	if out.AllowMention == "" {
		out.AllowMention = "everyone"
	}
	if out.DefaultOriginalImageDownload == "" {
		out.DefaultOriginalImageDownload = "allow"
	}
	return out
}

func (p RelationshipPrivacy) InteractionPrivacy(ctx context.Context, accountID string) (api.InteractionPrivacy, error) {
	if accountID == "" {
		return defaultInteractionPrivacy(privacyDoc{}), nil
	}
	if p.Store == nil {
		return api.InteractionPrivacy{}, errors.New("profiles datastore unavailable")
	}
	var doc struct {
		Privacy privacyDoc `store:"privacy"`
	}
	err := p.Store.Collection("user-settings").FindOne(
		ctx,
		datastore.Eq("UUID", accountID),
		datastore.FindOneOptions{Projection: []string{"privacy"}},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return defaultInteractionPrivacy(privacyDoc{}), nil
	}
	if err != nil {
		return api.InteractionPrivacy{}, err
	}
	return defaultInteractionPrivacy(doc.Privacy), nil
}

type missingPrivacy struct{ error }

func (m missingPrivacy) Unwrap() error             { return m.error }
func (missingPrivacy) PrivacySettingsAbsent() bool { return true }
