package store

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type healthSampleDoc struct {
	ID            string    `bson:"id"`
	Component     string    `bson:"component"`
	Status        string    `bson:"status"`
	LatencyMs     int64     `bson:"latencyMs"`
	ProbeCode     string    `bson:"probeCode"`
	SampledAt     int64     `bson:"sampledAt"`
	SampledAtTime time.Time `bson:"sampledAtTime"`
}

type incidentUpdateDoc struct {
	ID        string `bson:"id"`
	Status    string `bson:"status"`
	Message   string `bson:"message"`
	CreatedAt int64  `bson:"createdAt"`
	Author    string `bson:"author"`
}

type statusIncidentDoc struct {
	ID                 string              `bson:"id"`
	Title              string              `bson:"title"`
	Severity           string              `bson:"severity"`
	Status             string              `bson:"status"`
	AffectedComponents []string            `bson:"affectedComponents"`
	Updates            []incidentUpdateDoc `bson:"updates"`
	StartedAt          int64               `bson:"startedAt"`
	ResolvedAt         int64               `bson:"resolvedAt"`
	CreatedAt          int64               `bson:"createdAt"`
	UpdatedAt          int64               `bson:"updatedAt"`
}

func toHealthSampleModel(d healthSampleDoc) api.HealthSample {
	return api.HealthSample{
		ID:        d.ID,
		Component: d.Component,
		Status:    d.Status,
		LatencyMs: d.LatencyMs,
		ProbeCode: d.ProbeCode,
		SampledAt: d.SampledAt,
	}
}

func toStatusIncidentModel(d statusIncidentDoc) api.StatusIncident {
	comps := d.AffectedComponents
	if comps == nil {
		comps = []string{}
	}
	updates := make([]api.IncidentUpdate, 0, len(d.Updates))
	for _, u := range d.Updates {
		updates = append(updates, api.IncidentUpdate{
			ID:        u.ID,
			Status:    u.Status,
			Message:   u.Message,
			CreatedAt: u.CreatedAt,
			Author:    u.Author,
		})
	}
	return api.StatusIncident{
		ID:                 d.ID,
		Title:              d.Title,
		Severity:           d.Severity,
		Status:             d.Status,
		AffectedComponents: comps,
		Updates:            updates,
		StartedAt:          d.StartedAt,
		ResolvedAt:         d.ResolvedAt,
		CreatedAt:          d.CreatedAt,
		UpdatedAt:          d.UpdatedAt,
	}
}

func normalizeAffectedComponents(comps []string) ([]string, bool) {
	if len(comps) == 0 {
		return nil, false
	}
	seen := make(map[string]bool, len(comps))
	out := make([]string, 0, len(comps))
	for _, raw := range comps {
		c := api.NormalizeSlug(raw)
		if !api.ValidComponent(c, true) {
			return nil, false
		}
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out, len(out) > 0
}

// PingDatabase measures a live primary database ping round-trip in milliseconds.
func (s *OperationsStore) PingDatabase(ctx context.Context) (int64, error) {
	db, err := s.database()
	if err != nil {
		return 0, err
	}
	start := time.Now()
	pingErr := db.Client().Ping(ctx, readpref.Primary())
	latencyMs := time.Since(start).Milliseconds()
	return latencyMs, pingErr
}

func (s *OperationsStore) RecordHealthSamples(ctx context.Context, samples []api.HealthSample) error {
	if len(samples) == 0 {
		return nil
	}
	col, err := s.colPrimary(colStatusHealthSamples)
	if err != nil {
		return err
	}
	docs := make([]any, 0, len(samples))
	for _, item := range samples {
		now := s.nowMilli(item.SampledAt)
		id := strings.TrimSpace(item.ID)
		if id == "" {
			var idErr error
			id, idErr = newID(now)
			if idErr != nil {
				return idErr
			}
		}
		docs = append(docs, healthSampleDoc{
			ID:            id,
			Component:     item.Component,
			Status:        item.Status,
			LatencyMs:     item.LatencyMs,
			ProbeCode:     item.ProbeCode,
			SampledAt:     now,
			SampledAtTime: time.UnixMilli(now).UTC(),
		})
	}
	_, err = col.InsertMany(ctx, docs)
	return err
}

func (s *OperationsStore) LatestSampleTimestamp(ctx context.Context, component string) (int64, error) {
	col, err := s.colRead(colStatusHealthSamples)
	if err != nil {
		return 0, err
	}
	var doc healthSampleDoc
	err = col.FindOne(ctx, bson.M{"component": strings.TrimSpace(component)}, options.FindOne().SetSort(bson.D{
		{Key: "sampledAt", Value: -1},
	})).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return doc.SampledAt, nil
}

func (s *OperationsStore) ListHealthSamplesSince(ctx context.Context, sinceMs int64) ([]api.HealthSample, error) {
	col, err := s.colRead(colStatusHealthSamples)
	if err != nil {
		return nil, err
	}
	cur, err := col.Find(ctx, bson.M{"sampledAt": bson.M{"$gte": sinceMs}}, options.Find().SetSort(bson.D{
		{Key: "sampledAt", Value: -1},
		{Key: "id", Value: -1},
	}))
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = cur.Close(ctx) // Cursor decoding finished; releasing server cursor preserves health samples slice.
	}()

	var docs []healthSampleDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.HealthSample, 0, len(docs))
	for _, d := range docs {
		out = append(out, toHealthSampleModel(d))
	}
	return out, nil
}

