package store

import (
	"context"
	"maps"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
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
	DayKey          string    `bson:"dayKey"`
	Category        string    `bson:"category"`
	Metric          string    `bson:"metric"`
	Dimension       string    `bson:"dimension,omitempty"`
	ActorHash       string    `bson:"actorHash,omitempty"`
	IsNewUser       bool      `bson:"isNewUser,omitempty"`
	IsCreator       bool      `bson:"isCreator,omitempty"`
	Value           int64     `bson:"value"`
	DurationSeconds int64     `bson:"durationSeconds,omitempty"`
	OccurredAt      time.Time `bson:"occurredAt"`
}

type consumedDoc struct {
	Views int64 `bson:"views"`
	Plays int64 `bson:"plays"`
	Reads int64 `bson:"reads"`
	Total int64 `bson:"total"`
}

type dailyDoc struct {
	DayKey                  string           `bson:"dayKey"`
	DAU                     int64            `bson:"dau"`
	MAU                     int64            `bson:"mau"`
	NewUsers                int64            `bson:"newUsers"`
	ActiveCreators          int64            `bson:"activeCreators"`
	ContentCreated          map[string]int64 `bson:"contentCreated"`
	ContentCreatedTotal     int64            `bson:"contentCreatedTotal"`
	ContentConsumed         consumedDoc      `bson:"contentConsumed"`
	Interactions            int64            `bson:"interactions"`
	ModerationBacklog       int64            `bson:"moderationBacklog"`
	ModerationResolved      int64            `bson:"moderationResolved"`
	ModerationAvgSLASeconds float64          `bson:"moderationAvgSlaSeconds"`
	ModerationBreachedSLA   int64            `bson:"moderationBreachedSla"`
	RevenueGrossCents       int64            `bson:"revenueGrossCents"`
	CoinIssued              int64            `bson:"coinIssued"`
	CoinSpent               int64            `bson:"coinSpent"`
	CollectorCounters       map[string]int64 `bson:"collectorCounters,omitempty"`
	ComputedAt              time.Time        `bson:"computedAt"`
}

type cohortDoc struct {
	CohortDay   string    `bson:"cohortDay"`
	CohortSize  int64     `bson:"cohortSize"`
	D1Retained  int64     `bson:"d1Retained"`
	D7Retained  int64     `bson:"d7Retained"`
	D30Retained int64     `bson:"d30Retained"`
	D1Rate      float64   `bson:"d1Rate"`
	D7Rate      float64   `bson:"d7Rate"`
	D30Rate     float64   `bson:"d30Rate"`
	ComputedAt  time.Time `bson:"computedAt"`
}

// DatabaseBackend implements Backend over the host's MongoDB connection.
type DatabaseBackend struct {
	conn docconn.Connection
}

// NewBackend constructs a durable Backend bound to conn.
func NewBackend(conn docconn.Connection) *DatabaseBackend {
	return &DatabaseBackend{conn: conn}
}

func (m *DatabaseBackend) database() (*mongo.Database, error) {
	if m == nil || m.conn == nil {
		return nil, api.ErrUnavailable
	}
	db := docconn.Database(m.conn)
	if db == nil {
		return nil, api.ErrUnavailable
	}
	return db, nil
}

func (m *DatabaseBackend) InsertEvents(ctx context.Context, events []api.Event) error {
	if len(events) == 0 {
		return nil
	}
	db, err := m.database()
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
	_, err = db.Collection(EventsCollection).InsertMany(ctx, docs)
	return err
}

