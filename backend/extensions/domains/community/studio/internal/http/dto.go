package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
)

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

// --- 1. Cross-Genre Drafts & Versions ---

type SaveDraftRequest struct {
	Kind          string         `json:"kind"`
	Title         string         `json:"title"`
	Summary       string         `json:"summary,omitempty"`
	Body          string         `json:"body,omitempty"`
	CoverAssetKey string         `json:"coverAssetKey,omitempty"`
	Partition     string         `json:"partition,omitempty"`
	SubPartition  string         `json:"subPartition,omitempty"`
	Visibility    string         `json:"visibility,omitempty"`
	Tags          []string       `json:"tags,omitempty"`
	MediaKeys     []string       `json:"mediaKeys,omitempty"`
	Metadata      map[string]any `json:"metadata,omitempty"`
	ChangeNote    string         `json:"changeNote,omitempty"`
}

type RollbackDraftRequest struct {
	Version int `json:"version"`
}

type DraftDTO struct {
	DraftID        string         `json:"draftId"`
	Kind           string         `json:"kind"`
	Title          string         `json:"title"`
	Summary        string         `json:"summary,omitempty"`
	Body           string         `json:"body,omitempty"`
	CoverAssetKey  string         `json:"coverAssetKey,omitempty"`
	Partition      string         `json:"partition,omitempty"`
	SubPartition   string         `json:"subPartition,omitempty"`
	Visibility     string         `json:"visibility"`
	Tags           []string       `json:"tags"`
	MediaKeys      []string       `json:"mediaKeys"`
	Metadata       map[string]any `json:"metadata,omitempty"`
	Status         string         `json:"status"`
	CurrentVersion int            `json:"currentVersion"`
	CreatedAt      string         `json:"createdAt"`
	UpdatedAt      string         `json:"updatedAt"`
}

func toDraftDTO(d api.Draft) DraftDTO {
	tags := d.Tags
	if tags == nil {
		tags = []string{}
	}
	media := d.MediaKeys
	if media == nil {
		media = []string{}
	}
	return DraftDTO{
		DraftID:        d.DraftID,
		Kind:           d.Kind,
		Title:          d.Title,
		Summary:        d.Summary,
		Body:           d.Body,
		CoverAssetKey:  d.CoverAssetKey,
		Partition:      d.Partition,
		SubPartition:   d.SubPartition,
		Visibility:     d.Visibility,
		Tags:           tags,
		MediaKeys:      media,
		Metadata:       d.Metadata,
		Status:         d.Status,
		CurrentVersion: d.CurrentVersion,
		CreatedAt:      formatMillis(d.CreatedAt),
		UpdatedAt:      formatMillis(d.UpdatedAt),
	}
}

type DraftVersionDTO struct {
	VersionID           string         `json:"versionId"`
	DraftID             string         `json:"draftId"`
	VersionNumber       int            `json:"versionNumber"`
	Title               string         `json:"title"`
	Summary             string         `json:"summary,omitempty"`
	Body                string         `json:"body,omitempty"`
	CoverAssetKey       string         `json:"coverAssetKey,omitempty"`
	Partition           string         `json:"partition,omitempty"`
	SubPartition        string         `json:"subPartition,omitempty"`
	Visibility          string         `json:"visibility"`
	Tags                []string       `json:"tags"`
	MediaKeys           []string       `json:"mediaKeys"`
	Metadata            map[string]any `json:"metadata,omitempty"`
	ChangeNote          string         `json:"changeNote,omitempty"`
	RestoredFromVersion int            `json:"restoredFromVersion,omitempty"`
	CreatedAt           string         `json:"createdAt"`
}

func toDraftVersionDTO(v api.DraftVersion) DraftVersionDTO {
	tags := v.Tags
	if tags == nil {
		tags = []string{}
	}
	media := v.MediaKeys
	if media == nil {
		media = []string{}
	}
	return DraftVersionDTO{
		VersionID:           v.VersionID,
		DraftID:             v.DraftID,
		VersionNumber:       v.VersionNumber,
		Title:               v.Title,
		Summary:             v.Summary,
		Body:                v.Body,
		CoverAssetKey:       v.CoverAssetKey,
		Partition:           v.Partition,
		SubPartition:        v.SubPartition,
		Visibility:          v.Visibility,
		Tags:                tags,
		MediaKeys:           media,
		Metadata:            v.Metadata,
		ChangeNote:          v.ChangeNote,
		RestoredFromVersion: v.RestoredFromVersion,
		CreatedAt:           formatMillis(v.CreatedAt),
	}
}