func (s *OperationsStore) ListIncidents(ctx context.Context, q api.ListIncidentsQuery) ([]api.StatusIncident, int64, error) {
	col, err := s.colRead(colStatusIncidents)
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{}
	if q.ActiveOnly {
		filter["status"] = bson.M{"$ne": api.IncidentStatusResolved}
	} else if st := strings.TrimSpace(q.Status); st != "" {
		filter["status"] = st
	}

	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePagination(q.Page, q.PageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{
			{Key: "startedAt", Value: -1},
			{Key: "id", Value: -1},
		}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = cur.Close(ctx) // Cursor decoding finished; releasing server cursor preserves incidents slice.
	}()

	var docs []statusIncidentDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.StatusIncident, 0, len(docs))
	for _, d := range docs {
		out = append(out, toStatusIncidentModel(d))
	}
	return out, total, nil
}

func (s *OperationsStore) CreateIncident(ctx context.Context, in api.CreateIncidentInput) (api.StatusIncident, error) {
	title := strings.TrimSpace(in.Title)
	severity := api.NormalizeSlug(in.Severity)
	status := api.NormalizeSlug(in.Status)
	if status == "" {
		status = api.IncidentStatusInvestigating
	}
	msg := strings.TrimSpace(in.Message)
	comps, ok := normalizeAffectedComponents(in.AffectedComponents)
	if title == "" || utf8.RuneCountInString(title) > api.MaxTitleRunes || !api.ValidIncidentSeverity(severity) || !api.ValidIncidentStatus(status) || !ok {
		return api.StatusIncident{}, api.ErrInvalidInput
	}
	if utf8.RuneCountInString(msg) > api.MaxIncidentUpdateMsg {
		return api.StatusIncident{}, api.ErrInvalidInput
	}

	now := s.nowMilli(in.Now)
	startedAt := in.StartedAt
	if startedAt <= 0 {
		startedAt = now
	}
	var resolvedAt int64
	if status == api.IncidentStatusResolved {
		resolvedAt = now
	}
	id, err := newID(now)
	if err != nil {
		return api.StatusIncident{}, err
	}

	updates := make([]incidentUpdateDoc, 0, 1)
	if msg != "" {
		upID, upErr := newID(now)
		if upErr != nil {
			return api.StatusIncident{}, upErr
		}
		updates = append(updates, incidentUpdateDoc{
			ID:        upID,
			Status:    status,
			Message:   msg,
			CreatedAt: now,
			Author:    strings.TrimSpace(in.Author),
		})
	}

	doc := statusIncidentDoc{
		ID:                 id,
		Title:              title,
		Severity:           severity,
		Status:             status,
		AffectedComponents: comps,
		Updates:            updates,
		StartedAt:          startedAt,
		ResolvedAt:         resolvedAt,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	col, err := s.colPrimary(colStatusIncidents)
	if err != nil {
		return api.StatusIncident{}, err
	}
	if _, err := col.InsertOne(ctx, doc); err != nil {
		return api.StatusIncident{}, err
	}
	return toStatusIncidentModel(doc), nil
}

func (s *OperationsStore) AddIncidentUpdate(ctx context.Context, in api.AddIncidentUpdateInput) (api.StatusIncident, error) {
	incidentID := strings.TrimSpace(in.IncidentID)
	status := api.NormalizeSlug(in.Status)
	msg := strings.TrimSpace(in.Message)
	if incidentID == "" {
		return api.StatusIncident{}, api.ErrIncidentNotFound
	}
	if !api.ValidIncidentStatus(status) || msg == "" || utf8.RuneCountInString(msg) > api.MaxIncidentUpdateMsg {
		return api.StatusIncident{}, api.ErrInvalidInput
	}
	now := s.nowMilli(in.Now)
	col, err := s.colPrimary(colStatusIncidents)
	if err != nil {
		return api.StatusIncident{}, err
	}
	var existing statusIncidentDoc
	if err := col.FindOne(ctx, bson.M{"id": incidentID}).Decode(&existing); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.StatusIncident{}, api.ErrIncidentNotFound
		}
		return api.StatusIncident{}, err
	}

	upID, err := newID(now)
	if err != nil {
		return api.StatusIncident{}, err
	}
	up := incidentUpdateDoc{
		ID:        upID,
		Status:    status,
		Message:   msg,
		CreatedAt: now,
		Author:    strings.TrimSpace(in.Author),
	}
	resolvedAt := existing.ResolvedAt
	if status == api.IncidentStatusResolved {
		if resolvedAt <= 0 {
			resolvedAt = now
		}
	} else {
		resolvedAt = 0
	}

	_, err = col.UpdateOne(ctx, bson.M{"id": incidentID}, bson.M{
		"$push": bson.M{"updates": up},
		"$set": bson.M{
			"status":     status,
			"resolvedAt": resolvedAt,
			"updatedAt":  now,
		},
	})
	if err != nil {
		return api.StatusIncident{}, err
	}
	existing.Updates = append(existing.Updates, up)
	existing.Status = status
	existing.ResolvedAt = resolvedAt
	existing.UpdatedAt = now
	return toStatusIncidentModel(existing), nil
}

