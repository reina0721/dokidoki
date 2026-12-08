// Package store implements engine-agnostic datastore persistence, escrow Saga orchestration,
// cached commercial work disclosure lookups, and native feed promotion selection
// for domains.promotions.
package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/internal/locales"
)

const (
	disclosureCacheName       = "promotions-work-disclosures"
	disclosureCacheTTL        = 60 * time.Second
	disclosureCacheMaxEntries = 16384

	eventProducerID   = "domains.promotions"
	topicDealAccepted = "commerce.deal.accepted"

	millisPerDay = int64(24 * time.Hour / time.Millisecond)
)

// AccountSummary structurally matches accounts.directory@1.0.0.
type AccountSummary = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
	CreatedAt int64
}

// AccountDirectory structurally matches accounts.directory@1.0.0.
type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

// AssetReferences structurally matches assets.references@1.0.0.
type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}

// NoticeEvent structurally matches notifications.inbox@1.0.0.
type NoticeEvent = struct {
	RecipientAccountID string
	Category           string
	EventType          string
	ActorAccountID     string
	ActorUID           int64
	TargetKind         string
	TargetID           string
	Title              string
	Summary            string
	LinkPath           string
	Priority           string
}

// FanoutEvent structurally matches notifications.inbox@1.0.0.
type FanoutEvent = struct {
	AuthorAccountID       string
	AuthorUID             int64
	EventType             string
	TargetKind            string
	TargetID              string
	Title                 string
	Summary               string
	LinkPath              string
	ExplicitSubscriberIDs []string
	UseSpecialFollowers   bool
}

// NotificationInbox structurally matches notifications.inbox@1.0.0.
type NotificationInbox interface {
	Notify(ctx context.Context, ev NoticeEvent) error
	EnqueueFanout(ctx context.Context, ev FanoutEvent) error
}

// Dependencies collects optional platform and sibling narrow ports for PromotionStore.
type Dependencies struct {
	Events        eventbus.Publisher
	Settlement    api.SettlementPort
	Accounts      AccountDirectory
	AssetRefs     AssetReferences
	Notifications NotificationInbox
	RuntimeCfg    runtimecfg.Reader
	HotCache      hotcache.Factory
	Clock         clock.Source
	Random        io.Reader
}

// PromotionStore implements api.Store, api.FeedPromotionInjector, and api.DisclosureReader.
type PromotionStore struct {
	Store           datastore.Store
	Events          eventbus.Publisher
	Settlement      api.SettlementPort
	Accounts        AccountDirectory
	AssetRefs       AssetReferences
	Notifications   NotificationInbox
	RuntimeCfg      runtimecfg.Reader
	Clock           clock.Source
	Random          io.Reader
	disclosureCache hotcache.Namespace
}

var _ api.Store = (*PromotionStore)(nil)

// New constructs a PromotionStore and binds its bounded hotcache namespace for work disclosures.
func New(ds datastore.Store, deps Dependencies) (*PromotionStore, error) {
	var discNS hotcache.Namespace
	if deps.HotCache != nil {
		var err error
		discNS, err = deps.HotCache.Namespace(hotcache.Spec{
			Name:       disclosureCacheName,
			MaxEntries: disclosureCacheMaxEntries,
			DefaultTTL: disclosureCacheTTL,
		})
		if err != nil {
			return nil, err
		}
	}
	return &PromotionStore{
		Store:           ds,
		Events:          deps.Events,
		Settlement:      deps.Settlement,
		Accounts:        deps.Accounts,
		AssetRefs:       deps.AssetRefs,
		Notifications:   deps.Notifications,
		RuntimeCfg:      deps.RuntimeCfg,
		Clock:           deps.Clock,
		Random:          deps.Random,
		disclosureCache: discNS,
	}, nil
}

func (s *PromotionStore) requireStore() (datastore.Store, error) {
	if s == nil || s.Store == nil {
		return nil, api.ErrStorageUnavailable
	}
	return s.Store, nil
}

func (s *PromotionStore) col(name string) (datastore.Collection, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	return ds.Collection(name), nil
}

