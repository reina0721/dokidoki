package store

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// ExportAccountHistory serializes one account's browsing history, playback progress,
// watch-later queue, and cross-genre consumption progress for dataexport.sources@1.
func ExportAccountHistory(ctx context.Context, conn docconn.Connection, accountID string) ([]byte, error) {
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
	browsing := make([]map[string]any, 0)
	for histCur.Next(ctx) {
		var row historyDoc
		if err := histCur.Decode(&row); err != nil {
			return nil, err
		}
		item := map[string]any{
			"targetType": row.TargetType,
			"targetId":   row.TargetID,
			"updatedAt":  row.UpdatedAt,
		}
		if row.Anchor != "" {
			item["anchor"] = row.Anchor
		}
		if row.Title != "" {
			item["title"] = row.Title
		}
		browsing = append(browsing, item)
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
	progress := make([]map[string]any, 0)
	for progCur.Next(ctx) {
		var row playbackProgressDoc
		if err := progCur.Decode(&row); err != nil {
			return nil, err
		}
		parts := make(map[string]map[string]any, len(row.Parts))
		for k, v := range row.Parts {
			pm := map[string]any{
				"partId":          v.PartID,
				"positionSeconds": v.PositionSeconds,
				"durationSeconds": v.DurationSeconds,
				"completed":       v.Completed,
				"clientUpdatedAt": v.ClientUpdatedAt,
				"updatedAt":       v.UpdatedAt,
			}
			if v.DeviceID != "" {
				pm["deviceId"] = v.DeviceID
			}
			parts[k] = pm
		}
		entry := map[string]any{
			"videoUuid":  row.VideoUUID,
			"lastPartId": row.LastPartID,
			"parts":      parts,
			"updatedAt":  row.UpdatedAt,
		}
		if row.VideoID > 0 {
			entry["videoId"] = row.VideoID
		}
		progress = append(progress, entry)
	}
	if err := progCur.Err(); err != nil {
		return nil, err
	}

	wlCur, err := db.Collection(collectionWatchLater).Find(
		ctx,
		bson.M{"accountId": accountID},
		options.Find().SetSort(bson.D{{Key: "position", Value: 1}, {Key: "addedAt", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = wlCur.Close(ctx) // Export watch-later cursor drained or errored; close failure does not alter decoded records.
	}()
	watchLater := make([]map[string]any, 0)
	for wlCur.Next(ctx) {
		var row watchLaterDoc
		if err := wlCur.Decode(&row); err != nil {
			return nil, err
		}
		item := map[string]any{
			"targetType": row.TargetType,
			"targetId":   row.TargetID,
			"position":   row.Position,
			"addedAt":    row.AddedAt,
			"updatedAt":  row.UpdatedAt,
		}
		if row.Title != "" {
			item["title"] = row.Title
		}
		if row.Cover != "" {
			item["cover"] = row.Cover
		}
		if row.Note != "" {
			item["note"] = row.Note
		}
		watchLater = append(watchLater, item)
	}
	if err := wlCur.Err(); err != nil {
		return nil, err
	}

	consCur, err := db.Collection(collectionConsumptionProgress).Find(
		ctx,
		bson.M{"accountId": accountID},
		options.Find().SetSort(bson.D{{Key: "updatedAt", Value: -1}}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = consCur.Close(ctx) // Export consumption cursor drained or errored; close failure does not alter decoded records.
	}()
	consumption := make([]map[string]any, 0)
	for consCur.Next(ctx) {
		var row consumptionDoc
		if err := consCur.Decode(&row); err != nil {
			return nil, err
		}
		item := map[string]any{
			"targetType":      row.TargetType,
			"targetId":        row.TargetID,
			"completed":       row.Completed,
			"clientUpdatedAt": row.ClientUpdatedAt,
			"updatedAt":       row.UpdatedAt,
		}
		if row.ReadPercent > 0 {
			item["readPercent"] = row.ReadPercent
		}
		if row.ParagraphHash != "" {
			item["paragraphHash"] = row.ParagraphHash
		}
		if row.PositionSeconds > 0 {
			item["positionSeconds"] = row.PositionSeconds
		}
		if row.DurationSeconds > 0 {
			item["durationSeconds"] = row.DurationSeconds
		}
		if row.WatchedDurationSeconds > 0 {
			item["watchedDurationSeconds"] = row.WatchedDurationSeconds
		}
		if row.Title != "" {
			item["title"] = row.Title
		}
		if row.DeviceID != "" {
			item["deviceId"] = row.DeviceID
		}
		consumption = append(consumption, item)
	}
	if err := consCur.Err(); err != nil {
		return nil, err
	}

	return json.MarshalIndent(map[string]any{
		"browsingHistory":     browsing,
		"playbackProgress":    progress,
		"watchLater":          watchLater,
		"consumptionProgress": consumption,
	}, "", "  ")
}