func (m *DatabaseBackend) UpsertActiveActor(ctx context.Context, dayKey, accountHash string, isNewUser, isCreator bool, seenAt time.Time) error {
	db, err := m.database()
	if err != nil {
		return err
	}
	setFields := bson.M{"seenAt": seenAt.UTC()}
	setOnInsert := bson.M{
		"dayKey":      dayKey,
		"accountHash": accountHash,
	}
	if isNewUser {
		setFields["isNewUser"] = true
	} else {
		setOnInsert["isNewUser"] = false
	}
	if isCreator {
		setFields["isCreator"] = true
	} else {
		setOnInsert["isCreator"] = false
	}
	_, err = db.Collection(ActiveActorsCollection).UpdateOne(
		ctx,
		bson.M{"dayKey": dayKey, "accountHash": accountHash},
		bson.M{
			"$set":         setFields,
			"$setOnInsert": setOnInsert,
		},
		options.UpdateOne().SetUpsert(true),
	)
	return err
}

func (m *DatabaseBackend) AggregateDayEvents(ctx context.Context, dayKey string, slaTargetSeconds int64) (api.DayEventAggregate, error) {
	db, err := m.database()
	if err != nil {
		return api.DayEventAggregate{}, err
	}
	findOpts := options.Find().SetSort(bson.D{{Key: "occurredAt", Value: 1}})
	cursor, err := db.Collection(EventsCollection).Find(ctx, bson.M{"dayKey": dayKey}, findOpts)
	if err != nil {
		return api.DayEventAggregate{}, err
	}
	defer func() {
		// Cursor close after aggregation read; caller already holds result or primary query error.
		_ = cursor.Close(context.WithoutCancel(ctx))
	}()

	var events []api.Event
	for cursor.Next(ctx) {
		var doc eventDoc
		if err := cursor.Decode(&doc); err != nil {
			return api.DayEventAggregate{}, err
		}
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
	if err := cursor.Err(); err != nil {
		return api.DayEventAggregate{}, err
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
	db, err := m.database()
	if err != nil {
		return 0, err
	}
	coll := db.Collection(ActiveActorsCollection)
	if fromDay == toDay {
		return coll.CountDocuments(ctx, bson.M{"dayKey": fromDay})
	}
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"dayKey": bson.M{"$gte": fromDay, "$lte": toDay}}}},
		{{Key: "$group", Value: bson.M{"_id": "$accountHash"}}},
		{{Key: "$count", Value: "total"}},
	}
	cursor, err := coll.Aggregate(ctx, pipeline)
	if err != nil {
		return 0, err
	}
	defer func() {
		// Cursor close after distinct-actor count; caller already holds decoded count or error.
		_ = cursor.Close(context.WithoutCancel(ctx))
	}()
	var rows []struct {
		Total int64 `bson:"total"`
	}
	if err := cursor.All(ctx, &rows); err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return rows[0].Total, nil
}

func (m *DatabaseBackend) CountActiveCreators(ctx context.Context, dayKey string) (int64, error) {
	db, err := m.database()
	if err != nil {
		return 0, err
	}
	return db.Collection(ActiveActorsCollection).CountDocuments(ctx, bson.M{
		"dayKey":    dayKey,
		"isCreator": true,
	})
}

func (m *DatabaseBackend) CountNewUsers(ctx context.Context, dayKey string) (int64, error) {
	db, err := m.database()
	if err != nil {
		return 0, err
	}
	return db.Collection(ActiveActorsCollection).CountDocuments(ctx, bson.M{
		"dayKey":    dayKey,
		"isNewUser": true,
	})
}

