package store

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
)

type healthSampleDoc struct {
	ID            string    `store:"id"`
	Component     string    `store:"component"`
	Status        string    `store:"status"`
	LatencyMs     int64     `store:"latencyMs"`
	ProbeCode     string    `store:"probeCode"`
	SampledAt     int64     `store:"sampledAt"`
	SampledAtTime time.Time `store:"sampledAtTime"`
}

type incidentUpdateDoc struct {
	ID        string `store:"id"`
	Status    string `store:"status"`
	Message   string `store:"message"`
	CreatedAt int64  `store:"createdAt"`
	Author    string `store:"author"`
}

type statusIncidentDoc struct {
	ID                 string              `store:"id"`
	Title              string              `store:"title"`
	Severity           string              `store:"severity"`
	Status             string              `store:"status"`
	AffectedComponents []string            `store:"affectedComponents"`
	Updates            []incidentUpdateDoc `store:"updates"`
	StartedAt          int64               `store:"startedAt"`
	ResolvedAt         int64               `store:"resolvedAt"`
	CreatedAt          int64               `store:"createdAt"`
	UpdatedAt          int64               `store:"updatedAt"`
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

// PingDatabase measures a live datastore ping round-trip in milliseconds.
func (s *OperationsStore) PingDatabase(ctx context.Context) (int64, error) {
	if s == nil || s.Store == nil {
		return 0, api.ErrStorageUnavailable
	}
	start := time.Now()
	pingErr := s.Store.Ping(ctx)
	latencyMs := time.Since(start).Milliseconds()
	return latencyMs, pingErr
}

func (s *OperationsStore) RecordHealthSamples(ctx context.Context, samples []api.HealthSample) error {
	if len(samples) == 0 {
		return nil
	}
	col, err := s.col(colStatusHealthSamples)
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
	return col.InsertMany(ctx, docs, true)
}

func (s *OperationsStore) LatestSampleTimestamp(ctx context.Context, component string) (int64, error) {
	col, err := s.col(colStatusHealthSamples)
	if err != nil {
		return 0, err
	}
	var doc healthSampleDoc
	err = col.FindOne(
		ctx,
		datastore.Eq("component", strings.TrimSpace(component)),
		datastore.FindOneOptions{Sort: []datastore.SortField{datastore.Desc("sampledAt")}},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return doc.SampledAt, nil
}

func (s *OperationsStore) ListHealthSamplesSince(ctx context.Context, sinceMs int64) ([]api.HealthSample, error) {
	col, err := s.col(colStatusHealthSamples)
	if err != nil {
		return nil, err
	}
	var docs []healthSampleDoc
	err = col.Find(
		ctx,
		datastore.Gte("sampledAt", sinceMs),
		datastore.FindOptions{
			Sort: []datastore.SortField{
				datastore.Desc("sampledAt"),
				datastore.Desc("id"),
			},
		},
		&docs,
	)
	if err != nil {
		return nil, err
	}
	out := make([]api.HealthSample, 0, len(docs))
	for _, d := range docs {
		out = append(out, toHealthSampleModel(d))
	}
	return out, nil
}

func (s *OperationsStore) ListIncidents(ctx context.Context, q api.ListIncidentsQuery) ([]api.StatusIncident, int64, error) {
	col, err := s.col(colStatusIncidents)
	if err != nil {
		return nil, 0, err
	}
	filter := datastore.All()
	if q.ActiveOnly {
		filter = datastore.Ne("status", api.IncidentStatusResolved)
	} else if st := strings.TrimSpace(q.Status); st != "" {
		filter = datastore.Eq("status", st)
	}

	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePagination(q.Page, q.PageSize)
	var docs []statusIncidentDoc
	err = col.Find(ctx, filter, datastore.FindOptions{
		Sort: []datastore.SortField{
			datastore.Desc("startedAt"),
			datastore.Desc("id"),
		},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs)
	if err != nil {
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
	col, err := s.col(colStatusIncidents)
	if err != nil {
		return api.StatusIncident{}, err
	}
	if err := col.InsertOne(ctx, doc); err != nil {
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
	col, err := s.col(colStatusIncidents)
	if err != nil {
		return api.StatusIncident{}, err
	}
	var existing statusIncidentDoc
	if err := col.FindOne(ctx, datastore.Eq("id", incidentID), datastore.FindOneOptions{}, &existing); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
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

	_, err = col.UpdateOne(
		ctx,
		datastore.Eq("id", incidentID),
		datastore.NewMutation().
			Push("updates", up).
			Set("status", status).
			Set("resolvedAt", resolvedAt).
			Set("updatedAt", now),
		false,
	)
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
	col, err := s.col(colStatusIncidents)
	if err != nil {
		return api.StatusIncident{}, err
	}
	var existing statusIncidentDoc
	if err := col.FindOne(ctx, datastore.Eq("id", incidentID), datastore.FindOneOptions{}, &existing); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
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

	_, err = col.UpdateOne(
		ctx,
		datastore.Eq("id", incidentID),
		datastore.NewMutation().
			Set("title", merged.Title).
			Set("severity", merged.Severity).
			Set("status", merged.Status).
			Set("affectedComponents", merged.AffectedComponents).
			Set("resolvedAt", merged.ResolvedAt).
			Set("updatedAt", merged.UpdatedAt),
		false,
	)
	if err != nil {
		return api.StatusIncident{}, err
	}
	return merged, nil
}