func (s *PromotionStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	ds, err := s.requireStore()
	if err != nil {
		return err
	}
	return ds.WithinTx(ctx, fn)
}

func (s *PromotionStore) detachTx(ctx context.Context) context.Context {
	if s == nil || s.Store == nil {
		return ctx
	}
	return s.Store.DetachTx(ctx)
}

func (s *PromotionStore) publishEvent(txCtx context.Context, topic, aggregateKey string, occurredAt int64, payload any) error {
	if s == nil || s.Events == nil {
		return nil
	}
	raw, err := eventbus.MarshalPayload(payload)
	if err != nil {
		return err
	}
	return s.Events.Publish(txCtx, eventbus.Event{
		Topic:        topic,
		AggregateKey: aggregateKey,
		Producer:     eventProducerID,
		OccurredAt:   occurredAt,
		Payload:      raw,
	})
}

func (s *PromotionStore) nowMilli(explicit int64) int64 {
	if explicit > 0 {
		return explicit
	}
	return clock.Now(s.Clock).UnixMilli()
}

func (s *PromotionStore) settings(ctx context.Context) config.Settings {
	return config.Load(ctx, s.RuntimeCfg)
}

func (s *PromotionStore) newID(now int64) (string, error) {
	return entropy.UUIDv7At(s.Random, time.UnixMilli(now))
}

func (s *PromotionStore) invalidateDisclosure(workKey string) {
	if s.disclosureCache != nil && workKey != "" {
		s.disclosureCache.Delete(workKey)
	}
}

func defaultDisclosureLabel() string {
	_, msg := locales.Catalog().Render([]string{"zh-Hans"}, "promotions.disclosure_default", nil)
	return msg
}

func defaultSponsoredDisclosure() string {
	_, msg := locales.Catalog().Render([]string{"zh-Hans"}, "promotions.sponsored_disclosure", nil)
	return msg
}

func utcDayKey(nowMillis int64) string {
	return time.UnixMilli(nowMillis).UTC().Format("2006-01-02")
}

func dayBoundsMillis(dayKey string) (int64, int64, bool) {
	parsed, err := time.Parse("2006-01-02", strings.TrimSpace(dayKey))
	if err != nil {
		return 0, 0, false
	}
	start := parsed.UTC().UnixMilli()
	return start, start + millisPerDay, true
}

func (s *PromotionStore) notifySystem(ctx context.Context, recipient, actorID string, actorUID int64, targetKind, targetID, titleKey, summary, linkPath string) {
	if s.Notifications == nil || strings.TrimSpace(recipient) == "" {
		return
	}
	_, title := locales.Catalog().Render([]string{"en"}, titleKey, nil)
	// Advisory inbox notification delivery must not roll back committed settlement or campaign mutations.
	_ = s.Notifications.Notify(s.detachTx(ctx), NoticeEvent{
		RecipientAccountID: recipient,
		Category:           "system",
		EventType:          "system_notice",
		ActorAccountID:     actorID,
		ActorUID:           actorUID,
		TargetKind:         targetKind,
		TargetID:           targetID,
		Title:              title,
		Summary:            summary,
		LinkPath:           linkPath,
		Priority:           "normal",
	})
}

func (s *PromotionStore) mapFreezeError(ctx context.Context, payerAccountID, currency string, requiredCents int64, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if errors.Is(err, api.ErrInsufficientBalance) {
		return api.ErrInsufficientBalance
	}
	if s.Settlement != nil && payerAccountID != "" && requiredCents > 0 {
		if bal, balErr := s.Settlement.GetWalletBalance(s.detachTx(ctx), payerAccountID, currency); balErr == nil && bal < requiredCents {
			return api.ErrInsufficientBalance
		}
	}
	return fmt.Errorf("%w: %w", api.ErrSettlementUnavailable, err)
}

func mapSettlementError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if errors.Is(err, api.ErrInsufficientBalance) {
		return api.ErrInsufficientBalance
	}
	return fmt.Errorf("%w: %w", api.ErrSettlementUnavailable, err)
}
