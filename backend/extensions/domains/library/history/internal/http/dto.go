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
	VideoUUID         string           `json:"videoUuid"`
	VideoID           int64            `json:"videoId,omitempty"`
	Part              PartProgressData `json:"part"`
	Accepted          bool             `json:"accepted"`
	Persisted         bool             `json:"persisted"`
	WatchLaterRemoved bool             `json:"watchLaterRemoved,omitempty"`
}

type PlaybackProgressData struct {
	VideoUUID  string                      `json:"videoUuid"`
	VideoID    int64                       `json:"videoId,omitempty"`
	LastPartID string                      `json:"lastPartId"`
	Parts      map[string]PartProgressData `json:"parts"`
	UpdatedAt  string                      `json:"updatedAt,omitempty"`
}

type EnqueueWatchLaterRequest struct {
	Title transport.Optional[string] `json:"title"`
	Cover transport.Optional[string] `json:"cover"`
	Note  transport.Optional[string] `json:"note"`
}

type WatchLaterItemData struct {
	TargetType string `json:"targetType"`
	TargetID   string `json:"targetId"`
	Position   int64  `json:"position"`
	Title      string `json:"title,omitempty"`
	Cover      string `json:"cover,omitempty"`
	Note       string `json:"note,omitempty"`
	AddedAt    string `json:"addedAt,omitempty"`
	UpdatedAt  string `json:"updatedAt,omitempty"`
}

type ReorderWatchLaterItemRequest struct {
	TargetType string `json:"targetType"`
	TargetID   string `json:"targetId"`
	Position   *int64 `json:"position,omitempty"`
}

type ReorderWatchLaterRequest struct {
	Items []ReorderWatchLaterItemRequest `json:"items"`
}

type ReorderWatchLaterData struct {
	UpdatedCount int `json:"updatedCount"`
}

type SyncConsumptionProgressRequest struct {
	ReadPercent            float64 `json:"readPercent"`
	ParagraphHash          string  `json:"paragraphHash,omitempty"`
	PositionSeconds        float64 `json:"positionSeconds"`
	DurationSeconds        float64 `json:"durationSeconds"`
	WatchedDurationSeconds float64 `json:"watchedDurationSeconds"`
	Completed              bool    `json:"completed"`
	Title                  string  `json:"title,omitempty"`
	DeviceID               string  `json:"deviceId,omitempty"`
	ClientUpdatedAt        int64   `json:"clientUpdatedAt"`
}

type ConsumptionProgressData struct {
	TargetType             string  `json:"targetType"`
	TargetID               string  `json:"targetId"`
	ReadPercent            float64 `json:"readPercent,omitempty"`
	ParagraphHash          string  `json:"paragraphHash,omitempty"`
	PositionSeconds        float64 `json:"positionSeconds,omitempty"`
	DurationSeconds        float64 `json:"durationSeconds,omitempty"`
	WatchedDurationSeconds float64 `json:"watchedDurationSeconds,omitempty"`
	Completed              bool    `json:"completed"`
	Title                  string  `json:"title,omitempty"`
	DeviceID               string  `json:"deviceId,omitempty"`
	ClientUpdatedAt        int64   `json:"clientUpdatedAt"`
	UpdatedAt              string  `json:"updatedAt,omitempty"`
}

type SyncConsumptionProgressData struct {
	Progress          ConsumptionProgressData `json:"progress"`
	Accepted          bool                    `json:"accepted"`
	Persisted         bool                    `json:"persisted"`
	WatchLaterRemoved bool                    `json:"watchLaterRemoved,omitempty"`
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

func toWatchLaterItemData(w api.WatchLaterItem) WatchLaterItemData {
	return WatchLaterItemData{
		TargetType: w.TargetType,
		TargetID:   w.TargetID,
		Position:   w.Position,
		Title:      w.Title,
		Cover:      w.Cover,
		Note:       w.Note,
		AddedAt:    formatMillis(w.AddedAt),
		UpdatedAt:  formatMillis(w.UpdatedAt),
	}
}

func toConsumptionProgressData(c api.ConsumptionProgress) ConsumptionProgressData {
	return ConsumptionProgressData{
		TargetType:             c.TargetType,
		TargetID:               c.TargetID,
		ReadPercent:            c.ReadPercent,
		ParagraphHash:          c.ParagraphHash,
		PositionSeconds:        c.PositionSeconds,
		DurationSeconds:        c.DurationSeconds,
		WatchedDurationSeconds: c.WatchedDurationSeconds,
		Completed:              c.Completed,
		Title:                  c.Title,
		DeviceID:               c.DeviceID,
		ClientUpdatedAt:        c.ClientUpdatedAt,
		UpdatedAt:              formatMillis(c.UpdatedAt),
	}
}
