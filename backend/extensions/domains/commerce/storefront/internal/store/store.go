// Package store implements the engine-agnostic datastore persistence and
// transaction layer for domains.storefront across its ten exclusively owned collections.
package store

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/internal/config"
)

const (
	colVIPPlans         = "storefront-vip-plans"
	colVIPSubscriptions = "storefront-vip-subscriptions"
	colCoupons          = "storefront-coupons"
	colPaidOfferings    = "storefront-paid-offerings"
	colPaidPurchases    = "storefront-paid-purchases"
	colCourseProgress   = "storefront-course-progress"
	colMallSKUs         = "storefront-mall-skus"
	colMallOrders       = "storefront-mall-orders"
	colShowcaseProducts = "storefront-showcase-products"
	colShowcaseOrders   = "storefront-showcase-orders"
)

const (
	eventProducerID   = "domains.storefront"
	topicVIPGranted   = "commerce.vip.granted"
	topicMerchOrdered = "commerce.merch.ordered"
)

// Dependencies groups optional sibling ports injected into StorefrontStore.
type Dependencies struct {
	Events        eventbus.Publisher
	Settlement    api.SettlementPort
	Decorations   api.DecorationGrantPort
	Coins         api.CoinLedgerPort
	References    api.AssetReferences
	Objects       objectstore.Store
	Accounts      api.AccountDirectory
	Notifications api.NotificationInbox
	Jobs          jobs.Enqueuer
	RuntimeCfg    runtimecfg.Reader
	Clock         clock.Source
	Random        io.Reader
}

// StorefrontStore implements api.Store over the ten collections owned by domains.storefront.
type StorefrontStore struct {
	Store datastore.Store
	Deps  Dependencies
}

// New constructs a StorefrontStore bound to ds.
func New(ds datastore.Store, deps Dependencies) (*StorefrontStore, error) {
	if ds == nil {
		return nil, api.ErrStorageUnavailable
	}
	return &StorefrontStore{
		Store: ds,
		Deps:  deps,
	}, nil
}

// Schema returns the declarative datastore.schemas@1 specification for domains.storefront.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "storefront",
		Order:    61,
		Suborder: 1,
		Collections: []datastore.CollectionSpec{
			{
				Name: colVIPPlans,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "planId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("planId")},
						Unique: true,
					},
					{
						Name: "active_billingMonths_priceCents",
						Keys: []datastore.IndexKey{
							datastore.AscKey("active"),
							datastore.AscKey("billingMonths"),
							datastore.AscKey("priceCents"),
						},
					},
				},
			},
			{
				Name: colVIPSubscriptions,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "accountId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("accountId")},
						Unique: true,
					},
					{
						Name: "status_currentPeriodEnd",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("currentPeriodEnd"),
						},
					},
					{
						Name: "status_graceEndsAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("graceEndsAt"),
						},
					},
					{
						Name: "status_lastBenefitMonth",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("lastBenefitMonth"),
						},
					},
				},
			},
			{
				Name: colCoupons,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "couponId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("couponId")},
						Unique: true,
					},
					{
						Name: "accountId_monthKey_source_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("monthKey"),
							datastore.AscKey("source"),
						},
						Unique:        true,
						PartialFilter: datastore.Gt("monthKey", ""),
					},
					{
						Name: "accountId_usedAt_expiresAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("usedAt"),
							datastore.AscKey("expiresAt"),
						},
					},
				},
			},
			{
				Name: colPaidOfferings,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "offeringId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("offeringId")},
						Unique: true,
					},
					{
						Name: "creatorAccountId_updatedAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("creatorAccountId"),
							datastore.DescKey("updatedAt"),
						},
					},
					{
						Name: "status_kind_createdAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("kind"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "chapters_target",
						Keys: []datastore.IndexKey{
							datastore.AscKey("chapters.targetKind"),
							datastore.AscKey("chapters.targetId"),
						},
					},
				},
			},
			{
				Name: colPaidPurchases,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "purchaseId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("purchaseId")},
						Unique: true,
					},
					{
						Name: "buyerAccountId_offeringId_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("buyerAccountId"),
							datastore.AscKey("offeringId"),
						},
						Unique: true,
					},
					{
						Name: "buyerAccountId_idempotencyKey_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("buyerAccountId"),
							datastore.AscKey("idempotencyKey"),
						},
						Unique:        true,
						PartialFilter: datastore.Gt("idempotencyKey", ""),
					},
					{
						Name: "buyerAccountId_createdAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("buyerAccountId"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "offeringId_createdAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("offeringId"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name: colCourseProgress,
				Indexes: []datastore.IndexSpec{
					{
						Name: "accountId_offeringId_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("offeringId"),
						},
						Unique: true,
					},
					{
						Name: "accountId_updatedAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("updatedAt"),
						},
					},
				},
			},
			{
				Name: colMallSKUs,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "skuId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("skuId")},
						Unique: true,
					},
					{
						Name: "active_bundleType_createdAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("active"),
							datastore.AscKey("bundleType"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "coBrandCreatorAccountId_createdAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("coBrandCreatorAccountId"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name: colMallOrders,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "orderId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("orderId")},
						Unique: true,
					},
					{
						Name: "buyerAccountId_idempotencyKey_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("buyerAccountId"),
							datastore.AscKey("idempotencyKey"),
						},
						Unique:        true,
						PartialFilter: datastore.Gt("idempotencyKey", ""),
					},
					{
						Name: "buyerAccountId_createdAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("buyerAccountId"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "status_updatedAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("updatedAt"),
						},
					},
				},
			},
			{
				Name: colShowcaseProducts,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "productId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("productId")},
						Unique: true,
					},
					{
						Name: "creatorAccountId_active_createdAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("creatorAccountId"),
							datastore.AscKey("active"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "creatorUid_active_createdAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("creatorUid"),
							datastore.AscKey("active"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name: colShowcaseOrders,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "orderId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("orderId")},
						Unique: true,
					},
					{
						Name: "buyerAccountId_status_createdAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("buyerAccountId"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "creatorAccountId_status_createdAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("creatorAccountId"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "status_reservationExpiresAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("reservationExpiresAt"),
						},
					},
					{
						Name: "productId_status",
						Keys: []datastore.IndexKey{
							datastore.AscKey("productId"),
							datastore.AscKey("status"),
						},
					},
				},
			},
		},
	}
}

