package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
)

func normalizeMetricDate(raw string, nowMillis int64) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed != "" {
		if _, err := time.Parse("2006-01-02", trimmed); err == nil {
			return trimmed
		}
	}
	return time.UnixMilli(nowMillis).UTC().Format("2006-01-02")
}

func normalizeTrafficSource(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "feed", "search", "ranking", "related", "external", "direct":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return ""
	}
}

func normalizeDevice(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "web", "ios", "android", "tv", "other":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return ""
	}
}

func normalizeRetentionBucket(pct int) int {
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return (pct / 10) * 10
}

func sanitizeTagKey(tag string) string {
	cleaned := strings.TrimSpace(tag)
	cleaned = strings.ReplaceAll(cleaned, ".", "_")
	cleaned = strings.ReplaceAll(cleaned, "$", "_")
	return cleaned
}

func (s *StudioStore) IngestAnalyticsEvent(ctx context.Context, in api.AnalyticsEventInput) error {
	authorID := strings.TrimSpace(in.AuthorAccountID)
	if authorID == "" {
		return api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return err
	}
	now := s.nowMillis(in.Now)
	date := normalizeMetricDate(in.Date, now)

	metricMut := datastore.NewMutation().
		Set("updatedAt", now).
		SetOnInsert("authorAccountId", authorID).
		SetOnInsert("date", date)
	hasMetricInc := false
	if in.NewFollowers != 0 {
		metricMut = metricMut.Inc("newFollowers", in.NewFollowers)
		hasMetricInc = true
	}
	if in.Unfollowers != 0 {
		metricMut = metricMut.Inc("unfollowers", in.Unfollowers)
		hasMetricInc = true
	}
	if in.Impressions != 0 {
		metricMut = metricMut.Inc("impressions", in.Impressions)
		hasMetricInc = true
	}
	if in.Views != 0 {
		metricMut = metricMut.Inc("views", in.Views)
		hasMetricInc = true
	}
	if in.Reads != 0 {
		metricMut = metricMut.Inc("reads", in.Reads)
		hasMetricInc = true
	}
	if in.Likes != 0 {
		metricMut = metricMut.Inc("likes", in.Likes)
		hasMetricInc = true
	}
	if in.Coins != 0 {
		metricMut = metricMut.Inc("coins", in.Coins)
		hasMetricInc = true
	}
	if in.Favorites != 0 {
		metricMut = metricMut.Inc("favorites", in.Favorites)
		hasMetricInc = true
	}
	if in.Reposts != 0 {
		metricMut = metricMut.Inc("reposts", in.Reposts)
		hasMetricInc = true
	}
	if in.Comments != 0 {
		metricMut = metricMut.Inc("comments", in.Comments)
		hasMetricInc = true
	}
	if hasMetricInc {
		if _, err := ds.Collection(colDailyMetrics).UpdateOne(
			ctx,
			datastore.And(datastore.Eq("authorAccountId", authorID), datastore.Eq("date", date)),
			metricMut,
			true,
		); err != nil {
			return err
		}
	}

	if strings.TrimSpace(in.WorkKind) != "" && strings.TrimSpace(in.WorkRef) != "" {
		clicks := int64(0)
		if in.WatchClicked {
			clicks = 1
		}
		if in.Impressions > 0 || clicks > 0 || in.RetentionBucket != nil || normalizeTrafficSource(in.TrafficSource) != "" {
			if _, err := s.RecordWorkTelemetry(ctx, api.WorkTelemetryInput{
				AuthorAccountID: authorID,
				WorkKind:        in.WorkKind,
				WorkRef:         in.WorkRef,
				Impressions:     in.Impressions,
				Clicks:          clicks,
				RetentionBucket: in.RetentionBucket,
				TrafficSource:   in.TrafficSource,
				Now:             now,
			}); err != nil {
				return err
			}
		}
	}

	// Update strictly anonymous audience demographic buckets (zero PII).
	audMut := datastore.NewMutation().
		Set("updatedAt", now).
		SetOnInsert("authorAccountId", authorID).
		SetOnInsert("date", date)
	hasAudInc := false
	dev := normalizeDevice(in.Device)
	if dev != "" {
		audMut = audMut.Inc("devices."+dev, int64(1))
		hasAudInc = true
	}
	hasActiveHour := in.ActiveHour != nil && *in.ActiveHour >= 0 && *in.ActiveHour <= 23
	if hasActiveHour {
		audMut = audMut.Inc("activeHours."+strconv.Itoa(*in.ActiveHour), int64(1))
		hasAudInc = true
	}
	if in.IsReturning != nil {
		if *in.IsReturning {
			audMut = audMut.Inc("returningViewers", int64(1))
		} else {
			audMut = audMut.Inc("newViewers", int64(1))
		}
		hasAudInc = true
	}
	tagKeys := make([]string, 0, len(in.InterestTags))
	seenTags := make(map[string]struct{}, len(in.InterestTags))
	allTagPathsValid := true
	for _, rawTag := range in.InterestTags {
		key := sanitizeTagKey(rawTag)
		if key == "" {
			continue
		}
		if _, dup := seenTags[key]; dup {
			continue
		}
		seenTags[key] = struct{}{}
		tagKeys = append(tagKeys, key)
		if datastore.ValidateFieldPath("interestTags."+key) != nil {
			allTagPathsValid = false
		}
	}
	if len(tagKeys) > 0 {
		hasAudInc = true
	}
	if hasAudInc {
		filter := datastore.And(datastore.Eq("authorAccountId", authorID), datastore.Eq("date", date))
		if allTagPathsValid {
			for _, key := range tagKeys {
				audMut = audMut.Inc("interestTags."+key, int64(1))
			}
			if _, err := ds.Collection(colAudienceProfiles).UpdateOne(ctx, filter, audMut, true); err != nil {
				return err
			}
		} else {
			if err := s.withTx(ctx, func(txCtx context.Context) error {
				col := ds.Collection(colAudienceProfiles)
				var doc audienceProfileDoc
				findErr := col.FindOne(txCtx, filter, datastore.FindOneOptions{}, &doc)
				if errors.Is(findErr, datastore.ErrNotFound) {
					doc = audienceProfileDoc{
						Date:            date,
						AuthorAccountID: authorID,
					}
				} else if findErr != nil {
					return findErr
				}
				switch dev {
				case "web":
					doc.Devices.Web++
				case "ios":
					doc.Devices.IOS++
				case "android":
					doc.Devices.Android++
				case "tv":
					doc.Devices.TV++
				case "other":
					doc.Devices.Other++
				}
				if hasActiveHour {
					if doc.ActiveHours == nil {
						doc.ActiveHours = map[string]int64{}
					}
					doc.ActiveHours[strconv.Itoa(*in.ActiveHour)]++
				}
				if in.IsReturning != nil {
					if *in.IsReturning {
						doc.ReturningViewers++
					} else {
						doc.NewViewers++
					}
				}
				if doc.InterestTags == nil {
					doc.InterestTags = map[string]int64{}
				}
				for _, key := range tagKeys {
					doc.InterestTags[key]++
				}
				doc.UpdatedAt = now
				_, upErr := col.UpdateOne(txCtx, filter, datastore.NewMutation().
					Set("authorAccountId", doc.AuthorAccountID).
					Set("date", doc.Date).
					Set("activeHours", doc.ActiveHours).
					Set("devices", doc.Devices).
					Set("newViewers", doc.NewViewers).
					Set("returningViewers", doc.ReturningViewers).
					Set("interestTags", doc.InterestTags).
					Set("updatedAt", doc.UpdatedAt), true)
				return upErr
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *StudioStore) ListDailyMetrics(ctx context.Context, authorAccountID, startDate, endDate string) ([]api.DailyMetric, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	var docs []dailyMetricDoc
	if err := ds.Collection(colDailyMetrics).Find(ctx, datastore.And(
		datastore.Eq("authorAccountId", strings.TrimSpace(authorAccountID)),
		datastore.Gte("date", startDate),
		datastore.Lte("date", endDate),
	), datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Asc("date")},
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.DailyMetric, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIDailyMetric(d))
	}
	return out, nil
}

func (s *StudioStore) RecordWorkTelemetry(ctx context.Context, in api.WorkTelemetryInput) (api.WorkFunnel, error) {
	kind, ok := api.NormalizeDraftKind(in.WorkKind)
	ref := strings.TrimSpace(in.WorkRef)
	authorID := strings.TrimSpace(in.AuthorAccountID)
	if !ok || ref == "" || authorID == "" {
		return api.WorkFunnel{}, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return api.WorkFunnel{}, err
	}
	now := s.nowMillis(in.Now)
	mut := datastore.NewMutation().
		Set("updatedAt", now).
		SetOnInsert("authorAccountId", authorID).
		SetOnInsert("workKind", kind).
		SetOnInsert("workRef", ref)
	if in.Impressions > 0 {
		mut = mut.Inc("impressions", in.Impressions)
	}
	if in.Clicks > 0 {
		mut = mut.Inc("clicks", in.Clicks)
	}
	if in.RetentionBucket != nil {
		b := normalizeRetentionBucket(*in.RetentionBucket)
		mut = mut.Inc("buckets."+strconv.Itoa(b), int64(1))
	}
	if src := normalizeTrafficSource(in.TrafficSource); src != "" {
		mut = mut.Inc("sources."+src, int64(1))
	}
	var doc workFunnelDoc
	err = ds.Collection(colWorkFunnels).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("authorAccountId", authorID),
			datastore.Eq("workKind", kind),
			datastore.Eq("workRef", ref),
		),
		mut,
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&doc,
	)
	if err != nil {
		return api.WorkFunnel{}, err
	}
	return toAPIWorkFunnel(doc), nil
}

