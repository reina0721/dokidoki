package store

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
)

const profileCardCacheTTL = 60 * time.Second

type CardInvalidator = api.CardInvalidator

type SenderFacts struct {
	Store datastore.Store
	Cache hotcache.Namespace
	Clock clock.Source
}

func NewSenderFacts(ds datastore.Store, factory hotcache.Factory) (*SenderFacts, error) {
	s := &SenderFacts{Store: ds}
	if factory != nil {
		ns, err := factory.Namespace(hotcache.Spec{
			Name:       "profiles-card",
			MaxEntries: 16384,
			DefaultTTL: profileCardCacheTTL,
		})
		if err != nil {
			return nil, err
		}
		s.Cache = ns
	}
	return s, nil
}

func (p *SenderFacts) InvalidateCard(accountID string, uid int64) {
	if p == nil || p.Cache == nil {
		return
	}
	if accountID != "" {
		p.Cache.Delete("id:" + accountID)
	}
	if uid > 0 {
		p.Cache.Delete("uid:" + strconv.FormatInt(uid, 10))
	}
}

func (p *SenderFacts) cardTTL(mood *moodDoc) time.Duration {
	ttl := profileCardCacheTTL
	if mood != nil && mood.ExpiresAt > 0 {
		remaining := time.UnixMilli(mood.ExpiresAt).Sub(clock.Now(p.Clock))
		if remaining > 0 && remaining < ttl {
			ttl = remaining
		}
	}
	return ttl
}

func (p *SenderFacts) storeCard(ctx context.Context, card api.ProfileCard, mood *moodDoc) {
	if p == nil || p.Cache == nil {
		return
	}
	entry := hotcache.Entry{Value: card, TTL: p.cardTTL(mood)}
	if card.AccountID != "" {
		p.Cache.Set(ctx, "id:"+card.AccountID, entry)
	}
	if card.UID > 0 {
		p.Cache.Set(ctx, "uid:"+strconv.FormatInt(card.UID, 10), entry)
	}
}

func (p *SenderFacts) CommentSender(ctx context.Context, uid int64) (map[string]any, error) {
	if p.Store == nil {
		return nil, errors.New("profiles datastore unavailable")
	}
	var d profileDoc
	err := p.Store.Collection("user-infos").FindOne(ctx, datastore.Eq("uid", uid), datastore.FindOneOptions{}, &d)
	if errors.Is(err, datastore.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"username":        d.Username,
		"userNickname":    d.Nickname,
		"avatar":          d.Avatar,
		"userBannerImage": d.BannerImage,
		"signature":       d.Signature,
		"gender":          d.Gender,
	}, nil
}

func (p *SenderFacts) HasUploader(ctx context.Context, uuid string) (bool, error) {
	if p.Store == nil {
		return false, errors.New("profiles datastore unavailable")
	}
	err := p.Store.Collection("user-infos").FindOne(ctx, datastore.Eq("UUID", uuid), datastore.FindOneOptions{Projection: []string{"_id"}}, nil)
	if errors.Is(err, datastore.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (p *SenderFacts) BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]api.ProfileCard, error) {
	out := make(map[string]api.ProfileCard, len(accountIDs))
	if len(accountIDs) == 0 {
		return out, nil
	}
	seen := make(map[string]struct{}, len(accountIDs))
	misses := make([]string, 0, len(accountIDs))
	for _, id := range accountIDs {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		if p.Cache != nil {
			if raw, ok := p.Cache.Get(ctx, "id:"+id); ok {
				if card, ok := raw.(api.ProfileCard); ok {
					out[id] = card
					continue
				}
			}
		}
		misses = append(misses, id)
	}
	if len(misses) == 0 {
		return out, nil
	}
	if p.Store == nil {
		return nil, errors.New("profiles datastore unavailable")
	}
	var docs []profileDoc
	if err := p.Store.Collection("user-infos").Find(ctx, datastore.In("UUID", misses), datastore.FindOptions{}, &docs); err != nil {
		return nil, err
	}
	for _, d := range docs {
		card := api.ProfileCard{
			AccountID: d.UUID,
			UID:       d.UID,
			Username:  d.Username,
			Nickname:  d.Nickname,
			Avatar:    d.Avatar,
			Signature: d.Signature,
			Gender:    d.Gender,
		}
		out[d.UUID] = card
		p.storeCard(ctx, card, d.Mood)
	}
	return out, nil
}

func (p *SenderFacts) BatchByUIDs(ctx context.Context, uids []int64) (map[int64]api.ProfileCard, error) {
	out := make(map[int64]api.ProfileCard, len(uids))
	if len(uids) == 0 {
		return out, nil
	}
	seen := make(map[int64]struct{}, len(uids))
	misses := make([]int64, 0, len(uids))
	for _, uid := range uids {
		if uid <= 0 {
			continue
		}
		if _, dup := seen[uid]; dup {
			continue
		}
		seen[uid] = struct{}{}
		if p.Cache != nil {
			if raw, ok := p.Cache.Get(ctx, "uid:"+strconv.FormatInt(uid, 10)); ok {
				if card, ok := raw.(api.ProfileCard); ok {
					out[uid] = card
					continue
				}
			}
		}
		misses = append(misses, uid)
	}
	if len(misses) == 0 {
		return out, nil
	}
	if p.Store == nil {
		return nil, errors.New("profiles datastore unavailable")
	}
	var docs []profileDoc
	if err := p.Store.Collection("user-infos").Find(ctx, datastore.In("uid", misses), datastore.FindOptions{}, &docs); err != nil {
		return nil, err
	}
	for _, d := range docs {
		card := api.ProfileCard{
			AccountID: d.UUID,
			UID:       d.UID,
			Username:  d.Username,
			Nickname:  d.Nickname,
			Avatar:    d.Avatar,
			Signature: d.Signature,
			Gender:    d.Gender,
		}
		out[d.UID] = card
		p.storeCard(ctx, card, d.Mood)
	}
	return out, nil
}

func (p *SenderFacts) PreferencesByAccountID(ctx context.Context, accountID string) (api.UserPreferences, bool, error) {
	if accountID == "" {
		return api.UserPreferences{}, false, nil
	}
	if p.Store == nil {
		return api.UserPreferences{}, false, errors.New("profiles datastore unavailable")
	}
	var doc settingsDoc
	err := p.Store.Collection("user-settings").FindOne(ctx, datastore.Eq("UUID", accountID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.UserPreferences{}, false, nil
	}
	if err != nil {
		return api.UserPreferences{}, false, err
	}
	s := toAPISettings(doc)
	return api.UserPreferences{
		Locale:        s.Locale,
		Timezone:      s.Timezone,
		UnitSystem:    s.UnitSystem,
		ReducedMotion: s.ReducedMotion,
		NoViewHistory: s.NoViewHistory,
	}, true, nil
}
