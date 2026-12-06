package store

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type exportedHistoryItem struct {
	TargetType string `json:"targetType"`
	TargetID   string `json:"targetId"`
	Anchor     string `json:"anchor,omitempty"`
	Title      string `json:"title,omitempty"`
	UpdatedAt  int64  `json:"updatedAt"`
}

type exportedPartProgress struct {
	PartID          string  `json:"partId"`
	PositionSeconds float64 `json:"positionSeconds"`
	DurationSeconds float64 `json:"durationSeconds"`
	Completed       bool    `json:"completed"`
	DeviceID        string  `json:"deviceId,omitempty"`
	ClientUpdatedAt int64   `json:"clientUpdatedAt"`
	UpdatedAt       int64   `json:"updatedAt"`
}

type exportedPlaybackProgress struct {
	VideoUUID  string                          `json:"videoUuid"`
	VideoID    int64                           `json:"videoId,omitempty"`
	LastPartID string                          `json:"lastPartId"`
	Parts      map[string]exportedPartProgress `json:"parts"`
	UpdatedAt  int64                           `json:"updatedAt"`
}

// ExportAccountHistory serializes one account's browsing history and playback progress for dataexport.sources@1.
func ExportAccountHistory(ctx context.Context, conn dbconn.Connection, accountID string) ([]byte, error) {
	db, err := database(conn)
	if err != nil {
		return nil, err
	}

	histCur, err := db.Collection("browsing-histories").Find(
		ctx,
		bson.M{"accountId": accountID},
		options.Find().SetSort(bson.D{{Key: "updatedAt", Value: -1}}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = histCur.Close(ctx) // Export history cursor drained or errored; close failure does not alter decoded records.
	}()
	browsing := make([]exportedHistoryItem, 0)
	for histCur.Next(ctx) {
		var row historyDoc
		if err := histCur.Decode(&row); err != nil {
			return nil, err
		}
		browsing = append(browsing, exportedHistoryItem{
			TargetType: row.TargetType,
			TargetID:   row.TargetID,
			Anchor:     row.Anchor,
			Title:      row.Title,
			UpdatedAt:  row.UpdatedAt,
		})
	}
	if err := histCur.Err(); err != nil {
		return nil, err
	}

	progCur, err := db.Collection(collectionPlaybackProgress).Find(
		ctx,
		bson.M{"accountId": accountID},
		options.Find().SetSort(bson.D{{Key: "updatedAt", Value: -1}}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = progCur.Close(ctx) // Export progress cursor drained or errored; close failure does not alter decoded records.
	}()
	progress := make([]exportedPlaybackProgress, 0)
	for progCur.Next(ctx) {
		var row playbackProgressDoc
		if err := progCur.Decode(&row); err != nil {
			return nil, err
		}
		parts := make(map[string]exportedPartProgress, len(row.Parts))
		for k, v := range row.Parts {
			parts[k] = exportedPartProgress{
				PartID:          v.PartID,
				PositionSeconds: v.PositionSeconds,
				DurationSeconds: v.DurationSeconds,
				Completed:       v.Completed,
				DeviceID:        v.DeviceID,
				ClientUpdatedAt: v.ClientUpdatedAt,
				UpdatedAt:       v.UpdatedAt,
			}
		}
		progress = append(progress, exportedPlaybackProgress{
			VideoUUID:  row.VideoUUID,
			VideoID:    row.VideoID,
			LastPartID: row.LastPartID,
			Parts:      parts,
			UpdatedAt:  row.UpdatedAt,
		})
	}
	if err := progCur.Err(); err != nil {
		return nil, err
	}

	return json.MarshalIndent(map[string]any{
		"browsingHistory":  browsing,
		"playbackProgress": progress,
	}, "", "  ")
}
