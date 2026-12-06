package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
)

type LocalizedNameDTO struct {
	Locale      string   `json:"locale"`
	PrimaryName string   `json:"primaryName"`
	Aliases     []string `json:"aliases,omitempty"`
}

type CreateTagRequest struct {
	DefaultLocale string             `json:"defaultLocale"`
	Names         []LocalizedNameDTO `json:"names"`
}

type UpdateTagRequest struct {
	DefaultLocale string             `json:"defaultLocale,omitempty"`
	Names         []LocalizedNameDTO `json:"names"`
}

type TagData struct {
	TagID         int64              `json:"tagId"`
	DefaultLocale string             `json:"defaultLocale"`
	DisplayName   string             `json:"displayName"`
	DisplayLocale string             `json:"displayLocale"`
	Names         []LocalizedNameDTO `json:"names"`
	CreatedAt     string             `json:"createdAt,omitempty"`
	UpdatedAt     string             `json:"updatedAt,omitempty"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toTagData(t api.Tag) TagData {
	names := make([]LocalizedNameDTO, 0, len(t.Names))
	for _, n := range t.Names {
		names = append(names, LocalizedNameDTO{
			Locale:      n.Locale,
			PrimaryName: n.PrimaryName,
			Aliases:     n.Aliases,
		})
	}
	return TagData{
		TagID:         t.TagID,
		DefaultLocale: t.DefaultLocale,
		DisplayName:   t.DisplayName,
		DisplayLocale: t.DisplayLocale,
		Names:         names,
		CreatedAt:     formatMillis(t.CreatedAt),
		UpdatedAt:     formatMillis(t.UpdatedAt),
	}
}
