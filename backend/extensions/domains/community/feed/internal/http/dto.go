package httpapi

import "time"

type FeedVideoData struct {
	VideoUUID        string  `json:"videoUuid,omitempty"`
	VideoID          int64   `json:"videoId"`
	Title            string  `json:"title"`
	Cover            string  `json:"cover,omitempty"`
	Description      string  `json:"description,omitempty"`
	Duration         float64 `json:"duration"`
	WatchedCount     int64   `json:"watchedCount"`
	Partition        string  `json:"partition,omitempty"`
	UploaderUID      int64   `json:"uploaderUid"`
	UploaderUsername string  `json:"uploaderUsername,omitempty"`
	UploaderNickname string  `json:"uploaderNickname,omitempty"`
	UploaderAvatar   string  `json:"uploaderAvatar,omitempty"`
	UploaderAlias    string  `json:"uploaderAlias,omitempty"`
	UploadedAt       string  `json:"uploadedAt,omitempty"`
	UpdatedAt        string  `json:"updatedAt,omitempty"`
}

type FeedMomentData struct {
	MomentID       string `json:"momentId"`
	AuthorUID      int64  `json:"authorUid"`
	AuthorUsername string `json:"authorUsername,omitempty"`
	AuthorNickname string `json:"authorNickname,omitempty"`
	AuthorAvatar   string `json:"authorAvatar,omitempty"`
	AuthorAlias    string `json:"authorAlias,omitempty"`
	Kind           string `json:"kind"`
	Title          string `json:"title,omitempty"`
	Body           string `json:"body,omitempty"`
	CoverURL       string `json:"coverUrl,omitempty"`
	MediaCount     int    `json:"mediaCount"`
	Visibility     string `json:"visibility"`
	RepostCount    int64  `json:"repostCount"`
	CommentCount   int64  `json:"commentCount"`
	CreatedAt      string `json:"createdAt,omitempty"`
}

type FeedContentData struct {
	Kind           string         `json:"kind"`
	ItemID         string         `json:"itemId"`
	ShortCode      string         `json:"shortCode,omitempty"`
	Title          string         `json:"title,omitempty"`
	Summary        string         `json:"summary,omitempty"`
	CoverURL       string         `json:"coverUrl,omitempty"`
	AuthorUID      int64          `json:"authorUid"`
	AuthorUsername string         `json:"authorUsername,omitempty"`
	AuthorNickname string         `json:"authorNickname,omitempty"`
	AuthorAvatar   string         `json:"authorAvatar,omitempty"`
	AuthorAlias    string         `json:"authorAlias,omitempty"`
	Partition      string         `json:"partition,omitempty"`
	Tags           []string       `json:"tags,omitempty"`
	CreatedAt      string         `json:"createdAt,omitempty"`
	Extra          map[string]any `json:"extra,omitempty"`
}

type SponsoredInfoDTO struct {
	IsSponsored     bool   `json:"isSponsored"`
	Badge           string `json:"badge"`
	DisclosureText  string `json:"disclosureText"`
	CampaignID      string `json:"campaignId"`
	CreativeID      string `json:"creativeId"`
	ImpressionToken string `json:"impressionToken"`
	LandingURL      string `json:"landingUrl,omitempty"`
}

type UnifiedFeedItem struct {
	ItemType  string            `json:"itemType"`
	ID        string            `json:"id"`
	CreatedAt string            `json:"createdAt,omitempty"`
	Video     *FeedVideoData    `json:"video,omitempty"`
	Moment    *FeedMomentData   `json:"moment,omitempty"`
	Content   *FeedContentData  `json:"content,omitempty"`
	Sponsored *SponsoredInfoDTO `json:"sponsored,omitempty"`
}

type UpdateWatermarkRequest struct {
	Kind       string `json:"kind"`
	LastReadAt int64  `json:"lastReadAt"`
	LastItemID string `json:"lastItemId,omitempty"`
}

type FeedWatermarkData struct {
	Kind       string `json:"kind"`
	LastReadAt int64  `json:"lastReadAt"`
	LastItemID string `json:"lastItemId,omitempty"`
	UpdatedAt  string `json:"updatedAt,omitempty"`
}

type FeedUnreadCountData struct {
	Kind        string `json:"kind"`
	UnreadCount int    `json:"unreadCount"`
	Capped      bool   `json:"capped"`
	LastReadAt  int64  `json:"lastReadAt"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}
