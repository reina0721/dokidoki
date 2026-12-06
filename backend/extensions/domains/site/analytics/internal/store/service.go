package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/api"
)

const (
	CacheNamespaceName = "analytics-bi"
	DefaultCacheTTL    = 120 * time.Second
	DefaultMaxEntries  = 256
)

// Options configures analytics store construction.
type Options struct {
	Backend  Backend
	HotCache hotcache.Factory
	Clock    clock.Source
	CacheTTL time.Duration
}

// Service implements api.Store and api.Tracker with mandatory PII hashing and optional L1 caching.
type Service struct {
	backend Backend
	cache   hotcache.Namespace
	clock   clock.Source
}

// NewService constructs a Service wrapping Backend with optional bounded L1 caching.
func NewService(opts Options) (*Service, error) {
	if opts.Backend == nil {
		return nil, errors.New("analytics store backend is required")
	}
	ttl := opts.CacheTTL
	if ttl <= 0 {
		ttl = DefaultCacheTTL
	}
	svc := &Service{
		backend: opts.Backend,
		clock:   opts.Clock,
	}
	if opts.HotCache != nil {
		ns, err := opts.HotCache.Namespace(hotcache.Spec{
			Name:       CacheNamespaceName,
			MaxEntries: DefaultMaxEntries,
			DefaultTTL: ttl,
		})
		if err != nil {
			return nil, err
		}
		svc.cache = ns
	}
	return svc, nil
}

func (s *Service) normalizeEvent(ev api.Event) (api.Event, error) {
	ev.Category = strings.ToLower(strings.TrimSpace(ev.Category))
	ev.Metric = strings.ToLower(strings.TrimSpace(ev.Metric))
	ev.Dimension = strings.ToLower(strings.TrimSpace(ev.Dimension))
	if !api.ValidCategory(ev.Category) || ev.Metric == "" {
		return api.Event{}, api.ErrInvalidEvent
	}
	if ev.Value < 0 || ev.DurationSeconds < 0 {
		return api.Event{}, api.ErrInvalidEvent
	}
	if ev.OccurredAt.IsZero() {
		ev.OccurredAt = clock.Now(s.clock).UTC()
	} else {
		ev.OccurredAt = ev.OccurredAt.UTC()
	}
	if ev.DayKey == "" {
		ev.DayKey = ev.OccurredAt.Format(api.DayKeyLayout)
	}
	if !api.ValidDayKey(ev.DayKey) {
		return api.Event{}, api.ErrInvalidEvent
	}
	if ev.ActorHash != "" {
		ev.ActorHash = api.HashActor(ev.ActorHash)
	}
	if ev.Category == api.CategoryContentCreated {
		ev.IsCreator = true
	}
	if ev.Category == api.CategoryActivity && ev.Metric == api.MetricNewUser {
		ev.IsNewUser = true
	}
	return ev, nil
}

// RecordEvent persists one operational event and updates anonymized active-actor tracking when present.
func (s *Service) RecordEvent(ctx context.Context, event api.Event) error {
	_, err := s.RecordBatch(ctx, []api.Event{event})
	return err
}

// RecordBatch validates, anonymizes, and persists a batch of operational BI events.
func (s *Service) RecordBatch(ctx context.Context, events []api.Event) (int, error) {
	if len(events) == 0 {
		return 0, nil
	}
	normalized := make([]api.Event, 0, len(events))
	for _, ev := range events {
		norm, err := s.normalizeEvent(ev)
		if err != nil {
			return 0, err
		}
		normalized = append(normalized, norm)
	}
	if err := s.backend.InsertEvents(ctx, normalized); err != nil {
		return 0, err
	}
	for _, ev := range normalized {
		if ev.ActorHash == "" {
			continue
		}
		if err := s.backend.UpsertActiveActor(ctx, ev.DayKey, ev.ActorHash, ev.IsNewUser, ev.IsCreator, ev.OccurredAt); err != nil {
			return 0, err
		}
	}
	return len(normalized), nil
}

// RecordActiveActor deduplicates one anonymized active account for dayKey without storing raw PII.
func (s *Service) RecordActiveActor(ctx context.Context, dayKey, accountID string, isNewUser, isCreator bool) error {
	now := clock.Now(s.clock).UTC()
	if strings.TrimSpace(dayKey) == "" {
		dayKey = now.Format(api.DayKeyLayout)
	}
	if !api.ValidDayKey(dayKey) {
		return api.ErrInvalidDateRange
	}
	hash := api.HashActor(accountID)
	if hash == "" {
		return api.ErrInvalidEvent
	}
	return s.backend.UpsertActiveActor(ctx, dayKey, hash, isNewUser, isCreator, now)
}

func (s *Service) AggregateDayEvents(ctx context.Context, dayKey string, slaTargetSeconds int64) (api.DayEventAggregate, error) {
	return s.backend.AggregateDayEvents(ctx, dayKey, slaTargetSeconds)
}

func (s *Service) CountActiveActors(ctx context.Context, fromDay, toDay string) (int64, error) {
	return s.backend.CountActiveActors(ctx, fromDay, toDay)
}

func (s *Service) CountActiveCreators(ctx context.Context, dayKey string) (int64, error) {
	return s.backend.CountActiveCreators(ctx, dayKey)
}

func (s *Service) CountNewUsers(ctx context.Context, dayKey string) (int64, error) {
	return s.backend.CountNewUsers(ctx, dayKey)
}

func (s *Service) ComputeCohortRetention(ctx context.Context, cohortDay, d1Day, d7Day, d30Day string) (int64, int64, int64, int64, error) {
	return s.backend.ComputeCohortRetention(ctx, cohortDay, d1Day, d7Day, d30Day)
}

func (s *Service) SaveDailySnapshot(ctx context.Context, snap api.DailySnapshot) error {
	if err := s.backend.SaveDailySnapshot(ctx, snap); err != nil {
		return err
	}
	if s.cache != nil {
		s.cache.Purge()
	}
	return nil
}

func (s *Service) ListDailySnapshots(ctx context.Context, fromDay, toDay string) ([]api.DailySnapshot, error) {
	key := "daily:" + fromDay + ":" + toDay
	return hotcache.GetOrLoad(ctx, s.cache, key, func(loadCtx context.Context) ([]api.DailySnapshot, error) {
		return s.backend.ListDailySnapshots(loadCtx, fromDay, toDay)
	})
}

func (s *Service) SaveCohortSnapshot(ctx context.Context, snap api.CohortSnapshot) error {
	if err := s.backend.SaveCohortSnapshot(ctx, snap); err != nil {
		return err
	}
	if s.cache != nil {
		s.cache.Purge()
	}
	return nil
}

func (s *Service) ListCohortSnapshots(ctx context.Context, fromDay, toDay string) ([]api.CohortSnapshot, error) {
	key := "cohorts:" + fromDay + ":" + toDay
	return hotcache.GetOrLoad(ctx, s.cache, key, func(loadCtx context.Context) ([]api.CohortSnapshot, error) {
		return s.backend.ListCohortSnapshots(loadCtx, fromDay, toDay)
	})
}