// --- 2. Scheduled Publishing ---

type CreateScheduleRequest struct {
	Kind        string         `json:"kind"`
	TargetID    string         `json:"targetId,omitempty"`
	DraftID     string         `json:"draftId,omitempty"`
	Title       string         `json:"title,omitempty"`
	ScheduledAt string         `json:"scheduledAt"`
	Payload     map[string]any `json:"payload,omitempty"`
}

type UpdateScheduleRequest struct {
	ScheduledAt *string        `json:"scheduledAt,omitempty"`
	Title       *string        `json:"title,omitempty"`
	Payload     map[string]any `json:"payload,omitempty"`
}

type ScheduleDTO struct {
	ScheduleID  string `json:"scheduleId"`
	Kind        string `json:"kind"`
	TargetID    string `json:"targetId,omitempty"`
	DraftID     string `json:"draftId,omitempty"`
	Title       string `json:"title,omitempty"`
	ScheduledAt string `json:"scheduledAt"`
	Status      string `json:"status"`
	PublishedID string `json:"publishedId,omitempty"`
	FailureCode string `json:"failureCode,omitempty"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
	PublishedAt string `json:"publishedAt,omitempty"`
}

func toScheduleDTO(s api.Schedule) ScheduleDTO {
	return ScheduleDTO{
		ScheduleID:  s.ScheduleID,
		Kind:        s.Kind,
		TargetID:    s.TargetID,
		DraftID:     s.DraftID,
		Title:       s.Title,
		ScheduledAt: formatMillis(s.ScheduledAt),
		Status:      s.Status,
		PublishedID: s.PublishedID,
		FailureCode: s.FailureCode,
		CreatedAt:   formatMillis(s.CreatedAt),
		UpdatedAt:   formatMillis(s.UpdatedAt),
		PublishedAt: formatMillis(s.PublishedAt),
	}
}

// --- 3. Lossless Video Source Replacement ---

type PartSourceDTO struct {
	PartID   int     `json:"partId,omitempty"`
	Title    string  `json:"title,omitempty"`
	Link     string  `json:"link"`
	Duration float64 `json:"duration,omitempty"`
}

type CreateSourceReplacementRequest struct {
	Parts  []PartSourceDTO `json:"parts"`
	Reason string          `json:"reason,omitempty"`
}

type ReviewDecisionRequest struct {
	Note string `json:"note,omitempty"`
}

type SourceReplacementDTO struct {
	ReplacementID string          `json:"replacementId"`
	VideoUUID     string          `json:"videoUuid"`
	VideoID       int64           `json:"videoId,omitempty"`
	ShortCode     string          `json:"shortCode,omitempty"`
	AuthorUID     int64           `json:"authorUid"`
	Parts         []PartSourceDTO `json:"parts"`
	Reason        string          `json:"reason,omitempty"`
	Status        string          `json:"status"`
	ReviewNote    string          `json:"reviewNote,omitempty"`
	CreatedAt     string          `json:"createdAt"`
	ReviewedAt    string          `json:"reviewedAt,omitempty"`
}

func toSourceReplacementDTO(r api.SourceReplacement) SourceReplacementDTO {
	parts := make([]PartSourceDTO, len(r.Parts))
	for i, p := range r.Parts {
		parts[i] = PartSourceDTO{
			PartID:   p.PartID,
			Title:    p.Title,
			Link:     p.Link,
			Duration: p.Duration,
		}
	}
	return SourceReplacementDTO{
		ReplacementID: r.ReplacementID,
		VideoUUID:     r.VideoUUID,
		VideoID:       r.VideoID,
		ShortCode:     r.ShortCode,
		AuthorUID:     r.AuthorUID,
		Parts:         parts,
		Reason:        r.ChangeSummary,
		Status:        r.Status,
		ReviewNote:    r.ReviewNote,
		CreatedAt:     formatMillis(r.CreatedAt),
		ReviewedAt:    formatMillis(r.ReviewedAt),
	}
}

// --- 4. A/B Cover Experiments & Watermarks ---

type CreateCoverExperimentRequest struct {
	VariantACoverKey string `json:"variantACoverKey"`
	VariantBCoverKey string `json:"variantBCoverKey"`
	TargetSampleSize int64  `json:"targetSampleSize,omitempty"`
}

type AssignCoverRequest struct {
	ViewerKey string `json:"viewerKey,omitempty"`
}

type ClickCoverRequest struct {
	ViewerKey string `json:"viewerKey,omitempty"`
	Variant   string `json:"variant,omitempty"`
}

type CoverExperimentDTO struct {
	ExperimentID     string  `json:"experimentId"`
	WorkKind         string  `json:"workKind"`
	WorkRef          string  `json:"workRef"`
	VariantACoverKey string  `json:"variantACoverKey"`
	VariantBCoverKey string  `json:"variantBCoverKey"`
	TargetSampleSize int64   `json:"targetSampleSize"`
	Status           string  `json:"status"`
	ExposuresA       int64   `json:"exposuresA"`
	ClicksA          int64   `json:"clicksA"`
	ExposuresB       int64   `json:"exposuresB"`
	ClicksB          int64   `json:"clicksB"`
	WinnerVariant    string  `json:"winnerVariant,omitempty"`
	CTRA             float64 `json:"ctrA"`
	CTRB             float64 `json:"ctrB"`
	ZScore           float64 `json:"zScore"`
	Confidence       float64 `json:"confidence"`
	CreatedAt        string  `json:"createdAt"`
	UpdatedAt        string  `json:"updatedAt"`
	ConcludedAt      string  `json:"concludedAt,omitempty"`
}

func toCoverExperimentDTO(e api.CoverExperiment) CoverExperimentDTO {
	return CoverExperimentDTO{
		ExperimentID:     e.ExperimentID,
		WorkKind:         e.WorkKind,
		WorkRef:          e.WorkRef,
		VariantACoverKey: e.VariantACoverKey,
		VariantBCoverKey: e.VariantBCoverKey,
		TargetSampleSize: e.TargetSampleSize,
		Status:           e.Status,
		ExposuresA:       e.ExposuresA,
		ClicksA:          e.ClicksA,
		ExposuresB:       e.ExposuresB,
		ClicksB:          e.ClicksB,
		WinnerVariant:    e.WinnerVariant,
		CTRA:             e.CTRA,
		CTRB:             e.CTRB,
		ZScore:           e.ZScore,
		Confidence:       e.Confidence,
		CreatedAt:        formatMillis(e.CreatedAt),
		UpdatedAt:        formatMillis(e.UpdatedAt),
		ConcludedAt:      formatMillis(e.ConcludedAt),
	}
}

type CoverAssignmentDTO struct {
	ExperimentID string `json:"experimentId"`
	Variant      string `json:"variant"`
	CoverKey     string `json:"coverKey"`
	Exposures    int64  `json:"exposures"`
}

type WatermarkTemplateDTO struct {
	Enabled       bool    `json:"enabled"`
	Position      string  `json:"position"`
	Text          string  `json:"text,omitempty"`
	ImageAssetKey string  `json:"imageAssetKey,omitempty"`
	Opacity       float64 `json:"opacity"`
	Scale         float64 `json:"scale"`
	UpdatedAt     string  `json:"updatedAt,omitempty"`
}

type WatermarkUploadSessionRequest struct {
	ContentType string `json:"contentType"`
	MaxBytes    int64  `json:"maxBytes,omitempty"`
}

type DirectUploadSessionDTO struct {
	AssetKey  string            `json:"assetKey"`
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers,omitempty"`
	ExpiresAt string            `json:"expiresAt"`
}