func (s *OperationsStore) UpdateIncident(ctx context.Context, incidentID string, patch api.UpdateIncidentPatch) (api.StatusIncident, error) {
	incidentID = strings.TrimSpace(incidentID)
	if incidentID == "" {
		return api.StatusIncident{}, api.ErrIncidentNotFound
	}
	col, err := s.colPrimary(colStatusIncidents)
	if err != nil {
		return api.StatusIncident{}, err
	}
	var existing statusIncidentDoc
	if err := col.FindOne(ctx, bson.M{"id": incidentID}).Decode(&existing); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.StatusIncident{}, api.ErrIncidentNotFound
		}
		return api.StatusIncident{}, err
	}

	merged := toStatusIncidentModel(existing)
	if patch.Title != nil {
		title := strings.TrimSpace(*patch.Title)
		if title == "" || utf8.RuneCountInString(title) > api.MaxTitleRunes {
			return api.StatusIncident{}, api.ErrInvalidInput
		}
		merged.Title = title
	}
	if patch.Severity != nil {
		sev := api.NormalizeSlug(*patch.Severity)
		if !api.ValidIncidentSeverity(sev) {
			return api.StatusIncident{}, api.ErrInvalidInput
		}
		merged.Severity = sev
	}
	if patch.Status != nil {
		st := api.NormalizeSlug(*patch.Status)
		if !api.ValidIncidentStatus(st) {
			return api.StatusIncident{}, api.ErrInvalidInput
		}
		merged.Status = st
	}
	if patch.ComponentsSet {
		comps, ok := normalizeAffectedComponents(patch.AffectedComponents)
		if !ok {
			return api.StatusIncident{}, api.ErrInvalidInput
		}
		merged.AffectedComponents = comps
	}
	now := s.nowMilli(patch.UpdatedAt)
	merged.UpdatedAt = now
	if merged.Status == api.IncidentStatusResolved {
		if merged.ResolvedAt <= 0 {
			merged.ResolvedAt = now
		}
	} else {
		merged.ResolvedAt = 0
	}

	_, err = col.UpdateOne(ctx, bson.M{"id": incidentID}, bson.M{
		"$set": bson.M{
			"title":              merged.Title,
			"severity":           merged.Severity,
			"status":             merged.Status,
			"affectedComponents": merged.AffectedComponents,
			"resolvedAt":         merged.ResolvedAt,
			"updatedAt":          merged.UpdatedAt,
		},
	})
	if err != nil {
		return api.StatusIncident{}, err
	}
	return merged, nil
}
