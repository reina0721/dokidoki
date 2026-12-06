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
	UploaderUID      int64   `json:"uploaderUid"`
	UploaderUsername string  `json:"uploaderUsername,omitempty"`
	UploaderNickname string  `json:"uploaderNickname,omitempty"`
	UploaderAvatar   string  `json:"uploaderAvatar,omitempty"`
	UploadedAt       string  `json:"uploadedAt,omitempty"`
	UpdatedAt        string  `json:"updatedAt,omitempty"`
}

type FeedMomentData struct {
	MomentID       string `json:"momentId"`
	AuthorUID      int64  `json:"authorUid"`
	AuthorUsername string `json:"authorUsername,omitempty"`
	AuthorNickname string `json:"authorNickname,omitempty"`
	AuthorAvatar   string `json:"authorAvatar,omitempty"`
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

type UnifiedFeedItem struct {
	ItemType  string          `json:"itemType"`
	ID        string          `json:"id"`
	CreatedAt string          `json:"createdAt,omitempty"`
	Video     *FeedVideoData  `json:"video,omitempty"`
	Moment    *FeedMomentData `json:"moment,omitempty"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}
