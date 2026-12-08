package store

import (
	"context"
	"maps"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/api"
)

// Backend abstracts raw durable persistence so caching, PII hashing, and rollup
// workflows can be tested deterministically without an external database.
type Backend interface {
	InsertEvents(ctx context.Context, events []api.Event) error
	UpsertActiveActor(ctx context.Context, dayKey, accountHash string, isNewUser, isCreator bool, seenAt time.Time) error
	AggregateDayEvents(ctx context.Context, dayKey string, slaTargetSeconds int64) (api.DayEventAggregate, error)
	CountActiveActors(ctx context.Context, fromDay, toDay string) (int64, error)
	CountActiveCreators(ctx context.Context, dayKey string) (int64, error)
	CountNewUsers(ctx context.Context, dayKey string) (int64, error)
	ComputeCohortRetention(ctx context.Context, cohortDay, d1Day, d7Day, d30Day string) (cohortSize, d1Retained, d7Retained, d30Retained int64, err error)
	SaveDailySnapshot(ctx context.Context, snap api.DailySnapshot) error
	ListDailySnapshots(ctx context.Context, fromDay, toDay string) ([]api.DailySnapshot, error)
	SaveCohortSnapshot(ctx context.Context, snap api.CohortSnapshot) error
	ListCohortSnapshots(ctx context.Context, fromDay, toDay string) ([]api.CohortSnapshot, error)
}

type eventDoc struct {
	DayKey          string    `store:"dayKey"`
	Category        string    `store:"category"`
	Metric          string    `store:"metric"`
	Dimension       string    `store:"dimension,omitempty"`
	ActorHash       string    `store:"actorHash,omitempty"`
	IsNewUser       bool      `store:"isNewUser,omitempty"`
	IsCreator       bool      `store:"isCreator,omitempty"`
	Value           int64     `store:"value"`
	DurationSeconds int64     `store:"durationSeconds,omitempty"`
	OccurredAt      time.Time `store:"occurredAt"`
}

type consumedDoc struct {
	Views int64 `store:"views"`
	Plays int64 `store:"plays"`
	Reads int64 `store:"reads"`
	Total int64 `store:"total"`
}

type dailyDoc struct {
	DayKey                  string           `store:"dayKey"`
	DAU                     int64            `store:"dau"`
	MAU                     int64            `store:"mau"`
	NewUsers                int64            `store:"newUsers"`
	ActiveCreators          int64            `store:"activeCreators"`
	ContentCreated          map[string]int64 `store:"contentCreated"`
	ContentCreatedTotal     int64            `store:"contentCreatedTotal"`
	ContentConsumed         consumedDoc      `store:"contentConsumed"`
	Interactions            int64            `store:"interactions"`
	ModerationBacklog       int64            `store:"moderationBacklog"`
	ModerationResolved      int64            `store:"moderationResolved"`
	ModerationAvgSLASeconds float64          `store:"moderationAvgSlaSeconds"`
	ModerationBreachedSLA   int64            `store:"moderationBreachedSla"`
	RevenueGrossCents       int64            `store:"revenueGrossCents"`
	CoinIssued              int64            `store:"coinIssued"`
	CoinSpent               int64            `store:"coinSpent"`
	CollectorCounters       map[string]int64 `store:"collectorCounters,omitempty"`
	ComputedAt              time.Time        `store:"computedAt"`
}

type cohortDoc struct {
	CohortDay   string    `store:"cohortDay"`
	CohortSize  int64     `store:"cohortSize"`
	D1Retained  int64     `store:"d1Retained"`
	D7Retained  int64     `store:"d7Retained"`
	D30Retained int64     `store:"d30Retained"`
	D1Rate      float64   `store:"d1Rate"`
	D7Rate      float64   `store:"d7Rate"`
	D30Rate     float64   `store:"d30Rate"`
	ComputedAt  time.Time `store:"computedAt"`
}

// DatabaseBackend implements Backend over contracts/infra/datastore.
type DatabaseBackend struct {
	store datastore.Store
}

// NewBackend constructs a durable Backend bound to store.
func NewBackend(store datastore.Store) *DatabaseBackend {
	return &DatabaseBackend{store: store}
}

func (m *DatabaseBackend) collection(name string) (datastore.Collection, error) {
	if m == nil || m.store == nil {
		return nil, api.ErrUnavailable
	}
	return m.store.Collection(name), nil
}

