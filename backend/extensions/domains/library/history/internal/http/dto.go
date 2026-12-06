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

type SyncPlaybackProgressRequest struct {
	PartID          string  `json:"partId"`
	PositionSeconds float64 `json:"positionSeconds"`
	DurationSeconds float64 `json:"durationSeconds"`
	Completed       bool    `json:"completed"`
	DeviceID        string  `json:"deviceId,omitempty"`
	ClientUpdatedAt int64   `json:"clientUpdatedAt"`
}

type PartProgressData struct {
	PartID          string  `json:"partId"`
	PositionSeconds float64 `json:"positionSeconds"`
	DurationSeconds float64 `json:"durationSeconds"`
	Completed       bool    `json:"completed"`
	DeviceID        string  `json:"deviceId,omitempty"`
	ClientUpdatedAt int64   `json:"clientUpdatedAt"`
	UpdatedAt       string  `json:"updatedAt,omitempty"`
}

type SyncPlaybackProgressData struct {
	VideoUUID string           `json:"videoUuid"`
	VideoID   int64            `json:"videoId,omitempty"`
	Part      PartProgressData `json:"part"`
	Accepted  bool             `json:"accepted"`
	Persisted bool             `json:"persisted"`
}

type PlaybackProgressData struct {
	VideoUUID  string                      `json:"videoUuid"`
	VideoID    int64                       `json:"videoId,omitempty"`
	LastPartID string                      `json:"lastPartId"`
	Parts      map[string]PartProgressData `json:"parts"`
	UpdatedAt  string                      `json:"updatedAt,omitempty"`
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

func toPartProgressData(p api.PartProgress) PartProgressData {
	return PartProgressData{
		PartID:          p.PartID,
		PositionSeconds: p.PositionSeconds,
		DurationSeconds: p.DurationSeconds,
		Completed:       p.Completed,
		DeviceID:        p.DeviceID,
		ClientUpdatedAt: p.ClientUpdatedAt,
		UpdatedAt:       formatMillis(p.UpdatedAt),
	}
}

func toPlaybackProgressData(p api.PlaybackProgress) PlaybackProgressData {
	parts := make(map[string]PartProgressData, len(p.Parts))
	for k, v := range p.Parts {
		parts[k] = toPartProgressData(v)
	}
	return PlaybackProgressData{
		VideoUUID:  p.VideoUUID,
		VideoID:    p.VideoID,
		LastPartID: p.LastPartID,
		Parts:      parts,
		UpdatedAt:  formatMillis(p.UpdatedAt),
	}
}
