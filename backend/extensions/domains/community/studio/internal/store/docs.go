package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
)

type draftDoc struct {
	DraftID         string         `bson:"draftId"`
	AuthorAccountID string         `bson:"authorAccountId"`
	AuthorUID       int64          `bson:"authorUid"`
	Kind            string         `bson:"kind"`
	Title           string         `bson:"title"`
	Summary         string         `bson:"summary,omitempty"`
	Body            string         `bson:"body,omitempty"`
	CoverAssetKey   string         `bson:"coverAssetKey,omitempty"`
	Partition       string         `bson:"partition,omitempty"`
	SubPartition    string         `bson:"subPartition,omitempty"`
	Visibility      string         `bson:"visibility,omitempty"`
	Tags            []string       `bson:"tags,omitempty"`
	MediaKeys       []string       `bson:"mediaKeys,omitempty"`
	Metadata        map[string]any `bson:"metadata,omitempty"`
	Status          string         `bson:"status"`
	CurrentVersion  int            `bson:"currentVersion"`
	CreatedAt       int64          `bson:"createdAt"`
	UpdatedAt       int64          `bson:"updatedAt"`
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
	VersionID           string         `bson:"versionId"`
	DraftID             string         `bson:"draftId"`
	AuthorAccountID     string         `bson:"authorAccountId"`
	VersionNumber       int            `bson:"versionNumber"`
	Title               string         `bson:"title"`
	Summary             string         `bson:"summary,omitempty"`
	Body                string         `bson:"body,omitempty"`
	CoverAssetKey       string         `bson:"coverAssetKey,omitempty"`
	Partition           string         `bson:"partition,omitempty"`
	SubPartition        string         `bson:"subPartition,omitempty"`
	Visibility          string         `bson:"visibility,omitempty"`
	Tags                []string       `bson:"tags,omitempty"`
	MediaKeys           []string       `bson:"mediaKeys,omitempty"`
	Metadata            map[string]any `bson:"metadata,omitempty"`
	ChangeNote          string         `bson:"changeNote,omitempty"`
	RestoredFromVersion int            `bson:"restoredFromVersion,omitempty"`
	CreatedAt           int64          `bson:"createdAt"`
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
	ScheduleID      string `bson:"scheduleId"`
	AuthorAccountID string `bson:"authorAccountId"`
	AuthorUID       int64  `bson:"authorUid"`
	Kind            string `bson:"kind"`
	TargetID        string `bson:"targetId,omitempty"`
	DraftID         string `bson:"draftId,omitempty"`
	Title           string `bson:"title,omitempty"`
	ScheduledAt     int64  `bson:"scheduledAt"`
	Status          string `bson:"status"`
	PublishedID     string `bson:"publishedId,omitempty"`
	FailureCode     string `bson:"failureCode,omitempty"`
	Payload         []byte `bson:"payload,omitempty"`
	CreatedAt       int64  `bson:"createdAt"`
	UpdatedAt       int64  `bson:"updatedAt"`
	PublishedAt     int64  `bson:"publishedAt,omitempty"`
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
	PartID   int     `bson:"partId"`
	Title    string  `bson:"title,omitempty"`
	Link     string  `bson:"link"`
	Duration float64 `bson:"duration,omitempty"`
}

