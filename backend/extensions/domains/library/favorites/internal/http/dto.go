package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
)

type CreateFolderRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Cover       string `json:"cover"`
	Visibility  string `json:"visibility"`
}

type UpdateFolderRequest struct {
	Title       transport.Optional[string] `json:"title"`
	Description transport.Optional[string] `json:"description"`
	Cover       transport.Optional[string] `json:"cover"`
	Visibility  transport.Optional[string] `json:"visibility"`
}

type FolderData struct {
	FavoriteID  int64  `json:"favoriteId"`
	OwnerUID    int64  `json:"ownerUid"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Cover       string `json:"cover,omitempty"`
	Visibility  string `json:"visibility"`
	CreatedAt   string `json:"createdAt,omitempty"`
	UpdatedAt   string `json:"updatedAt,omitempty"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

type FavoriteVideoData struct {
	FavoriteID      int64   `json:"favoriteId"`
	VideoUUID       string  `json:"videoUuid"`
	VideoID         int64   `json:"videoId"`
	Title           string  `json:"title,omitempty"`
	Cover           string  `json:"cover,omitempty"`
	Duration        float64 `json:"duration,omitempty"`
	AuthorAccountID string  `json:"authorAccountId,omitempty"`
	AuthorUID       int64   `json:"authorUid,omitempty"`
	AddedAt         string  `json:"addedAt,omitempty"`
}

func toFavoriteVideoData(v api.FavoriteVideo) FavoriteVideoData {
	return FavoriteVideoData{
		FavoriteID:      v.FavoriteID,
		VideoUUID:       v.VideoUUID,
		VideoID:         v.VideoID,
		Title:           v.Title,
		Cover:           v.Cover,
		Duration:        v.Duration,
		AuthorAccountID: v.AuthorAccountID,
		AuthorUID:       v.AuthorUID,
		AddedAt:         formatMillis(v.AddedAt),
	}
}

func toFolderData(f api.Folder) FolderData {
	return FolderData{
		FavoriteID:  f.FavoriteID,
		OwnerUID:    f.OwnerUID,
		Title:       f.Title,
		Description: f.Description,
		Cover:       f.Cover,
		Visibility:  f.Visibility,
		CreatedAt:   formatMillis(f.CreatedAt),
		UpdatedAt:   formatMillis(f.UpdatedAt),
	}
}