func (s *StudioStore) GetWorkFunnel(ctx context.Context, authorAccountID, workKind, workRef string) (api.WorkFunnel, error) {
	kind, ok := api.NormalizeDraftKind(workKind)
	ref := strings.TrimSpace(workRef)
	authorID := strings.TrimSpace(authorAccountID)
	if !ok || ref == "" || authorID == "" {
		return api.WorkFunnel{}, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return api.WorkFunnel{}, err
	}
	var doc workFunnelDoc
	err = ds.Collection(colWorkFunnels).FindOne(
		ctx,
		datastore.And(
			datastore.Eq("authorAccountId", authorID),
			datastore.Eq("workKind", kind),
			datastore.Eq("workRef", ref),
		),
		datastore.FindOneOptions{},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.WorkFunnel{
			AuthorAccountID: authorID,
			WorkKind:        kind,
			WorkRef:         ref,
			BucketCounts:    map[int]int64{},
		}, nil
	}
	if err != nil {
		return api.WorkFunnel{}, err
	}
	return toAPIWorkFunnel(doc), nil
}

func toAPIWorkFunnel(d workFunnelDoc) api.WorkFunnel {
	buckets := make(map[int]int64, len(d.Buckets))
	for k, v := range d.Buckets {
		if pct, err := strconv.Atoi(k); err == nil {
			buckets[pct] = v
		}
	}
	return api.WorkFunnel{
		AuthorAccountID: d.AuthorAccountID,
		WorkKind:        d.WorkKind,
		WorkRef:         d.WorkRef,
		Impressions:     d.Impressions,
		Clicks:          d.Clicks,
		BucketCounts:    buckets,
		Sources: api.TrafficSources{
			Feed:     d.Sources.Feed,
			Search:   d.Sources.Search,
			Ranking:  d.Sources.Ranking,
			Related:  d.Sources.Related,
			External: d.Sources.External,
			Direct:   d.Sources.Direct,
		},
		UpdatedAt: d.UpdatedAt,
	}
}

