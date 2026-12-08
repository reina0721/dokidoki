package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
)

type draftDoc struct {
	DraftID         string         `store:"draftId"`
	AuthorAccountID string         `store:"authorAccountId"`
	AuthorUID       int64          `store:"authorUid"`
	Kind            string         `store:"kind"`
	Title           string         `store:"title"`
	Summary         string         `store:"summary,omitempty"`
	Body            string         `store:"body,omitempty"`
	CoverAssetKey   string         `store:"coverAssetKey,omitempty"`
	Partition       string         `store:"partition,omitempty"`
	SubPartition    string         `store:"subPartition,omitempty"`
	Visibility      string         `store:"visibility,omitempty"`
	Tags            []string       `store:"tags,omitempty"`
	MediaKeys       []string       `store:"mediaKeys,omitempty"`
	Metadata        map[string]any `store:"metadata,omitempty"`
	Status          string         `store:"status"`
	CurrentVersion  int            `store:"currentVersion"`
	CreatedAt       int64          `store:"createdAt"`
	UpdatedAt       int64          `store:"updatedAt"`
}

func toAPIDraft(d draftDoc) api.Draft {
	tags := slices.Clone(d.Tags)
	if tags == nil {
		tags = []string{}
	}
	media := slices.Clone(d.MediaKeys)
	if media == nil {
		media = []string{}
	}
	return api.Draft{
		DraftID:         d.DraftID,
		AuthorAccountID: d.AuthorAccountID,
		AuthorUID:       d.AuthorUID,
		Kind:            d.Kind,
		Title:           d.Title,
		Summary:         d.Summary,
		Body:            d.Body,
		CoverAssetKey:   d.CoverAssetKey,
		Partition:       d.Partition,
		SubPartition:    d.SubPartition,
		Visibility:      d.Visibility,
		Tags:            tags,
		MediaKeys:       media,
		Metadata:        d.Metadata,
		Status:          d.Status,
		CurrentVersion:  d.CurrentVersion,
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}

type draftVersionDoc struct {
	VersionID           string         `store:"versionId"`
	DraftID             string         `store:"draftId"`
	AuthorAccountID     string         `store:"authorAccountId"`
	VersionNumber       int            `store:"versionNumber"`
	Title               string         `store:"title"`
	Summary             string         `store:"summary,omitempty"`
	Body                string         `store:"body,omitempty"`
	CoverAssetKey       string         `store:"coverAssetKey,omitempty"`
	Partition           string         `store:"partition,omitempty"`
	SubPartition        string         `store:"subPartition,omitempty"`
	Visibility          string         `store:"visibility,omitempty"`
	Tags                []string       `store:"tags,omitempty"`
	MediaKeys           []string       `store:"mediaKeys,omitempty"`
	Metadata            map[string]any `store:"metadata,omitempty"`
	ChangeNote          string         `store:"changeNote,omitempty"`
	RestoredFromVersion int            `store:"restoredFromVersion,omitempty"`
	CreatedAt           int64          `store:"createdAt"`
}

func toAPIDraftVersion(d draftVersionDoc) api.DraftVersion {
	tags := slices.Clone(d.Tags)
	if tags == nil {
		tags = []string{}
	}
	media := slices.Clone(d.MediaKeys)
	if media == nil {
		media = []string{}
	}
	return api.DraftVersion{
		VersionID:           d.VersionID,
		DraftID:             d.DraftID,
		AuthorAccountID:     d.AuthorAccountID,
		VersionNumber:       d.VersionNumber,
		Title:               d.Title,
		Summary:             d.Summary,
		Body:                d.Body,
		CoverAssetKey:       d.CoverAssetKey,
		Partition:           d.Partition,
		SubPartition:        d.SubPartition,
		Visibility:          d.Visibility,
		Tags:                tags,
		MediaKeys:           media,
		Metadata:            d.Metadata,
		ChangeNote:          d.ChangeNote,
		RestoredFromVersion: d.RestoredFromVersion,
		CreatedAt:           d.CreatedAt,
	}
}

type scheduleDoc struct {
	ScheduleID      string `store:"scheduleId"`
	AuthorAccountID string `store:"authorAccountId"`
	AuthorUID       int64  `store:"authorUid"`
	Kind            string `store:"kind"`
	TargetID        string `store:"targetId,omitempty"`
	DraftID         string `store:"draftId,omitempty"`
	Title           string `store:"title,omitempty"`
	ScheduledAt     int64  `store:"scheduledAt"`
	Status          string `store:"status"`
	PublishedID     string `store:"publishedId,omitempty"`
	FailureCode     string `store:"failureCode,omitempty"`
	Payload         []byte `store:"payload,omitempty"`
	CreatedAt       int64  `store:"createdAt"`
	UpdatedAt       int64  `store:"updatedAt"`
	PublishedAt     int64  `store:"publishedAt,omitempty"`
}

func toAPISchedule(d scheduleDoc) api.Schedule {
	return api.Schedule{
		ScheduleID:      d.ScheduleID,
		AuthorAccountID: d.AuthorAccountID,
		AuthorUID:       d.AuthorUID,
		Kind:            d.Kind,
		TargetID:        d.TargetID,
		DraftID:         d.DraftID,
		Title:           d.Title,
		ScheduledAt:     d.ScheduledAt,
		Status:          d.Status,
		PublishedID:     d.PublishedID,
		FailureCode:     d.FailureCode,
		Payload:         slices.Clone(d.Payload),
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
		PublishedAt:     d.PublishedAt,
	}
}

type partSourceDoc struct {
	PartID   int     `store:"partId"`
	Title    string  `store:"title,omitempty"`
	Link     string  `store:"link"`
	Duration float64 `store:"duration,omitempty"`
}

type sourceReplacementDoc struct {
	ReplacementID   string          `store:"replacementId"`
	VideoUUID       string          `store:"videoUuid"`
	VideoID         int64           `store:"videoId,omitempty"`
	ShortCode       string          `store:"shortCode,omitempty"`
	AuthorAccountID string          `store:"authorAccountId"`
	AuthorUID       int64           `store:"authorUid"`
	Parts           []partSourceDoc `store:"parts"`
	ChangeSummary   string          `store:"changeSummary,omitempty"`
	Status          string          `store:"status"`
	ReviewNote      string          `store:"reviewNote,omitempty"`
	ReviewerID      string          `store:"reviewerId,omitempty"`
	CreatedAt       int64           `store:"createdAt"`
	ReviewedAt      int64           `store:"reviewedAt,omitempty"`
}

func toAPISourceReplacement(d sourceReplacementDoc) api.SourceReplacement {
	parts := make([]api.PartSource, len(d.Parts))
	for i, p := range d.Parts {
		parts[i] = api.PartSource{
			PartID:   p.PartID,
			Title:    p.Title,
			Link:     p.Link,
			Duration: p.Duration,
		}
	}
	return api.SourceReplacement{
		ReplacementID:   d.ReplacementID,
		VideoUUID:       d.VideoUUID,
		VideoID:         d.VideoID,
		ShortCode:       d.ShortCode,
		AuthorAccountID: d.AuthorAccountID,
		AuthorUID:       d.AuthorUID,
		Parts:           parts,
		ChangeSummary:   d.ChangeSummary,
		Status:          d.Status,
		ReviewNote:      d.ReviewNote,
		ReviewerID:      d.ReviewerID,
		CreatedAt:       d.CreatedAt,
		ReviewedAt:      d.ReviewedAt,
	}
}

type coverExperimentDoc struct {
	ExperimentID     string  `store:"experimentId"`
	AuthorAccountID  string  `store:"authorAccountId"`
	AuthorUID        int64   `store:"authorUid"`
	WorkKind         string  `store:"workKind"`
	WorkRef          string  `store:"workRef"`
	VariantACoverKey string  `store:"variantACoverKey"`
	VariantBCoverKey string  `store:"variantBCoverKey"`
	TargetSampleSize int64   `store:"targetSampleSize"`
	Status           string  `store:"status"`
	ExposuresA       int64   `store:"exposuresA"`
	ClicksA          int64   `store:"clicksA"`
	ExposuresB       int64   `store:"exposuresB"`
	ClicksB          int64   `store:"clicksB"`
	WinnerVariant    string  `store:"winnerVariant,omitempty"`
	CTRA             float64 `store:"ctrA,omitempty"`
	CTRB             float64 `store:"ctrB,omitempty"`
	ZScore           float64 `store:"zScore,omitempty"`
	Confidence       float64 `store:"confidence,omitempty"`
	CreatedAt        int64   `store:"createdAt"`
	UpdatedAt        int64   `store:"updatedAt"`
	ConcludedAt      int64   `store:"concludedAt,omitempty"`
}

func toAPICoverExperiment(d coverExperimentDoc) api.CoverExperiment {
	return api.CoverExperiment{
		ExperimentID:     d.ExperimentID,
		AuthorAccountID:  d.AuthorAccountID,
		AuthorUID:        d.AuthorUID,
		WorkKind:         d.WorkKind,
		WorkRef:          d.WorkRef,
		VariantACoverKey: d.VariantACoverKey,
		VariantBCoverKey: d.VariantBCoverKey,
		TargetSampleSize: d.TargetSampleSize,
		Status:           d.Status,
		ExposuresA:       d.ExposuresA,
		ClicksA:          d.ClicksA,
		ExposuresB:       d.ExposuresB,
		ClicksB:          d.ClicksB,
		WinnerVariant:    d.WinnerVariant,
		CTRA:             d.CTRA,
		CTRB:             d.CTRB,
		ZScore:           d.ZScore,
		Confidence:       d.Confidence,
		CreatedAt:        d.CreatedAt,
		UpdatedAt:        d.UpdatedAt,
		ConcludedAt:      d.ConcludedAt,
	}
}

type watermarkTemplateDoc struct {
	AuthorAccountID string  `store:"authorAccountId"`
	Enabled         bool    `store:"enabled"`
	Position        string  `store:"position"`
	Text            string  `store:"text,omitempty"`
	ImageAssetKey   string  `store:"imageAssetKey,omitempty"`
	Opacity         float64 `store:"opacity"`
	Scale           float64 `store:"scale"`
	UpdatedAt       int64   `store:"updatedAt"`
}

func toAPIWatermarkTemplate(d watermarkTemplateDoc) api.WatermarkTemplate {
	return api.WatermarkTemplate{
		AuthorAccountID: d.AuthorAccountID,
		Enabled:         d.Enabled,
		Position:        d.Position,
		Text:            d.Text,
		ImageAssetKey:   d.ImageAssetKey,
		Opacity:         d.Opacity,
		Scale:           d.Scale,
		UpdatedAt:       d.UpdatedAt,
	}
}

type blockedWordsDoc struct {
	AuthorAccountID string   `store:"authorAccountId"`
	Words           []string `store:"words"`
	UpdatedAt       int64    `store:"updatedAt"`
}

type interactionItemDoc struct {
	ItemID          string `store:"itemId"`
	AuthorAccountID string `store:"authorAccountId"`
	Kind            string `store:"kind"`
	WorkKind        string `store:"workKind"`
	WorkRef         string `store:"workRef"`
	WorkTitle       string `store:"workTitle,omitempty"`
	SenderAccountID string `store:"senderAccountId,omitempty"`
	SenderUID       int64  `store:"senderUid,omitempty"`
	SenderName      string `store:"senderName,omitempty"`
	Body            string `store:"body"`
	Unread          bool   `store:"unread"`
	Pinned          bool   `store:"pinned"`
	Approved        bool   `store:"approved"`
	Deleted         bool   `store:"deleted"`
	CreatedAt       int64  `store:"createdAt"`
	UpdatedAt       int64  `store:"updatedAt"`
}

func toAPIInteractionItem(d interactionItemDoc) api.InteractionItem {
	return api.InteractionItem{
		ItemID:          d.ItemID,
		AuthorAccountID: d.AuthorAccountID,
		Kind:            d.Kind,
		WorkKind:        d.WorkKind,
		WorkRef:         d.WorkRef,
		WorkTitle:       d.WorkTitle,
		SenderAccountID: d.SenderAccountID,
		SenderUID:       d.SenderUID,
		SenderName:      d.SenderName,
		Body:            d.Body,
		Unread:          d.Unread,
		Pinned:          d.Pinned,
		Approved:        d.Approved,
		Deleted:         d.Deleted,
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}

type dailyMetricDoc struct {
	Date            string `store:"date"`
	AuthorAccountID string `store:"authorAccountId"`
	NewFollowers    int64  `store:"newFollowers"`
	Unfollowers     int64  `store:"unfollowers"`
	Impressions     int64  `store:"impressions"`
	Views           int64  `store:"views"`
	Reads           int64  `store:"reads"`
	Likes           int64  `store:"likes"`
	Coins           int64  `store:"coins"`
	Favorites       int64  `store:"favorites"`
	Reposts         int64  `store:"reposts"`
	Comments        int64  `store:"comments"`
	UpdatedAt       int64  `store:"updatedAt"`
}

func toAPIDailyMetric(d dailyMetricDoc) api.DailyMetric {
	return api.DailyMetric{
		Date:            d.Date,
		AuthorAccountID: d.AuthorAccountID,
		NewFollowers:    d.NewFollowers,
		Unfollowers:     d.Unfollowers,
		NetFollowers:    d.NewFollowers - d.Unfollowers,
		Impressions:     d.Impressions,
		Views:           d.Views,
		Reads:           d.Reads,
		Likes:           d.Likes,
		Coins:           d.Coins,
		Favorites:       d.Favorites,
		Reposts:         d.Reposts,
		Comments:        d.Comments,
	}
}

type trafficSourcesDoc struct {
	Feed     int64 `store:"feed"`
	Search   int64 `store:"search"`
	Ranking  int64 `store:"ranking"`
	Related  int64 `store:"related"`
	External int64 `store:"external"`
	Direct   int64 `store:"direct"`
}

type workFunnelDoc struct {
	AuthorAccountID string            `store:"authorAccountId"`
	WorkKind        string            `store:"workKind"`
	WorkRef         string            `store:"workRef"`
	Impressions     int64             `store:"impressions"`
	Clicks          int64             `store:"clicks"`
	Buckets         map[string]int64  `store:"buckets,omitempty"`
	Sources         trafficSourcesDoc `store:"sources"`
	UpdatedAt       int64             `store:"updatedAt"`
}

type deviceDistDoc struct {
	Web     int64 `store:"web"`
	IOS     int64 `store:"ios"`
	Android int64 `store:"android"`
	TV      int64 `store:"tv"`
	Other   int64 `store:"other"`
}

type audienceProfileDoc struct {
	Date             string           `store:"date"`
	AuthorAccountID  string           `store:"authorAccountId"`
	ActiveHours      map[string]int64 `store:"activeHours,omitempty"`
	Devices          deviceDistDoc    `store:"devices"`
	NewViewers       int64            `store:"newViewers"`
	ReturningViewers int64            `store:"returningViewers"`
	InterestTags     map[string]int64 `store:"interestTags,omitempty"`
	UpdatedAt        int64            `store:"updatedAt"`
}

type reportExportDoc struct {
	ExportID        string `store:"exportId"`
	AuthorAccountID string `store:"authorAccountId"`
	Format          string `store:"format"`
	Range           string `store:"range"`
	Status          string `store:"status"`
	ObjectKey       string `store:"objectKey,omitempty"`
	ContentType     string `store:"contentType,omitempty"`
	SizeBytes       int64  `store:"sizeBytes,omitempty"`
	JobID           string `store:"jobId,omitempty"`
	FailureCode     string `store:"failureCode,omitempty"`
	CreatedAt       int64  `store:"createdAt"`
	UpdatedAt       int64  `store:"updatedAt"`
	CompletedAt     int64  `store:"completedAt,omitempty"`
}

func toAPIReportExport(d reportExportDoc) api.ReportExport {
	return api.ReportExport{
		ExportID:        d.ExportID,
		AuthorAccountID: d.AuthorAccountID,
		Format:          d.Format,
		Range:           d.Range,
		Status:          d.Status,
		ObjectKey:       d.ObjectKey,
		ContentType:     d.ContentType,
		SizeBytes:       d.SizeBytes,
		JobID:           d.JobID,
		FailureCode:     d.FailureCode,
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
		CompletedAt:     d.CompletedAt,
	}
}

type copyrightDeclDoc struct {
	AuthorAccountID string `store:"authorAccountId"`
	WorkKind        string `store:"workKind"`
	WorkRef         string `store:"workRef"`
	Declaration     string `store:"declaration"`
	CCLicense       string `store:"ccLicense"`
	SourceAuthor    string `store:"sourceAuthor,omitempty"`
	SourceURL       string `store:"sourceUrl,omitempty"`
	UpdatedAt       int64  `store:"updatedAt"`
}

func toAPICopyrightDecl(d copyrightDeclDoc) api.CopyrightDeclaration {
	return api.CopyrightDeclaration{
		AuthorAccountID: d.AuthorAccountID,
		WorkKind:        d.WorkKind,
		WorkRef:         d.WorkRef,
		Declaration:     d.Declaration,
		CCLicense:       d.CCLicense,
		SourceAuthor:    d.SourceAuthor,
		SourceURL:       d.SourceURL,
		UpdatedAt:       d.UpdatedAt,
	}
}

type fingerprintDoc struct {
	FingerprintID   string    `store:"fingerprintId"`
	AuthorAccountID string    `store:"authorAccountId"`
	WorkKind        string    `store:"workKind"`
	WorkRef         string    `store:"workRef"`
	KeyframeHashes  []string  `store:"keyframeHashes,omitempty"`
	AudioSignature  []float64 `store:"audioSignature,omitempty"`
	CreatedAt       int64     `store:"createdAt"`
	UpdatedAt       int64     `store:"updatedAt"`
}

func toAPIFingerprint(d fingerprintDoc) api.FingerprintRecord {
	return api.FingerprintRecord{
		FingerprintID:   d.FingerprintID,
		AuthorAccountID: d.AuthorAccountID,
		WorkKind:        d.WorkKind,
		WorkRef:         d.WorkRef,
		KeyframeHashes:  slices.Clone(d.KeyframeHashes),
		AudioSignature:  slices.Clone(d.AudioSignature),
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}

type collisionAlertDoc struct {
	AlertID                string  `store:"alertId"`
	OwnerAccountID         string  `store:"ownerAccountId"`
	SourceWorkKind         string  `store:"sourceWorkKind"`
	SourceWorkRef          string  `store:"sourceWorkRef"`
	MatchedWorkKind        string  `store:"matchedWorkKind"`
	MatchedWorkRef         string  `store:"matchedWorkRef"`
	MatchedAuthorAccountID string  `store:"matchedAuthorAccountId"`
	MinHammingDistance     int     `store:"minHammingDistance"`
	AudioSimilarity        float64 `store:"audioSimilarity"`
	Status                 string  `store:"status"`
	CreatedAt              int64   `store:"createdAt"`
}

func toAPICollisionAlert(d collisionAlertDoc) api.CollisionAlert {
	return api.CollisionAlert{
		AlertID:                d.AlertID,
		OwnerAccountID:         d.OwnerAccountID,
		SourceWorkKind:         d.SourceWorkKind,
		SourceWorkRef:          d.SourceWorkRef,
		MatchedWorkKind:        d.MatchedWorkKind,
		MatchedWorkRef:         d.MatchedWorkRef,
		MatchedAuthorAccountID: d.MatchedAuthorAccountID,
		MinHammingDistance:     d.MinHammingDistance,
		AudioSimilarity:        d.AudioSimilarity,
		Status:                 d.Status,
		CreatedAt:              d.CreatedAt,
	}
}

type dmcaClaimDoc struct {
	ClaimID               string   `store:"claimId"`
	ClaimantAccountID     string   `store:"claimantAccountId"`
	ClaimantUID           int64    `store:"claimantUid"`
	ClaimantName          string   `store:"claimantName"`
	ClaimantContact       string   `store:"claimantContact"`
	TargetWorkKind        string   `store:"targetWorkKind"`
	TargetWorkRef         string   `store:"targetWorkRef"`
	TargetAuthorAccountID string   `store:"targetAuthorAccountId,omitempty"`
	ClaimBasis            string   `store:"claimBasis"`
	EvidenceSnapshot      string   `store:"evidenceSnapshot"`
	AttachmentKeys        []string `store:"attachmentKeys,omitempty"`
	Status                string   `store:"status"`
	ResolutionNote        string   `store:"resolutionNote,omitempty"`
	ResolverID            string   `store:"resolverId,omitempty"`
	CreatedAt             int64    `store:"createdAt"`
	ResolvedAt            int64    `store:"resolvedAt,omitempty"`
}

func toAPIDMCAClaim(d dmcaClaimDoc) api.DMCAClaim {
	atts := slices.Clone(d.AttachmentKeys)
	if atts == nil {
		atts = []string{}
	}
	return api.DMCAClaim{
		ClaimID:               d.ClaimID,
		ClaimantAccountID:     d.ClaimantAccountID,
		ClaimantUID:           d.ClaimantUID,
		ClaimantName:          d.ClaimantName,
		ClaimantContact:       d.ClaimantContact,
		TargetWorkKind:        d.TargetWorkKind,
		TargetWorkRef:         d.TargetWorkRef,
		TargetAuthorAccountID: d.TargetAuthorAccountID,
		ClaimBasis:            d.ClaimBasis,
		EvidenceSnapshot:      d.EvidenceSnapshot,
		AttachmentKeys:        atts,
		Status:                d.Status,
		ResolutionNote:        d.ResolutionNote,
		ResolverID:            d.ResolverID,
		CreatedAt:             d.CreatedAt,
		ResolvedAt:            d.ResolvedAt,
	}
}
