package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/config"
)

const (
	maxTxDupRetries  = 4
	maxKeyRunes      = 128
	sponsorshipDays  = 30
	millisPerDay     = int64(24 * time.Hour / time.Millisecond)

	topicOrderSettled     = "commerce.order.settled"
	topicSplitDistributed = "commerce.split.distributed"
	eventProducerID       = "domains.monetization"
)

// WorkTrustSignal structurally matches riskcontrol.trust-signals@1.0.0 without cross-leaf imports.
type WorkTrustSignal = struct {
	TargetKind         string
	TargetID           string
	CreatorAccountID   string
	FraudFactor        float64
	EstimatedFakeViews int64
	CreatorQuarantined bool
	IncidentCount      int
}

// TrustSignalReader structurally matches riskcontrol.trust-signals@1.0.0.
type TrustSignalReader interface {
	EvaluateWorkTrust(ctx context.Context, targetKind, targetID, creatorAccountID string, windowStart, windowEnd int64) (WorkTrustSignal, error)
}

// VideoAccessInfo structurally matches videos.access@1.0.0 without cross-leaf imports.
type VideoAccessInfo = struct {
	VideoUUID         string
	VideoID           int64
	ShortCode         string
	AuthorAccountID   string
	AuthorUID         int64
	CoCreatorIDs      []string
	Status            string
	Visibility        string
	AgeRating         string
	YouthPoolApproved bool
	DurationSeconds   float64
	PartIDs           []string
	PartLinks         map[string]string
	CommentPolicyMode string
	CommentMinDays    int
}

// VideoAccessReader structurally matches videos.access@1.0.0.
type VideoAccessReader interface {
	ResolveAccess(ctx context.Context, ref string) (VideoAccessInfo, bool, error)
	VerifyUnlockToken(ctx context.Context, videoUUID, token string) (bool, error)
}

// NoticeEvent structurally matches notifications.inbox@1.0.0 without cross-leaf imports.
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

// FanoutEvent structurally matches notifications.inbox@1.0.0 without cross-leaf imports.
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

// Dependencies collects optional sibling and platform ports injected into MonetizationStore.
type Dependencies struct {
	Events        eventbus.Publisher
	RuntimeCfg    runtimecfg.Reader
	TrustSignals  TrustSignalReader
	Videos        VideoAccessReader
	Notifications NotificationInbox
	Clock         clock.Source
}

// MonetizationStore implements api.Store and api.SettlementPort over private collections owned by domains.monetization.
type MonetizationStore struct {
	Store         datastore.Store
	Events        eventbus.Publisher
	RuntimeCfg    runtimecfg.Reader
	TrustSignals  TrustSignalReader
	Videos        VideoAccessReader
	Notifications NotificationInbox
	Clock         clock.Source
}

// New constructs a MonetizationStore without performing registration-time I/O.
func New(ds datastore.Store, deps Dependencies) *MonetizationStore {
	return &MonetizationStore{
		Store:         ds,
		Events:        deps.Events,
		RuntimeCfg:    deps.RuntimeCfg,
		TrustSignals:  deps.TrustSignals,
		Videos:        deps.Videos,
		Notifications: deps.Notifications,
		Clock:         deps.Clock,
	}
}

func (s *MonetizationStore) col(name string) (datastore.Collection, error) {
	if s == nil || s.Store == nil {
		return nil, api.ErrStorageUnavailable
	}
	return s.Store.Collection(name), nil
}

func (s *MonetizationStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s == nil || s.Store == nil {
		return api.ErrStorageUnavailable
	}
	return s.Store.WithinTx(ctx, fn)
}

var errEscrowCASConflict = errors.New("monetization: escrow cas conflict")

func (s *MonetizationStore) withTxRetry(ctx context.Context, fn func(context.Context) error) error {
	var err error
	for range maxTxDupRetries {
		err = s.withTx(ctx, fn)
		if err == nil || (!errors.Is(err, datastore.ErrDuplicateKey) && !errors.Is(err, errEscrowCASConflict)) {
			return err
		}
	}
	if errors.Is(err, errEscrowCASConflict) {
		return api.ErrInvalidEscrowState
	}
	return err
}

func (s *MonetizationStore) detachTx(ctx context.Context) context.Context {
	if s == nil || s.Store == nil {
		return ctx
	}
	return s.Store.DetachTx(ctx)
}

func (s *MonetizationStore) publishEvent(txCtx context.Context, topic, aggregateKey string, occurredAt int64, payload any) error {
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

func (s *MonetizationStore) nowMilli(explicit int64) int64 {
	if explicit > 0 {
		return explicit
	}
	return clock.Now(s.Clock).UnixMilli()
}

func (s *MonetizationStore) settings(ctx context.Context) config.Settings {
	return config.Load(ctx, s.RuntimeCfg)
}

func (s *MonetizationStore) resolveCurrency(ctx context.Context, raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return s.settings(ctx).DefaultCurrency, nil
	}
	cur, err := billing.NormalizeCurrency(trimmed)
	if err != nil {
		return "", api.ErrInvalidCurrency
	}
	return cur, nil
}

func newID(now int64) (string, error) {
	return entropy.UUIDv7At(nil, time.UnixMilli(now))
}

func walletKey(accountID, currency string) string {
	return accountID + ":" + currency
}

func isSystemAccount(accountID string) bool {
	return strings.HasPrefix(accountID, "system:")
}

func normalizePagination(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}

func (s *MonetizationStore) notifyBestEffort(ctx context.Context, ev NoticeEvent) {
	if s.Notifications == nil || strings.TrimSpace(ev.RecipientAccountID) == "" {
		return
	}
	// Strip any transaction ownership marker before calling a sibling extension.
	detached := s.detachTx(ctx)
	_ = s.Notifications.Notify(detached, ev)
}