func (s *StudioStore) ListAudienceProfiles(ctx context.Context, authorAccountID, startDate, endDate string) ([]api.AudienceProfileDay, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	var docs []audienceProfileDoc
	if err := ds.Collection(colAudienceProfiles).Find(ctx, datastore.And(
		datastore.Eq("authorAccountId", strings.TrimSpace(authorAccountID)),
		datastore.Gte("date", startDate),
		datastore.Lte("date", endDate),
	), datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Asc("date")},
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.AudienceProfileDay, 0, len(docs))
	for _, d := range docs {
		var hours [24]int64
		for k, v := range d.ActiveHours {
			if h, err := strconv.Atoi(k); err == nil && h >= 0 && h < 24 {
				hours[h] = v
			}
		}
		out = append(out, api.AudienceProfileDay{
			Date:            d.Date,
			AuthorAccountID: d.AuthorAccountID,
			ActiveHours:     hours,
			Devices: api.DeviceDistribution{
				Web:     d.Devices.Web,
				IOS:     d.Devices.IOS,
				Android: d.Devices.Android,
				TV:      d.Devices.TV,
				Other:   d.Devices.Other,
			},
			NewViewers:       d.NewViewers,
			ReturningViewers: d.ReturningViewers,
			InterestTags:     d.InterestTags,
			UpdatedAt:        d.UpdatedAt,
		})
	}
	return out, nil
}

