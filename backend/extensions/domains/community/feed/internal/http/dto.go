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

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}