func (s *StorefrontStore) requireStore() (datastore.Store, error) {
	if s == nil || s.Store == nil {
		return nil, api.ErrStorageUnavailable
	}
	return s.Store, nil
}

func (s *StorefrontStore) col(name string) (datastore.Collection, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	return ds.Collection(name), nil
}

func (s *StorefrontStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	ds, err := s.requireStore()
	if err != nil {
		return err
	}
	return ds.WithinTx(ctx, fn)
}

func (s *StorefrontStore) detachTx(ctx context.Context) context.Context {
	if s == nil || s.Store == nil {
		return ctx
	}
	return s.Store.DetachTx(ctx)
}

func (s *StorefrontStore) publishEvent(txCtx context.Context, topic, aggregateKey string, occurredAt int64, payload any) error {
	if s == nil || s.Deps.Events == nil {
		return nil
	}
	raw, err := eventbus.MarshalPayload(payload)
	if err != nil {
		return err
	}
	return s.Deps.Events.Publish(txCtx, eventbus.Event{
		Topic:        topic,
		AggregateKey: aggregateKey,
		Producer:     eventProducerID,
		OccurredAt:   occurredAt,
		Payload:      raw,
	})
}

func (s *StorefrontStore) nowMillis(explicit int64) int64 {
	if explicit > 0 {
		return explicit
	}
	return clock.Now(s.Deps.Clock).UnixMilli()
}

func (s *StorefrontStore) newUUID(nowMillis int64) (string, error) {
	return entropy.UUIDv7At(entropy.Reader(s.Deps.Random), time.UnixMilli(nowMillis))
}

func (s *StorefrontStore) loadConfig(ctx context.Context) config.Settings {
	return config.Load(ctx, s.Deps.RuntimeCfg)
}

func (s *StorefrontStore) requireEnabled(ctx context.Context) (config.Settings, error) {
	cfg := s.loadConfig(ctx)
	if !cfg.Enabled {
		return cfg, api.ErrDisabled
	}
	return cfg, nil
}

func monthKeyUTC(nowMillis int64) string {
	return time.UnixMilli(nowMillis).UTC().Format("2006-01")
}

func addBillingMonthsUTC(startMillis int64, months int) int64 {
	if months < 1 {
		months = 1
	}
	return time.UnixMilli(startMillis).UTC().AddDate(0, months, 0).UnixMilli()
}

func normalizePage(page, pageSize int) (int, int, int64) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize, int64(page-1) * int64(pageSize)
}

func isDuplicateKeyErr(err error) bool {
	return errors.Is(err, datastore.ErrDuplicateKey)
}

func mapSettlementErr(err error) error {
	if err == nil {
		return nil
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "insufficient") || strings.Contains(lower, "balance") {
		return api.ErrInsufficientFunds
	}
	return errors.Join(api.ErrSettlementFailed, err)
}

func mapAssetRefErr(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(strings.ToLower(err.Error()), "ownership mismatch") {
		return api.ErrAssetOwnershipMismatch
	}
	return err
}

func (s *StorefrontStore) attachAsset(ctx context.Context, owner, purpose, entity, slot, key string) error {
	if s.Deps.References == nil || strings.TrimSpace(key) == "" {
		return nil
	}
	return mapAssetRefErr(s.Deps.References.Attach(s.detachTx(ctx), owner, purpose, entity, slot, key))
}

func (s *StorefrontStore) detachAsset(ctx context.Context, owner, purpose, entity, slot string) error {
	if s.Deps.References == nil {
		return nil
	}
	return mapAssetRefErr(s.Deps.References.Detach(s.detachTx(ctx), owner, purpose, entity, slot))
}

func (s *StorefrontStore) notifyBestEffort(ctx context.Context, ev api.NoticeEvent) {
	if s.Deps.Notifications == nil || strings.TrimSpace(ev.RecipientAccountID) == "" {
		return
	}
	_ = s.Deps.Notifications.Notify(s.detachTx(ctx), ev)
}