type sourceReplacementDoc struct {
	ReplacementID   string          `bson:"replacementId"`
	VideoUUID       string          `bson:"videoUuid"`
	VideoID         int64           `bson:"videoId,omitempty"`
	ShortCode       string          `bson:"shortCode,omitempty"`
	AuthorAccountID string          `bson:"authorAccountId"`
	AuthorUID       int64           `bson:"authorUid"`
	Parts           []partSourceDoc `bson:"parts"`
	ChangeSummary   string          `bson:"changeSummary,omitempty"`
	Status          string          `bson:"status"`
	ReviewNote      string          `bson:"reviewNote,omitempty"`
	ReviewerID      string          `bson:"reviewerId,omitempty"`
	CreatedAt       int64           `bson:"createdAt"`
	ReviewedAt      int64           `bson:"reviewedAt,omitempty"`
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
	ExperimentID     string  `bson:"experimentId"`
	AuthorAccountID  string  `bson:"authorAccountId"`
	AuthorUID        int64   `bson:"authorUid"`
	WorkKind         string  `bson:"workKind"`
	WorkRef          string  `bson:"workRef"`
	VariantACoverKey string  `bson:"variantACoverKey"`
	VariantBCoverKey string  `bson:"variantBCoverKey"`
	TargetSampleSize int64   `bson:"targetSampleSize"`
	Status           string  `bson:"status"`
	ExposuresA       int64   `bson:"exposuresA"`
	ClicksA          int64   `bson:"clicksA"`
	ExposuresB       int64   `bson:"exposuresB"`
	ClicksB          int64   `bson:"clicksB"`
	WinnerVariant    string  `bson:"winnerVariant,omitempty"`
	CTRA             float64 `bson:"ctrA,omitempty"`
	CTRB             float64 `bson:"ctrB,omitempty"`
	ZScore           float64 `bson:"zScore,omitempty"`
	Confidence       float64 `bson:"confidence,omitempty"`
	CreatedAt        int64   `bson:"createdAt"`
	UpdatedAt        int64   `bson:"updatedAt"`
	ConcludedAt      int64   `bson:"concludedAt,omitempty"`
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
	AuthorAccountID string  `bson:"authorAccountId"`
	Enabled         bool    `bson:"enabled"`
	Position        string  `bson:"position"`
	Text            string  `bson:"text,omitempty"`
	ImageAssetKey   string  `bson:"imageAssetKey,omitempty"`
	Opacity         float64 `bson:"opacity"`
	Scale           float64 `bson:"scale"`
	UpdatedAt       int64   `bson:"updatedAt"`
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
	AuthorAccountID string   `bson:"authorAccountId"`
	Words           []string `bson:"words"`
	UpdatedAt       int64    `bson:"updatedAt"`
}

type interactionItemDoc struct {
	ItemID          string `bson:"itemId"`
	AuthorAccountID string `bson:"authorAccountId"`
	Kind            string `bson:"kind"`
	WorkKind        string `bson:"workKind"`
	WorkRef         string `bson:"workRef"`
	WorkTitle       string `bson:"workTitle,omitempty"`
	SenderAccountID string `bson:"senderAccountId,omitempty"`
	SenderUID       int64  `bson:"senderUid,omitempty"`
	SenderName      string `bson:"senderName,omitempty"`
	Body            string `bson:"body"`
	Unread          bool   `bson:"unread"`
	Pinned          bool   `bson:"pinned"`
	Approved        bool   `bson:"approved"`
	Deleted         bool   `bson:"deleted"`
	CreatedAt       int64  `bson:"createdAt"`
	UpdatedAt       int64  `bson:"updatedAt"`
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
	Date            string `bson:"date"`
	AuthorAccountID string `bson:"authorAccountId"`
	NewFollowers    int64  `bson:"newFollowers"`
	Unfollowers     int64  `bson:"unfollowers"`
	Impressions     int64  `bson:"impressions"`
	Views           int64  `bson:"views"`
	Reads           int64  `bson:"reads"`
	Likes           int64  `bson:"likes"`
	Coins           int64  `bson:"coins"`
	Favorites       int64  `bson:"favorites"`
	Reposts         int64  `bson:"reposts"`
	Comments        int64  `bson:"comments"`
	UpdatedAt       int64  `bson:"updatedAt"`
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
	Feed     int64 `bson:"feed"`
	Search   int64 `bson:"search"`
	Ranking  int64 `bson:"ranking"`
	Related  int64 `bson:"related"`
	External int64 `bson:"external"`
	Direct   int64 `bson:"direct"`
}

type workFunnelDoc struct {
	AuthorAccountID string            `bson:"authorAccountId"`
	WorkKind        string            `bson:"workKind"`
	WorkRef         string            `bson:"workRef"`
	Impressions     int64             `bson:"impressions"`
	Clicks          int64             `bson:"clicks"`
	Buckets         map[string]int64  `bson:"buckets,omitempty"`
	Sources         trafficSourcesDoc `bson:"sources"`
	UpdatedAt       int64             `bson:"updatedAt"`
}

