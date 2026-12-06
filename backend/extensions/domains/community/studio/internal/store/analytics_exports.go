package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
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
	db, err := s.database()
	if err != nil {
		return err
	}
	now := s.nowMillis(in.Now)
	date := normalizeMetricDate(in.Date, now)

	metricInc := bson.M{}
	if in.NewFollowers != 0 {
		metricInc["newFollowers"] = in.NewFollowers
	}
	if in.Unfollowers != 0 {
		metricInc["unfollowers"] = in.Unfollowers
	}
	if in.Impressions != 0 {
		metricInc["impressions"] = in.Impressions
	}
	if in.Views != 0 {
		metricInc["views"] = in.Views
	}
	if in.Reads != 0 {
		metricInc["reads"] = in.Reads
	}
	if in.Likes != 0 {
		metricInc["likes"] = in.Likes
	}
	if in.Coins != 0 {
		metricInc["coins"] = in.Coins
	}
	if in.Favorites != 0 {
		metricInc["favorites"] = in.Favorites
	}
	if in.Reposts != 0 {
		metricInc["reposts"] = in.Reposts
	}
	if in.Comments != 0 {
		metricInc["comments"] = in.Comments
	}
	if len(metricInc) > 0 {
		_, err := s.primaryCol(db, colDailyMetrics).UpdateOne(
			ctx,
			bson.M{"authorAccountId": authorID, "date": date},
			bson.M{
				"$inc": metricInc,
				"$set": bson.M{"updatedAt": now},
				"$setOnInsert": bson.M{
					"authorAccountId": authorID,
					"date":            date,
				},
			},
			options.UpdateOne().SetUpsert(true),
		)
		if err != nil {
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
	audInc := bson.M{}
	if dev := normalizeDevice(in.Device); dev != "" {
		audInc["devices."+dev] = int64(1)
	}
	if in.ActiveHour != nil && *in.ActiveHour >= 0 && *in.ActiveHour <= 23 {
		audInc["activeHours."+strconv.Itoa(*in.ActiveHour)] = int64(1)
	}
	if in.IsReturning != nil {
		if *in.IsReturning {
			audInc["returningViewers"] = int64(1)
		} else {
			audInc["newViewers"] = int64(1)
		}
	}
	for _, rawTag := range in.InterestTags {
		if key := sanitizeTagKey(rawTag); key != "" {
			audInc["interestTags."+key] = int64(1)
		}
	}
	if len(audInc) > 0 {
		_, err := s.primaryCol(db, colAudienceProfiles).UpdateOne(
			ctx,
			bson.M{"authorAccountId": authorID, "date": date},
			bson.M{
				"$inc": audInc,
				"$set": bson.M{"updatedAt": now},
				"$setOnInsert": bson.M{
					"authorAccountId": authorID,
					"date":            date,
				},
			},
			options.UpdateOne().SetUpsert(true),
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *StudioStore) ListDailyMetrics(ctx context.Context, authorAccountID, startDate, endDate string) ([]api.DailyMetric, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	cur, err := s.readCol(db, colDailyMetrics).Find(
		ctx,
		bson.M{
			"authorAccountId": strings.TrimSpace(authorAccountID),
			"date":            bson.M{"$gte": startDate, "$lte": endDate},
		},
		options.Find().SetSort(bson.D{{Key: "date", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close failure after reading daily metrics does not affect decoded items.
		_ = cur.Close(ctx)
	}()
	var docs []dailyMetricDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	db, err := s.database()
	if err != nil {
		return api.WorkFunnel{}, err
	}
	now := s.nowMillis(in.Now)
	inc := bson.M{}
	if in.Impressions > 0 {
		inc["impressions"] = in.Impressions
	}
	if in.Clicks > 0 {
		inc["clicks"] = in.Clicks
	}
	if in.RetentionBucket != nil {
		b := normalizeRetentionBucket(*in.RetentionBucket)
		inc["buckets."+strconv.Itoa(b)] = int64(1)
	}
	if src := normalizeTrafficSource(in.TrafficSource); src != "" {
		inc["sources."+src] = int64(1)
	}
	update := bson.M{
		"$set": bson.M{"updatedAt": now},
		"$setOnInsert": bson.M{
			"authorAccountId": authorID,
			"workKind":        kind,
			"workRef":         ref,
		},
	}
	if len(inc) > 0 {
		update["$inc"] = inc
	}
	var doc workFunnelDoc
	err = s.primaryCol(db, colWorkFunnels).FindOneAndUpdate(
		ctx,
		bson.M{"authorAccountId": authorID, "workKind": kind, "workRef": ref},
		update,
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&doc)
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
	db, err := s.database()
	if err != nil {
		return api.WorkFunnel{}, err
	}
	var doc workFunnelDoc
	err = s.readCol(db, colWorkFunnels).FindOne(
		ctx,
		bson.M{"authorAccountId": authorID, "workKind": kind, "workRef": ref},
	).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	cur, err := s.readCol(db, colAudienceProfiles).Find(
		ctx,
		bson.M{
			"authorAccountId": strings.TrimSpace(authorAccountID),
			"date":            bson.M{"$gte": startDate, "$lte": endDate},
		},
		options.Find().SetSort(bson.D{{Key: "date", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close failure after reading audience profiles does not invalidate decoded items.
		_ = cur.Close(ctx)
	}()
	var docs []audienceProfileDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	db, err := s.database()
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
	if _, err := s.primaryCol(db, colReportExports).InsertOne(ctx, doc); err != nil {
		return api.ReportExport{}, err
	}
	return toAPIReportExport(doc), nil
}

func (s *StudioStore) SetReportExportJob(ctx context.Context, exportID, jobID string, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	_, err = s.primaryCol(db, colReportExports).UpdateOne(
		ctx,
		bson.M{"exportId": strings.TrimSpace(exportID)},
		bson.M{"$set": bson.M{"jobId": strings.TrimSpace(jobID), "updatedAt": s.nowMillis(now)}},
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
	db, err := s.database()
	if err != nil {
		return api.ReportExport{}, err
	}
	var doc reportExportDoc
	err = s.primaryCol(db, colReportExports).FindOne(ctx, bson.M{"exportId": strings.TrimSpace(exportID)}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.ReportExport{}, api.ErrNotFound
	}
	if err != nil {
		return api.ReportExport{}, err
	}
	return toAPIReportExport(doc), nil
}

func (s *StudioStore) ListReportExports(ctx context.Context, authorAccountID string, page, pageSize int) ([]api.ReportExport, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := bson.M{"authorAccountId": strings.TrimSpace(authorAccountID)}
	col := s.primaryCol(db, colReportExports)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.ReportExport{}, 0, nil
	}
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "exportId", Value: -1}}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close failure after reading report exports does not invalidate decoded items.
		_ = cur.Close(ctx)
	}()
	var docs []reportExportDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.ReportExport, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIReportExport(d))
	}
	return out, total, nil
}

func (s *StudioStore) MarkReportExportRunning(ctx context.Context, exportID string, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	_, err = s.primaryCol(db, colReportExports).UpdateOne(
		ctx,
		bson.M{"exportId": strings.TrimSpace(exportID)},
		bson.M{"$set": bson.M{"status": api.ExportStatusRunning, "updatedAt": s.nowMillis(now)}},
	)
	return err
}

func (s *StudioStore) CompleteReportExport(ctx context.Context, exportID, objectKey, contentType string, sizeBytes, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	now = s.nowMillis(now)
	_, err = s.primaryCol(db, colReportExports).UpdateOne(
		ctx,
		bson.M{"exportId": strings.TrimSpace(exportID)},
		bson.M{
			"$set": bson.M{
				"status":      api.ExportStatusCompleted,
				"objectKey":   strings.TrimSpace(objectKey),
				"contentType": strings.TrimSpace(contentType),
				"sizeBytes":   sizeBytes,
				"updatedAt":   now,
				"completedAt": now,
			},
			"$unset": bson.M{"failureCode": ""},
		},
	)
	return err
}

func (s *StudioStore) FailReportExport(ctx context.Context, exportID, failureCode string, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	_, err = s.primaryCol(db, colReportExports).UpdateOne(
		ctx,
		bson.M{"exportId": strings.TrimSpace(exportID)},
		bson.M{"$set": bson.M{
			"status":      api.ExportStatusFailed,
			"failureCode": strings.TrimSpace(failureCode),
			"updatedAt":   s.nowMillis(now),
		}},
	)
	return err
}