func (m *DatabaseBackend) InsertEvents(ctx context.Context, events []api.Event) error {
	if len(events) == 0 {
		return nil
	}
	col, err := m.collection(EventsCollection)
	if err != nil {
		return err
	}
	docs := make([]any, 0, len(events))
	for _, ev := range events {
		docs = append(docs, eventDoc{
			DayKey:          ev.DayKey,
			Category:        ev.Category,
			Metric:          ev.Metric,
			Dimension:       ev.Dimension,
			ActorHash:       ev.ActorHash,
			IsNewUser:       ev.IsNewUser,
			IsCreator:       ev.IsCreator,
			Value:           ev.Value,
			DurationSeconds: ev.DurationSeconds,
			OccurredAt:      ev.OccurredAt.UTC(),
		})
	}
	return col.InsertMany(ctx, docs, true)
}

func (m *DatabaseBackend) UpsertActiveActor(ctx context.Context, dayKey, accountHash string, isNewUser, isCreator bool, seenAt time.Time) error {
	col, err := m.collection(ActiveActorsCollection)
	if err != nil {
		return err
	}
	mut := datastore.NewMutation().
		Set("seenAt", seenAt.UTC()).
		SetOnInsert("dayKey", dayKey).
		SetOnInsert("accountHash", accountHash)
	if isNewUser {
		mut = mut.Set("isNewUser", true)
	} else {
		mut = mut.SetOnInsert("isNewUser", false)
	}
	if isCreator {
		mut = mut.Set("isCreator", true)
	} else {
		mut = mut.SetOnInsert("isCreator", false)
	}
	_, err = col.UpdateOne(
		ctx,
		datastore.And(datastore.Eq("dayKey", dayKey), datastore.Eq("accountHash", accountHash)),
		mut,
		true,
	)
	return err
}

func (m *DatabaseBackend) AggregateDayEvents(ctx context.Context, dayKey string, slaTargetSeconds int64) (api.DayEventAggregate, error) {
	col, err := m.collection(EventsCollection)
	if err != nil {
		return api.DayEventAggregate{}, err
	}
	var docs []eventDoc
	err = col.Find(
		ctx,
		datastore.Eq("dayKey", dayKey),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("occurredAt")}},
		&docs,
	)
	if err != nil {
		return api.DayEventAggregate{}, err
	}
	events := make([]api.Event, 0, len(docs))
	for _, doc := range docs {
		events = append(events, api.Event{
			DayKey:          doc.DayKey,
			Category:        doc.Category,
			Metric:          doc.Metric,
			Dimension:       doc.Dimension,
			ActorHash:       doc.ActorHash,
			IsNewUser:       doc.IsNewUser,
			IsCreator:       doc.IsCreator,
			Value:           doc.Value,
			DurationSeconds: doc.DurationSeconds,
			OccurredAt:      doc.OccurredAt.UTC(),
		})
	}
	return AggregateEventsSlice(events, slaTargetSeconds), nil
}

// AggregateEventsSlice folds an ordered slice of raw events for a single day into DayEventAggregate.
func AggregateEventsSlice(events []api.Event, slaTargetSeconds int64) api.DayEventAggregate {
	agg := api.DayEventAggregate{
		ContentCreated: map[string]int64{},
	}
	for _, ev := range events {
		val := ev.Value
		if val <= 0 && ev.Category != api.CategoryModeration {
			val = 1
		}
		cat := strings.ToLower(strings.TrimSpace(ev.Category))
		metric := strings.ToLower(strings.TrimSpace(ev.Metric))
		dim := strings.ToLower(strings.TrimSpace(ev.Dimension))

		switch cat {
		case api.CategoryActivity:
			if metric == api.MetricNewUser {
				agg.EventNewUsers += val
			}
		case api.CategoryContentCreated:
			genre := dim
			if genre == "" {
				genre = metric
			}
			if genre == "" {
				genre = "other"
			}
			agg.ContentCreated[genre] += val
			agg.ContentCreatedTotal += val
		case api.CategoryContentConsumed:
			switch metric {
			case api.MetricView, "views":
				agg.ContentConsumed.Views += val
			case api.MetricPlay, "plays":
				agg.ContentConsumed.Plays += val
			case api.MetricRead, "reads":
				agg.ContentConsumed.Reads += val
			}
			agg.ContentConsumed.Total += val
		case api.CategoryInteraction:
			agg.Interactions += val
		case api.CategoryModeration:
			switch metric {
			case api.MetricBacklogSnapshot, "backlog":
				agg.HasBacklogSnapshot = true
				agg.ModerationBacklog = max(ev.Value, 0)
			case api.MetricResolved:
				count := ev.Value
				if count <= 0 {
					count = 1
				}
				agg.ModerationResolved += count
				if ev.DurationSeconds > 0 {
					agg.ModerationTotalSLASecs += ev.DurationSeconds * count
					if slaTargetSeconds > 0 && ev.DurationSeconds > slaTargetSeconds {
						agg.ModerationBreachedSLA += count
					}
				}
			case api.MetricSLABreached:
				count := ev.Value
				if count <= 0 {
					count = 1
				}
				agg.ModerationBreachedSLA += count
			}
		case api.CategoryRevenue:
			switch metric {
			case api.MetricGrossCents:
				agg.RevenueGrossCents += max(ev.Value, 0)
			case api.MetricCoinIssued:
				agg.CoinIssued += max(ev.Value, 0)
			case api.MetricCoinSpent:
				agg.CoinSpent += max(ev.Value, 0)
			}
		}
	}
	return agg
}

