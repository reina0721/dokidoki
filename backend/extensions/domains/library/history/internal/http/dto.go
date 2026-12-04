package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
)

type UpsertHistoryRequest struct {
	Anchor transport.Optional[string] `json:"anchor"`
	Title  transport.Optional[string] `json:"title"`
}

type HistoryEntryData struct {
	TargetType  string  `json:"targetType"`
	TargetID    string  `json:"targetId"`
	Anchor      string  `json:"anchor,omitempty"`
	Title       string  `json:"title,omitempty"`
	Image       string  `json:"image,omitempty"`
	Duration    float64 `json:"duration,omitempty"`
	Uploader    string  `json:"uploader,omitempty"`
	UploaderUID int64   `json:"uploaderUid,omitempty"`
	UpdatedAt   string  `json:"updatedAt,omitempty"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toEntryData(e api.Entry) HistoryEntryData {
	return HistoryEntryData{
		TargetType:  e.TargetType,
		TargetID:    e.TargetID,
		Anchor:      e.Anchor,
		Title:       e.Title,
		Image:       e.Image,
		Duration:    e.Duration,
		Uploader:    e.Uploader,
		UploaderUID: e.UploaderUID,
		UpdatedAt:   formatMillis(e.UpdatedAt),
	}
}