func (m *DatabaseBackend) ComputeCohortRetention(ctx context.Context, cohortDay, d1Day, d7Day, d30Day string) (int64, int64, int64, int64, error) {
	db, err := m.database()
	if err != nil {
		return 0, 0, 0, 0, err
	}
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"dayKey": bson.M{"$in": []string{cohortDay, d1Day, d7Day, d30Day}}}}},
		{{Key: "$group", Value: bson.M{
			"_id": "$accountHash",
			"inCohort": bson.M{"$max": bson.M{"$cond": bson.A{
				bson.M{"$and": bson.A{
					bson.M{"$eq": bson.A{"$dayKey", cohortDay}},
					bson.M{"$eq": bson.A{"$isNewUser", true}},
				}},
				1,
				0,
			}}},
			"inD1":  bson.M{"$max": bson.M{"$cond": bson.A{bson.M{"$eq": bson.A{"$dayKey", d1Day}}, 1, 0}}},
			"inD7":  bson.M{"$max": bson.M{"$cond": bson.A{bson.M{"$eq": bson.A{"$dayKey", d7Day}}, 1, 0}}},
			"inD30": bson.M{"$max": bson.M{"$cond": bson.A{bson.M{"$eq": bson.A{"$dayKey", d30Day}}, 1, 0}}},
		}}},
		{{Key: "$match", Value: bson.M{"inCohort": 1}}},
		{{Key: "$group", Value: bson.M{
			"_id":         nil,
			"cohortSize":  bson.M{"$sum": 1},
			"d1Retained":  bson.M{"$sum": "$inD1"},
			"d7Retained":  bson.M{"$sum": "$inD7"},
			"d30Retained": bson.M{"$sum": "$inD30"},
		}}},
	}
	cursor, err := db.Collection(ActiveActorsCollection).Aggregate(ctx, pipeline)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	defer func() {
		// Cursor close after cohort intersection aggregation; caller already holds result or error.
		_ = cursor.Close(context.WithoutCancel(ctx))
	}()
	var rows []struct {
		CohortSize  int64 `bson:"cohortSize"`
		D1Retained  int64 `bson:"d1Retained"`
		D7Retained  int64 `bson:"d7Retained"`
		D30Retained int64 `bson:"d30Retained"`
	}
	if err := cursor.All(ctx, &rows); err != nil {
		return 0, 0, 0, 0, err
	}
	if len(rows) == 0 {
		return 0, 0, 0, 0, nil
	}
	return rows[0].CohortSize, rows[0].D1Retained, rows[0].D7Retained, rows[0].D30Retained, nil
}

func (m *DatabaseBackend) SaveDailySnapshot(ctx context.Context, snap api.DailySnapshot) error {
	db, err := m.database()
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
	_, err = db.Collection(DailyCollection).ReplaceOne(
		ctx,
		bson.M{"dayKey": snap.DayKey},
		doc,
		options.Replace().SetUpsert(true),
	)
	return err
}

func (m *DatabaseBackend) ListDailySnapshots(ctx context.Context, fromDay, toDay string) ([]api.DailySnapshot, error) {
	db, err := m.database()
	if err != nil {
		return nil, err
	}
	findOpts := options.Find().SetSort(bson.D{{Key: "dayKey", Value: 1}})
	cursor, err := db.Collection(DailyCollection).Find(
		ctx,
		bson.M{"dayKey": bson.M{"$gte": fromDay, "$lte": toDay}},
		findOpts,
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close after listing daily BI snapshots; caller already holds decoded slice or error.
		_ = cursor.Close(context.WithoutCancel(ctx))
	}()

	var docs []dailyDoc
	if err := cursor.All(ctx, &docs); err != nil {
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
	db, err := m.database()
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
	_, err = db.Collection(CohortsCollection).ReplaceOne(
		ctx,
		bson.M{"cohortDay": snap.CohortDay},
		doc,
		options.Replace().SetUpsert(true),
	)
	return err
}

func (m *DatabaseBackend) ListCohortSnapshots(ctx context.Context, fromDay, toDay string) ([]api.CohortSnapshot, error) {
	db, err := m.database()
	if err != nil {
		return nil, err
	}
	findOpts := options.Find().SetSort(bson.D{{Key: "cohortDay", Value: 1}})
	cursor, err := db.Collection(CohortsCollection).Find(
		ctx,
		bson.M{"cohortDay": bson.M{"$gte": fromDay, "$lte": toDay}},
		findOpts,
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close after listing cohort snapshots; caller already holds decoded slice or error.
		_ = cursor.Close(context.WithoutCancel(ctx))
	}()

	var docs []cohortDoc
	if err := cursor.All(ctx, &docs); err != nil {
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