func (s *StudioStore) CreateReportExport(ctx context.Context, authorAccountID, format, dateRange string, now int64) (api.ReportExport, error) {
	authorID := strings.TrimSpace(authorAccountID)
	format = strings.ToLower(strings.TrimSpace(format))
	normRange, _, ok := api.NormalizeRange(dateRange, api.Range30d)
	if authorID == "" || !ok || (format != api.ExportFormatCSV && format != api.ExportFormatPDF) {
		return api.ReportExport{}, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return api.ReportExport{}, err
	}
	now = s.nowMillis(now)
	exportID, err := s.newID(now)
	if err != nil {
		return api.ReportExport{}, err
	}
	doc := reportExportDoc{
		ExportID:        exportID,
		AuthorAccountID: authorID,
		Format:          format,
		Range:           normRange,
		Status:          api.ExportStatusPending,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := ds.Collection(colReportExports).InsertOne(ctx, doc); err != nil {
		return api.ReportExport{}, err
	}
	return toAPIReportExport(doc), nil
}

func (s *StudioStore) SetReportExportJob(ctx context.Context, exportID, jobID string, now int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	_, err = ds.Collection(colReportExports).UpdateOne(
		ctx,
		datastore.Eq("exportId", strings.TrimSpace(exportID)),
		datastore.NewMutation().Set("jobId", strings.TrimSpace(jobID)).Set("updatedAt", s.nowMillis(now)),
		false,
	)
	return err
}

func (s *StudioStore) GetReportExport(ctx context.Context, exportID, authorAccountID string) (api.ReportExport, error) {
	rec, err := s.GetReportExportByID(ctx, exportID)
	if err != nil {
		return api.ReportExport{}, err
	}
	if rec.AuthorAccountID != strings.TrimSpace(authorAccountID) {
		return api.ReportExport{}, api.ErrForbidden
	}
	return rec, nil
}

func (s *StudioStore) GetReportExportByID(ctx context.Context, exportID string) (api.ReportExport, error) {
	ds, err := s.store()
	if err != nil {
		return api.ReportExport{}, err
	}
	var doc reportExportDoc
	err = ds.Collection(colReportExports).FindOne(ctx, datastore.Eq("exportId", strings.TrimSpace(exportID)), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.ReportExport{}, api.ErrNotFound
	}
	if err != nil {
		return api.ReportExport{}, err
	}
	return toAPIReportExport(doc), nil
}

func (s *StudioStore) ListReportExports(ctx context.Context, authorAccountID string, page, pageSize int) ([]api.ReportExport, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := datastore.Eq("authorAccountId", strings.TrimSpace(authorAccountID))
	col := ds.Collection(colReportExports)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.ReportExport{}, 0, nil
	}
	var docs []reportExportDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("exportId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.ReportExport, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIReportExport(d))
	}
	return out, total, nil
}

func (s *StudioStore) MarkReportExportRunning(ctx context.Context, exportID string, now int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	_, err = ds.Collection(colReportExports).UpdateOne(
		ctx,
		datastore.Eq("exportId", strings.TrimSpace(exportID)),
		datastore.NewMutation().Set("status", api.ExportStatusRunning).Set("updatedAt", s.nowMillis(now)),
		false,
	)
	return err
}

func (s *StudioStore) CompleteReportExport(ctx context.Context, exportID, objectKey, contentType string, sizeBytes, now int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	now = s.nowMillis(now)
	_, err = ds.Collection(colReportExports).UpdateOne(
		ctx,
		datastore.Eq("exportId", strings.TrimSpace(exportID)),
		datastore.NewMutation().
			Set("status", api.ExportStatusCompleted).
			Set("objectKey", strings.TrimSpace(objectKey)).
			Set("contentType", strings.TrimSpace(contentType)).
			Set("sizeBytes", sizeBytes).
			Set("updatedAt", now).
			Set("completedAt", now).
			Unset("failureCode"),
		false,
	)
	return err
}

func (s *StudioStore) FailReportExport(ctx context.Context, exportID, failureCode string, now int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	_, err = ds.Collection(colReportExports).UpdateOne(
		ctx,
		datastore.Eq("exportId", strings.TrimSpace(exportID)),
		datastore.NewMutation().
			Set("status", api.ExportStatusFailed).
			Set("failureCode", strings.TrimSpace(failureCode)).
			Set("updatedAt", s.nowMillis(now)),
		false,
	)
	return err
}