func (m *DatabaseBackend) CountActiveActors(ctx context.Context, fromDay, toDay string) (int64, error) {
	col, err := m.collection(ActiveActorsCollection)
	if err != nil {
		return 0, err
	}
	if fromDay == toDay {
		return col.Count(ctx, datastore.Eq("dayKey", fromDay))
	}
	var rows []struct {
		AccountHash string `store:"accountHash"`
	}
	err = col.AggregateGroup(ctx, datastore.GroupQuery{
		Match:   datastore.And(datastore.Gte("dayKey", fromDay), datastore.Lte("dayKey", toDay)),
		GroupBy: []string{"accountHash"},
	}, &rows)
	if err != nil {
		return 0, err
	}
	return int64(len(rows)), nil
}

func (m *DatabaseBackend) CountActiveCreators(ctx context.Context, dayKey string) (int64, error) {
	col, err := m.collection(ActiveActorsCollection)
	if err != nil {
		return 0, err
	}
	return col.Count(ctx, datastore.And(datastore.Eq("dayKey", dayKey), datastore.Eq("isCreator", true)))
}

func (m *DatabaseBackend) CountNewUsers(ctx context.Context, dayKey string) (int64, error) {
	col, err := m.collection(ActiveActorsCollection)
	if err != nil {
		return 0, err
	}
	return col.Count(ctx, datastore.And(datastore.Eq("dayKey", dayKey), datastore.Eq("isNewUser", true)))
}

func (m *DatabaseBackend) ComputeCohortRetention(ctx context.Context, cohortDay, d1Day, d7Day, d30Day string) (int64, int64, int64, int64, error) {
	col, err := m.collection(ActiveActorsCollection)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	var cohortRows []struct {
		AccountHash string `store:"accountHash"`
	}
	err = col.AggregateGroup(ctx, datastore.GroupQuery{
		Match:   datastore.And(datastore.Eq("dayKey", cohortDay), datastore.Eq("isNewUser", true)),
		GroupBy: []string{"accountHash"},
	}, &cohortRows)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	if len(cohortRows) == 0 {
		return 0, 0, 0, 0, nil
	}
	cohortSet := make(map[string]struct{}, len(cohortRows))
	for _, r := range cohortRows {
		if r.AccountHash != "" {
			cohortSet[r.AccountHash] = struct{}{}
		}
	}
	cohortSize := int64(len(cohortSet))
	if cohortSize == 0 {
		return 0, 0, 0, 0, nil
	}

	var activityRows []struct {
		DayKey      string `store:"dayKey"`
		AccountHash string `store:"accountHash"`
	}
	err = col.AggregateGroup(ctx, datastore.GroupQuery{
		Match:   datastore.In("dayKey", []string{d1Day, d7Day, d30Day}),
		GroupBy: []string{"dayKey", "accountHash"},
	}, &activityRows)
	if err != nil {
		return 0, 0, 0, 0, err
	}

	var d1Retained, d7Retained, d30Retained int64
	for _, row := range activityRows {
		if _, ok := cohortSet[row.AccountHash]; !ok {
			continue
		}
		if row.DayKey == d1Day {
			d1Retained++
		}
		if row.DayKey == d7Day {
			d7Retained++
		}
		if row.DayKey == d30Day {
			d30Retained++
		}
	}
	return cohortSize, d1Retained, d7Retained, d30Retained, nil
}

