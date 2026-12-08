package store

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

// ExportAccountHistory serializes one account's browsing history, playback progress,
// watch-later queue, and cross-genre consumption progress for dataexport.sources@1.
func ExportAccountHistory(ctx context.Context, ds datastore.Store, accountID string) ([]byte, error) {
	if ds == nil {
		return nil, errorsUnavailable()
	}

	var histDocs []historyDoc
	if err := ds.Collection("browsing-histories").Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("updatedAt")}},
		&histDocs,
	); err != nil {
		return nil, err
	}
	browsing := make([]map[string]any, 0, len(histDocs))
	for _, row := range histDocs {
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

	var progDocs []playbackProgressDoc
	if err := ds.Collection(collectionPlaybackProgress).Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("updatedAt")}},
		&progDocs,
	); err != nil {
		return nil, err
	}
	progress := make([]map[string]any, 0, len(progDocs))
	for _, row := range progDocs {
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

	var wlDocs []watchLaterDoc
	if err := ds.Collection(collectionWatchLater).Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("position"), datastore.Asc("addedAt")}},
		&wlDocs,
	); err != nil {
		return nil, err
	}
	watchLater := make([]map[string]any, 0, len(wlDocs))
	for _, row := range wlDocs {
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

	var consDocs []consumptionDoc
	if err := ds.Collection(collectionConsumptionProgress).Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("updatedAt")}},
		&consDocs,
	); err != nil {
		return nil, err
	}
	consumption := make([]map[string]any, 0, len(consDocs))
	for _, row := range consDocs {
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

	return json.MarshalIndent(map[string]any{
		"browsingHistory":     browsing,
		"playbackProgress":    progress,
		"watchLater":          watchLater,
		"consumptionProgress": consumption,
	}, "", "  ")
}

func errorsUnavailable() error {
	_, err := collection(nil, "")
	return err
}