type deviceDistDoc struct {
	Web     int64 `bson:"web"`
	IOS     int64 `bson:"ios"`
	Android int64 `bson:"android"`
	TV      int64 `bson:"tv"`
	Other   int64 `bson:"other"`
}

type audienceProfileDoc struct {
	Date             string           `bson:"date"`
	AuthorAccountID  string           `bson:"authorAccountId"`
	ActiveHours      map[string]int64 `bson:"activeHours,omitempty"`
	Devices          deviceDistDoc    `bson:"devices"`
	NewViewers       int64            `bson:"newViewers"`
	ReturningViewers int64            `bson:"returningViewers"`
	InterestTags     map[string]int64 `bson:"interestTags,omitempty"`
	UpdatedAt        int64            `bson:"updatedAt"`
}

type reportExportDoc struct {
	ExportID        string `bson:"exportId"`
	AuthorAccountID string `bson:"authorAccountId"`
	Format          string `bson:"format"`
	Range           string `bson:"range"`
	Status          string `bson:"status"`
	ObjectKey       string `bson:"objectKey,omitempty"`
	ContentType     string `bson:"contentType,omitempty"`
	SizeBytes       int64  `bson:"sizeBytes,omitempty"`
	JobID           string `bson:"jobId,omitempty"`
	FailureCode     string `bson:"failureCode,omitempty"`
	CreatedAt       int64  `bson:"createdAt"`
	UpdatedAt       int64  `bson:"updatedAt"`
	CompletedAt     int64  `bson:"completedAt,omitempty"`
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
	AuthorAccountID string `bson:"authorAccountId"`
	WorkKind        string `bson:"workKind"`
	WorkRef         string `bson:"workRef"`
	Declaration     string `bson:"declaration"`
	CCLicense       string `bson:"ccLicense"`
	SourceAuthor    string `bson:"sourceAuthor,omitempty"`
	SourceURL       string `bson:"sourceUrl,omitempty"`
	UpdatedAt       int64  `bson:"updatedAt"`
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
	FingerprintID   string    `bson:"fingerprintId"`
	AuthorAccountID string    `bson:"authorAccountId"`
	WorkKind        string    `bson:"workKind"`
	WorkRef         string    `bson:"workRef"`
	KeyframeHashes  []string  `bson:"keyframeHashes,omitempty"`
	AudioSignature  []float64 `bson:"audioSignature,omitempty"`
	CreatedAt       int64     `bson:"createdAt"`
	UpdatedAt       int64     `bson:"updatedAt"`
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
	AlertID                string  `bson:"alertId"`
	OwnerAccountID         string  `bson:"ownerAccountId"`
	SourceWorkKind         string  `bson:"sourceWorkKind"`
	SourceWorkRef          string  `bson:"sourceWorkRef"`
	MatchedWorkKind        string  `bson:"matchedWorkKind"`
	MatchedWorkRef         string  `bson:"matchedWorkRef"`
	MatchedAuthorAccountID string  `bson:"matchedAuthorAccountId"`
	MinHammingDistance     int     `bson:"minHammingDistance"`
	AudioSimilarity        float64 `bson:"audioSimilarity"`
	Status                 string  `bson:"status"`
	CreatedAt              int64   `bson:"createdAt"`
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
	ClaimID               string   `bson:"claimId"`
	ClaimantAccountID     string   `bson:"claimantAccountId"`
	ClaimantUID           int64    `bson:"claimantUid"`
	ClaimantName          string   `bson:"claimantName"`
	ClaimantContact       string   `bson:"claimantContact"`
	TargetWorkKind        string   `bson:"targetWorkKind"`
	TargetWorkRef         string   `bson:"targetWorkRef"`
	TargetAuthorAccountID string   `bson:"targetAuthorAccountId,omitempty"`
	ClaimBasis            string   `bson:"claimBasis"`
	EvidenceSnapshot      string   `bson:"evidenceSnapshot"`
	AttachmentKeys        []string `bson:"attachmentKeys,omitempty"`
	Status                string   `bson:"status"`
	ResolutionNote        string   `bson:"resolutionNote,omitempty"`
	ResolverID            string   `bson:"resolverId,omitempty"`
	CreatedAt             int64    `bson:"createdAt"`
	ResolvedAt            int64    `bson:"resolvedAt,omitempty"`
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
