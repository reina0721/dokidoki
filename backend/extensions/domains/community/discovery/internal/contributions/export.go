package contributions

import (
	"encoding/json"
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
)

// marshalExportBundle serializes ExportBundle as camelCase JSON without introducing
// wire json tags on non-HTTP structs.
func marshalExportBundle(bundle api.ExportBundle) ([]byte, error) {
	interactions := make([]map[string]any, 0, len(bundle.Interactions))
	for _, inter := range bundle.Interactions {
		tags := slices.Clone(inter.Tags)
		if tags == nil {
			tags = []string{}
		}
		item := map[string]any{
			"itemKey":   inter.ItemKey,
			"kind":      inter.Kind,
			"targetId":  inter.TargetID,
			"signal":    inter.Signal,
			"weight":    inter.Weight,
			"tags":      tags,
			"createdAt": inter.CreatedAt,
		}
		if inter.Partition != "" {
			item["partition"] = inter.Partition
		}
		if inter.SubPartition != "" {
			item["subPartition"] = inter.SubPartition
		}
		interactions = append(interactions, item)
	}

	exposures := make([]map[string]any, 0, len(bundle.Exposures))
	for _, exp := range bundle.Exposures {
		exposures = append(exposures, map[string]any{
			"itemKey":   exp.ItemKey,
			"servedAt":  exp.ServedAt,
			"expiresAt": exp.ExpiresAt,
		})
	}

	negatives := make([]map[string]any, 0, len(bundle.NegativeSignals))
	for _, sig := range bundle.NegativeSignals {
		item := map[string]any{
			"feedbackId": sig.FeedbackID,
			"action":     sig.Action,
			"createdAt":  sig.CreatedAt,
		}
		if sig.TargetKind != "" {
			item["targetKind"] = sig.TargetKind
		}
		if sig.TargetID != "" {
			item["targetId"] = sig.TargetID
		}
		if sig.AuthorAccountID != "" {
			item["authorAccountId"] = sig.AuthorAccountID
		}
		if sig.AuthorUID > 0 {
			item["authorUid"] = sig.AuthorUID
		}
		if sig.Tag != "" {
			item["tag"] = sig.Tag
		}
		if sig.Topic != "" {
			item["topic"] = sig.Topic
		}
		negatives = append(negatives, item)
	}

	geoItems := make([]map[string]any, 0, len(bundle.GeoItems))
	for _, g := range bundle.GeoItems {
		geoItems = append(geoItems, map[string]any{
			"geoItemId": g.GeoItemID,
			"kind":      g.Kind,
			"targetId":  g.TargetID,
			"title":     g.Title,
			"summary":   g.Summary,
			"cityCode":  g.CityCode,
			"placeName": g.PlaceName,
			"lat":       g.Lat,
			"lng":       g.Lng,
			"geohash5":  g.GeoHash5,
			"createdAt": g.CreatedAt,
		})
	}

	return json.MarshalIndent(map[string]any{
		"interactions":    interactions,
		"exposures":       exposures,
		"negativeSignals": negatives,
		"geoItems":        geoItems,
	}, "", "  ")
}