func (m *DatabaseBackend) SaveDailySnapshot(ctx context.Context, snap api.DailySnapshot) error {
	col, err := m.collection(DailyCollection)
	if err != nil {
		return err
	}
	doc := dailyDoc{
		DayKey:                  snap.DayKey,
		DAU:                     snap.DAU,
		MAU:                     snap.MAU,
		NewUsers:                snap.NewUsers,
		ActiveCreators:          snap.ActiveCreators,
		ContentCreated:          cloneCounters(snap.ContentCreated),
		ContentCreatedTotal:     snap.ContentCreatedTotal,
		ContentConsumed:         consumedDoc(snap.ContentConsumed),
		Interactions:            snap.Interactions,
		ModerationBacklog:       snap.ModerationBacklog,
		ModerationResolved:      snap.ModerationResolved,
		ModerationAvgSLASeconds: snap.ModerationAvgSLASeconds,
		ModerationBreachedSLA:   snap.ModerationBreachedSLA,
		RevenueGrossCents:       snap.RevenueGrossCents,
		CoinIssued:              snap.CoinIssued,
		CoinSpent:               snap.CoinSpent,
		CollectorCounters:       cloneCounters(snap.CollectorCounters),
		ComputedAt:              snap.ComputedAt.UTC(),
	}
	_, err = col.ReplaceOne(ctx, datastore.Eq("dayKey", snap.DayKey), doc, true)
	return err
}

func (m *DatabaseBackend) ListDailySnapshots(ctx context.Context, fromDay, toDay string) ([]api.DailySnapshot, error) {
	col, err := m.collection(DailyCollection)
	if err != nil {
		return nil, err
	}
	var docs []dailyDoc
	err = col.Find(
		ctx,
		datastore.And(datastore.Gte("dayKey", fromDay), datastore.Lte("dayKey", toDay)),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("dayKey")}},
		&docs,
	)
	if err != nil {
		return nil, err
	}
	out := make([]api.DailySnapshot, 0, len(docs))
	for _, d := range docs {
		out = append(out, api.DailySnapshot{
			DayKey:                  d.DayKey,
			DAU:                     d.DAU,
			MAU:                     d.MAU,
			NewUsers:                d.NewUsers,
			ActiveCreators:          d.ActiveCreators,
			ContentCreated:          cloneCounters(d.ContentCreated),
			ContentCreatedTotal:     d.ContentCreatedTotal,
			ContentConsumed:         api.ContentConsumedBreakdown(d.ContentConsumed),
			Interactions:            d.Interactions,
			ModerationBacklog:       d.ModerationBacklog,
			ModerationResolved:      d.ModerationResolved,
			ModerationAvgSLASeconds: d.ModerationAvgSLASeconds,
			ModerationBreachedSLA:   d.ModerationBreachedSLA,
			RevenueGrossCents:       d.RevenueGrossCents,
			CoinIssued:              d.CoinIssued,
			CoinSpent:               d.CoinSpent,
			CollectorCounters:       cloneCounters(d.CollectorCounters),
			ComputedAt:              d.ComputedAt.UTC(),
		})
	}
	return out, nil
}

func (m *DatabaseBackend) SaveCohortSnapshot(ctx context.Context, snap api.CohortSnapshot) error {
	col, err := m.collection(CohortsCollection)
	if err != nil {
		return err
	}
	doc := cohortDoc{
		CohortDay:   snap.CohortDay,
		CohortSize:  snap.CohortSize,
		D1Retained:  snap.D1Retained,
		D7Retained:  snap.D7Retained,
		D30Retained: snap.D30Retained,
		D1Rate:      snap.D1Rate,
		D7Rate:      snap.D7Rate,
		D30Rate:     snap.D30Rate,
		ComputedAt:  snap.ComputedAt.UTC(),
	}
	_, err = col.ReplaceOne(ctx, datastore.Eq("cohortDay", snap.CohortDay), doc, true)
	return err
}

func (m *DatabaseBackend) ListCohortSnapshots(ctx context.Context, fromDay, toDay string) ([]api.CohortSnapshot, error) {
	col, err := m.collection(CohortsCollection)
	if err != nil {
		return nil, err
	}
	var docs []cohortDoc
	err = col.Find(
		ctx,
		datastore.And(datastore.Gte("cohortDay", fromDay), datastore.Lte("cohortDay", toDay)),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("cohortDay")}},
		&docs,
	)
	if err != nil {
		return nil, err
	}
	out := make([]api.CohortSnapshot, 0, len(docs))
	for _, d := range docs {
		out = append(out, api.CohortSnapshot{
			CohortDay:   d.CohortDay,
			CohortSize:  d.CohortSize,
			D1Retained:  d.D1Retained,
			D7Retained:  d.D7Retained,
			D30Retained: d.D30Retained,
			D1Rate:      d.D1Rate,
			D7Rate:      d.D7Rate,
			D30Rate:     d.D30Rate,
			ComputedAt:  d.ComputedAt.UTC(),
		})
	}
	return out, nil
}

func cloneCounters(in map[string]int64) map[string]int64 {
	if len(in) == 0 {
		return map[string]int64{}
	}
	return maps.Clone(in)
}