// --- 5. Batch Manuscript Operations ---

type BatchWorksRequest struct {
	VideoUUIDs   []string `json:"videoUuids"`
	AddTags      []int64  `json:"addTags,omitempty"`
	RemoveTags   []int64  `json:"removeTags,omitempty"`
	Partition    *string  `json:"partition,omitempty"`
	SubPartition *string  `json:"subPartition,omitempty"`
	Visibility   *string  `json:"visibility,omitempty"`
}

type BatchWorksResultDTO struct {
	UpdatedCount int `json:"updatedCount"`
}

// --- 6. Centralized Interaction Inbox & Creator Blocked Words ---

type InteractionItemDTO struct {
	ItemID     string `json:"itemId"`
	Kind       string `json:"kind"`
	WorkKind   string `json:"workKind"`
	WorkRef    string `json:"workRef"`
	WorkTitle  string `json:"workTitle,omitempty"`
	SenderUID  int64  `json:"senderUid,omitempty"`
	SenderName string `json:"senderName,omitempty"`
	Body       string `json:"body"`
	Unread     bool   `json:"unread"`
	Pinned     bool   `json:"pinned"`
	Approved   bool   `json:"approved"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
}

func toInteractionItemDTO(i api.InteractionItem) InteractionItemDTO {
	return InteractionItemDTO{
		ItemID:     i.ItemID,
		Kind:       i.Kind,
		WorkKind:   i.WorkKind,
		WorkRef:    i.WorkRef,
		WorkTitle:  i.WorkTitle,
		SenderUID:  i.SenderUID,
		SenderName: i.SenderName,
		Body:       i.Body,
		Unread:     i.Unread,
		Pinned:     i.Pinned,
		Approved:   i.Approved,
		CreatedAt:  formatMillis(i.CreatedAt),
		UpdatedAt:  formatMillis(i.UpdatedAt),
	}
}

type BatchModerateInteractionsRequest struct {
	ItemIDs []string `json:"itemIds"`
	Action  string   `json:"action"`
}

type BatchModerateResultDTO struct {
	AffectedCount int `json:"affectedCount"`
}

type BlockedWordsDTO struct {
	Words     []string `json:"words"`
	UpdatedAt string   `json:"updatedAt,omitempty"`
}

// --- 7, 8, 9, 10. Analytics, Funnel, Audience & Report Exports ---

type DailyMetricDTO struct {
	Date           string  `json:"date"`
	NewFollowers   int64   `json:"newFollowers"`
	Unfollowers    int64   `json:"unfollowers"`
	NetFollowers   int64   `json:"netFollowers"`
	Impressions    int64   `json:"impressions"`
	Views          int64   `json:"views"`
	Reads          int64   `json:"reads"`
	Likes          int64   `json:"likes"`
	Coins          int64   `json:"coins"`
	Favorites      int64   `json:"favorites"`
	Reposts        int64   `json:"reposts"`
	Comments       int64   `json:"comments"`
	EngagementRate float64 `json:"engagementRate"`
}

type MetricTotalsDTO struct {
	NewFollowers   int64   `json:"newFollowers"`
	Unfollowers    int64   `json:"unfollowers"`
	NetFollowers   int64   `json:"netFollowers"`
	Impressions    int64   `json:"impressions"`
	Views          int64   `json:"views"`
	Reads          int64   `json:"reads"`
	Likes          int64   `json:"likes"`
	Coins          int64   `json:"coins"`
	Favorites      int64   `json:"favorites"`
	Reposts        int64   `json:"reposts"`
	Comments       int64   `json:"comments"`
	EngagementRate float64 `json:"engagementRate"`
}

type MetricDeltaDTO struct {
	NewFollowers   float64 `json:"newFollowers"`
	Unfollowers    float64 `json:"unfollowers"`
	NetFollowers   float64 `json:"netFollowers"`
	Impressions    float64 `json:"impressions"`
	Views          float64 `json:"views"`
	Reads          float64 `json:"reads"`
	Likes          float64 `json:"likes"`
	Coins          float64 `json:"coins"`
	Favorites      float64 `json:"favorites"`
	Reposts        float64 `json:"reposts"`
	Comments       float64 `json:"comments"`
	EngagementRate float64 `json:"engagementRate"`
}

type AnalyticsOverviewDTO struct {
	Range          string           `json:"range"`
	Days           int              `json:"days"`
	StartDate      string           `json:"startDate"`
	EndDate        string           `json:"endDate"`
	Series         []DailyMetricDTO `json:"series"`
	Totals         MetricTotalsDTO  `json:"totals"`
	PreviousTotals MetricTotalsDTO  `json:"previousTotals"`
	DeltaPercent   MetricDeltaDTO   `json:"deltaPercent"`
}

func toAnalyticsOverviewDTO(ov api.AnalyticsOverview) AnalyticsOverviewDTO {
	series := make([]DailyMetricDTO, len(ov.Series))
	for i, d := range ov.Series {
		series[i] = DailyMetricDTO{
			Date:           d.Date,
			NewFollowers:   d.NewFollowers,
			Unfollowers:    d.Unfollowers,
			NetFollowers:   d.NetFollowers,
			Impressions:    d.Impressions,
			Views:          d.Views,
			Reads:          d.Reads,
			Likes:          d.Likes,
			Coins:          d.Coins,
			Favorites:      d.Favorites,
			Reposts:        d.Reposts,
			Comments:       d.Comments,
			EngagementRate: d.EngagementRate,
		}
	}
	return AnalyticsOverviewDTO{
		Range:     ov.Range,
		Days:      ov.Days,
		StartDate: ov.StartDate,
		EndDate:   ov.EndDate,
		Series:    series,
		Totals: MetricTotalsDTO{
			NewFollowers:   ov.Totals.NewFollowers,
			Unfollowers:    ov.Totals.Unfollowers,
			NetFollowers:   ov.Totals.NetFollowers,
			Impressions:    ov.Totals.Impressions,
			Views:          ov.Totals.Views,
			Reads:          ov.Totals.Reads,
			Likes:          ov.Totals.Likes,
			Coins:          ov.Totals.Coins,
			Favorites:      ov.Totals.Favorites,
			Reposts:        ov.Totals.Reposts,
			Comments:       ov.Totals.Comments,
			EngagementRate: ov.Totals.EngagementRate,
		},
		PreviousTotals: MetricTotalsDTO{
			NewFollowers:   ov.PreviousTotals.NewFollowers,
			Unfollowers:    ov.PreviousTotals.Unfollowers,
			NetFollowers:   ov.PreviousTotals.NetFollowers,
			Impressions:    ov.PreviousTotals.Impressions,
			Views:          ov.PreviousTotals.Views,
			Reads:          ov.PreviousTotals.Reads,
			Likes:          ov.PreviousTotals.Likes,
			Coins:          ov.PreviousTotals.Coins,
			Favorites:      ov.PreviousTotals.Favorites,
			Reposts:        ov.PreviousTotals.Reposts,
			Comments:       ov.PreviousTotals.Comments,
			EngagementRate: ov.PreviousTotals.EngagementRate,
		},
		DeltaPercent: MetricDeltaDTO{
			NewFollowers:   ov.DeltaPercent.NewFollowers,
			Unfollowers:    ov.DeltaPercent.Unfollowers,
			NetFollowers:   ov.DeltaPercent.NetFollowers,
			Impressions:    ov.DeltaPercent.Impressions,
			Views:          ov.DeltaPercent.Views,
			Reads:          ov.DeltaPercent.Reads,
			Likes:          ov.DeltaPercent.Likes,
			Coins:          ov.DeltaPercent.Coins,
			Favorites:      ov.DeltaPercent.Favorites,
			Reposts:        ov.DeltaPercent.Reposts,
			Comments:       ov.DeltaPercent.Comments,
			EngagementRate: ov.DeltaPercent.EngagementRate,
		},
	}
}

type AnalyticsEventRequest struct {
	Date            string   `json:"date,omitempty"`
	WorkKind        string   `json:"workKind,omitempty"`
	WorkRef         string   `json:"workRef,omitempty"`
	NewFollowers    int64    `json:"newFollowers,omitempty"`
	Unfollowers     int64    `json:"unfollowers,omitempty"`
	Impressions     int64    `json:"impressions,omitempty"`
	Views           int64    `json:"views,omitempty"`
	Reads           int64    `json:"reads,omitempty"`
	Likes           int64    `json:"likes,omitempty"`
	Coins           int64    `json:"coins,omitempty"`
	Favorites       int64    `json:"favorites,omitempty"`
	Reposts         int64    `json:"reposts,omitempty"`
	Comments        int64    `json:"comments,omitempty"`
	TrafficSource   string   `json:"trafficSource,omitempty"`
	Device          string   `json:"device,omitempty"`
	ActiveHour      *int     `json:"activeHour,omitempty"`
	IsReturning     *bool    `json:"isReturning,omitempty"`
	InterestTags    []string `json:"interestTags,omitempty"`
	RetentionBucket *int     `json:"retentionBucket,omitempty"`
	WatchClicked    bool     `json:"watchClicked,omitempty"`
}

type WorkTelemetryRequest struct {
	AuthorAccountID string `json:"authorAccountId,omitempty"`
	Impressions     int64  `json:"impressions,omitempty"`
	Clicks          int64  `json:"clicks,omitempty"`
	RetentionBucket *int   `json:"retentionBucket,omitempty"`
	TrafficSource   string `json:"trafficSource,omitempty"`
}

type RetentionBucketDTO struct {
	Percent int     `json:"percent"`
	Viewers int64   `json:"viewers"`
	Rate    float64 `json:"rate"`
}

type TrafficSourcesDTO struct {
	Feed     int64 `json:"feed"`
	Search   int64 `json:"search"`
	Ranking  int64 `json:"ranking"`
	Related  int64 `json:"related"`
	External int64 `json:"external"`
	Direct   int64 `json:"direct"`
}

type WorkFunnelDTO struct {
	WorkKind          string               `json:"workKind"`
	WorkRef           string               `json:"workRef"`
	Impressions       int64                `json:"impressions"`
	Clicks            int64                `json:"clicks"`
	CTR               float64              `json:"ctr"`
	Buckets           []RetentionBucketDTO `json:"buckets"`
	AvgCompletionRate float64              `json:"avgCompletionRate"`
	Sources           TrafficSourcesDTO    `json:"sources"`
	UpdatedAt         string               `json:"updatedAt,omitempty"`
}

func toWorkFunnelDTO(f api.WorkFunnelSummary) WorkFunnelDTO {
	buckets := make([]RetentionBucketDTO, len(f.Buckets))
	for i, b := range f.Buckets {
		buckets[i] = RetentionBucketDTO{
			Percent: b.Percent,
			Viewers: b.Viewers,
			Rate:    b.Rate,
		}
	}
	return WorkFunnelDTO{
		WorkKind:          f.WorkKind,
		WorkRef:           f.WorkRef,
		Impressions:       f.Impressions,
		Clicks:            f.Clicks,
		CTR:               f.CTR,
		Buckets:           buckets,
		AvgCompletionRate: f.AvgCompletionRate,
		Sources: TrafficSourcesDTO{
			Feed:     f.Sources.Feed,
			Search:   f.Sources.Search,
			Ranking:  f.Sources.Ranking,
			Related:  f.Sources.Related,
			External: f.Sources.External,
			Direct:   f.Sources.Direct,
		},
		UpdatedAt: formatMillis(f.UpdatedAt),
	}
}

type DeviceDistributionDTO struct {
	Web     int64 `json:"web"`
	IOS     int64 `json:"ios"`
	Android int64 `json:"android"`
	TV      int64 `json:"tv"`
	Other   int64 `json:"other"`
}

type NewVsReturningDTO struct {
	NewViewers       int64   `json:"newViewers"`
	ReturningViewers int64   `json:"returningViewers"`
	NewRatio         float64 `json:"newRatio"`
	ReturningRatio   float64 `json:"returningRatio"`
}

type InterestTagBucketDTO struct {
	Tag   string  `json:"tag"`
	Count int64   `json:"count"`
	Ratio float64 `json:"ratio"`
}

type AudienceDemographicsDTO struct {
	Range          string                 `json:"range"`
	Days           int                    `json:"days"`
	StartDate      string                 `json:"startDate"`
	EndDate        string                 `json:"endDate"`
	ActiveHours    []int64                `json:"activeHours"`
	Devices        DeviceDistributionDTO  `json:"devices"`
	NewVsReturning NewVsReturningDTO      `json:"newVsReturning"`
	InterestTags   []InterestTagBucketDTO `json:"interestTags"`
	TotalSamples   int64                  `json:"totalSamples"`
}

func toAudienceDemographicsDTO(a api.AudienceDemographics) AudienceDemographicsDTO {
	hours := make([]int64, 24)
	copy(hours, a.ActiveHours[:])
	tags := make([]InterestTagBucketDTO, len(a.InterestTags))
	for i, t := range a.InterestTags {
		tags[i] = InterestTagBucketDTO{Tag: t.Tag, Count: t.Count, Ratio: t.Ratio}
	}
	return AudienceDemographicsDTO{
		Range:       a.Range,
		Days:        a.Days,
		StartDate:   a.StartDate,
		EndDate:     a.EndDate,
		ActiveHours: hours,
		Devices: DeviceDistributionDTO{
			Web:     a.Devices.Web,
			IOS:     a.Devices.IOS,
			Android: a.Devices.Android,
			TV:      a.Devices.TV,
			Other:   a.Devices.Other,
		},
		NewVsReturning: NewVsReturningDTO{
			NewViewers:       a.NewVsReturning.NewViewers,
			ReturningViewers: a.NewVsReturning.ReturningViewers,
			NewRatio:         a.NewVsReturning.NewRatio,
			ReturningRatio:   a.NewVsReturning.ReturningRatio,
		},
		InterestTags: tags,
		TotalSamples: a.TotalSamples,
	}
}

type CreateReportExportRequest struct {
	Format string `json:"format"`
	Range  string `json:"range,omitempty"`
}

type ReportExportDTO struct {
	ExportID    string `json:"exportId"`
	Format      string `json:"format"`
	Range       string `json:"range"`
	Status      string `json:"status"`
	ContentType string `json:"contentType,omitempty"`
	SizeBytes   int64  `json:"sizeBytes,omitempty"`
	DownloadURL string `json:"downloadUrl,omitempty"`
	ExpiresAt   string `json:"expiresAt,omitempty"`
	FailureCode string `json:"failureCode,omitempty"`
	CreatedAt   string `json:"createdAt"`
	CompletedAt string `json:"completedAt,omitempty"`
}

func toReportExportDTO(r api.ReportExport, downloadURL, expiresAt string) ReportExportDTO {
	return ReportExportDTO{
		ExportID:    r.ExportID,
		Format:      r.Format,
		Range:       r.Range,
		Status:      r.Status,
		ContentType: r.ContentType,
		SizeBytes:   r.SizeBytes,
		DownloadURL: downloadURL,
		ExpiresAt:   expiresAt,
		FailureCode: r.FailureCode,
		CreatedAt:   formatMillis(r.CreatedAt),
		CompletedAt: formatMillis(r.CompletedAt),
	}
}

// --- 11. Copyright, Fingerprints, Collision Alerts & DMCA Claims ---

type CopyrightDeclarationDTO struct {
	WorkKind     string `json:"workKind"`
	WorkRef      string `json:"workRef"`
	Declaration  string `json:"declaration"`
	CCLicense    string `json:"ccLicense"`
	SourceAuthor string `json:"sourceAuthor,omitempty"`
	SourceURL    string `json:"sourceUrl,omitempty"`
	UpdatedAt    string `json:"updatedAt,omitempty"`
}

type UpsertCopyrightRequest struct {
	Declaration  string `json:"declaration"`
	CCLicense    string `json:"ccLicense,omitempty"`
	SourceAuthor string `json:"sourceAuthor,omitempty"`
	SourceURL    string `json:"sourceUrl,omitempty"`
}

type FingerprintCheckRequest struct {
	WorkKind       string    `json:"workKind"`
	WorkRef        string    `json:"workRef"`
	KeyframeHashes []string  `json:"keyframeHashes,omitempty"`
	AudioSignature []float64 `json:"audioSignature,omitempty"`
}

type CollisionAlertDTO struct {
	AlertID            string  `json:"alertId"`
	SourceWorkKind     string  `json:"sourceWorkKind"`
	SourceWorkRef      string  `json:"sourceWorkRef"`
	MatchedWorkKind    string  `json:"matchedWorkKind"`
	MatchedWorkRef     string  `json:"matchedWorkRef"`
	MinHammingDistance int     `json:"minHammingDistance"`
	AudioSimilarity    float64 `json:"audioSimilarity"`
	Status             string  `json:"status"`
	CreatedAt          string  `json:"createdAt"`
}

func toCollisionAlertDTO(a api.CollisionAlert) CollisionAlertDTO {
	return CollisionAlertDTO{
		AlertID:            a.AlertID,
		SourceWorkKind:     a.SourceWorkKind,
		SourceWorkRef:      a.SourceWorkRef,
		MatchedWorkKind:    a.MatchedWorkKind,
		MatchedWorkRef:     a.MatchedWorkRef,
		MinHammingDistance: a.MinHammingDistance,
		AudioSimilarity:    a.AudioSimilarity,
		Status:             a.Status,
		CreatedAt:          formatMillis(a.CreatedAt),
	}
}

type FingerprintCheckResultDTO struct {
	FingerprintID  string              `json:"fingerprintId"`
	WorkKind       string              `json:"workKind"`
	WorkRef        string              `json:"workRef"`
	KeyframeHashes []string            `json:"keyframeHashes"`
	CollisionFound bool                `json:"collisionFound"`
	Alerts         []CollisionAlertDTO `json:"alerts"`
}

type CreateDMCAClaimRequest struct {
	ClaimantName          string   `json:"claimantName"`
	ClaimantContact       string   `json:"claimantContact"`
	TargetWorkKind        string   `json:"targetWorkKind"`
	TargetWorkRef         string   `json:"targetWorkRef"`
	TargetAuthorAccountID string   `json:"targetAuthorAccountId,omitempty"`
	ClaimBasis            string   `json:"claimBasis"`
	EvidenceSnapshot      string   `json:"evidenceSnapshot"`
	AttachmentKeys        []string `json:"attachmentKeys,omitempty"`
}

type ResolveDMCAClaimRequest struct {
	Status string `json:"status"`
	Note   string `json:"note,omitempty"`
}

type UpdateCollisionAlertRequest struct {
	Status string `json:"status"`
}

type DMCAClaimDTO struct {
	ClaimID          string   `json:"claimId"`
	ClaimantUID      int64    `json:"claimantUid"`
	ClaimantName     string   `json:"claimantName"`
	ClaimantContact  string   `json:"claimantContact"`
	TargetWorkKind   string   `json:"targetWorkKind"`
	TargetWorkRef    string   `json:"targetWorkRef"`
	ClaimBasis       string   `json:"claimBasis"`
	EvidenceSnapshot string   `json:"evidenceSnapshot"`
	AttachmentKeys   []string `json:"attachmentKeys"`
	Status           string   `json:"status"`
	ResolutionNote   string   `json:"resolutionNote,omitempty"`
	CreatedAt        string   `json:"createdAt"`
	ResolvedAt       string   `json:"resolvedAt,omitempty"`
}

func toDMCAClaimDTO(c api.DMCAClaim) DMCAClaimDTO {
	atts := c.AttachmentKeys
	if atts == nil {
		atts = []string{}
	}
	return DMCAClaimDTO{
		ClaimID:          c.ClaimID,
		ClaimantUID:      c.ClaimantUID,
		ClaimantName:     c.ClaimantName,
		ClaimantContact:  c.ClaimantContact,
		TargetWorkKind:   c.TargetWorkKind,
		TargetWorkRef:    c.TargetWorkRef,
		ClaimBasis:       c.ClaimBasis,
		EvidenceSnapshot: c.EvidenceSnapshot,
		AttachmentKeys:   atts,
		Status:           c.Status,
		ResolutionNote:   c.ResolutionNote,
		CreatedAt:        formatMillis(c.CreatedAt),
		ResolvedAt:       formatMillis(c.ResolvedAt),
	}
}
