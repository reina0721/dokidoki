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

type CoverUploadSessionRequest struct {
	ContentType string `json:"contentType"`
}

type CoverUploadGrantData struct {
	AssetKey  string            `json:"assetKey"`
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers,omitempty"`
	ExpiresAt string            `json:"expiresAt"`
}

type FolderData struct {
	FavoriteID      int64  `json:"favoriteId"`
	OwnerUID        int64  `json:"ownerUid"`
	Title           string `json:"title"`
	Description     string `json:"description,omitempty"`
	Cover           string `json:"cover,omitempty"`
	Visibility      string `json:"visibility"`
	SubscriberCount int64  `json:"subscriberCount,omitempty"`
	CreatedAt       string `json:"createdAt,omitempty"`
	UpdatedAt       string `json:"updatedAt,omitempty"`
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

type UpsertItemRequest struct {
	Title      transport.Optional[string] `json:"title"`
	Note       transport.Optional[string] `json:"note"`
	SortWeight transport.Optional[int64]  `json:"sortWeight"`
}

type FavoriteItemData struct {
	FavoriteID       int64   `json:"favoriteId"`
	TargetType       string  `json:"targetType"`
	TargetRef        string  `json:"targetRef"`
	VideoID          int64   `json:"videoId,omitempty"`
	Title            string  `json:"title,omitempty"`
	Summary          string  `json:"summary,omitempty"`
	Cover            string  `json:"cover,omitempty"`
	Duration         float64 `json:"duration,omitempty"`
	AuthorAccountID  string  `json:"authorAccountId,omitempty"`
	AuthorUID        int64   `json:"authorUid,omitempty"`
	Note             string  `json:"note,omitempty"`
	SortWeight       int64   `json:"sortWeight"`
	AddedByAccountID string  `json:"addedByAccountId,omitempty"`
	AddedAt          string  `json:"addedAt,omitempty"`
	UpdatedAt        string  `json:"updatedAt,omitempty"`
	Available        bool    `json:"available"`
}

type ReorderItemRequest struct {
	TargetType string `json:"targetType"`
	TargetRef  string `json:"targetRef"`
	SortWeight *int64 `json:"sortWeight,omitempty"`
}

type ReorderItemsRequest struct {
	Items []ReorderItemRequest `json:"items"`
}

type ReorderItemsData struct {
	FavoriteID   int64 `json:"favoriteId"`
	UpdatedCount int   `json:"updatedCount"`
}

type TransferItemRefRequest struct {
	TargetType string `json:"targetType"`
	TargetRef  string `json:"targetRef"`
}

type BatchTransferRequest struct {
	Mode             string                   `json:"mode"`
	SourceFavoriteID int64                    `json:"sourceFavoriteId"`
	TargetFavoriteID int64                    `json:"targetFavoriteId"`
	Items            []TransferItemRefRequest `json:"items"`
}

type BatchTransferData struct {
	Mode             string `json:"mode"`
	SourceFavoriteID int64  `json:"sourceFavoriteId"`
	TargetFavoriteID int64  `json:"targetFavoriteId"`
	TransferredCount int    `json:"transferredCount"`
	SkippedCount     int    `json:"skippedCount"`
}

type FolderDetailData struct {
	FolderData
	ItemCount    int64              `json:"itemCount"`
	ViewerRole   string             `json:"viewerRole,omitempty"`
	Subscribed   bool               `json:"subscribed"`
	ItemsPreview []FavoriteItemData `json:"itemsPreview"`
}

type SubscriptionStatusData struct {
	FavoriteID      int64 `json:"favoriteId"`
	Subscribed      bool  `json:"subscribed"`
	SubscriberCount int64 `json:"subscriberCount"`
}

type FolderSubscriptionData struct {
	Folder       FolderData `json:"folder"`
	SubscribedAt string     `json:"subscribedAt,omitempty"`
}

type UpsertCollaboratorRequest struct {
	Role string `json:"role"`
}

type CollaboratorData struct {
	FavoriteID      int64  `json:"favoriteId"`
	CollaboratorUID int64  `json:"collaboratorUid"`
	Role            string `json:"role"`
	CreatedAt       string `json:"createdAt,omitempty"`
	UpdatedAt       string `json:"updatedAt,omitempty"`
}

type ActivityLogData struct {
	LogID      string `json:"logId"`
	FavoriteID int64  `json:"favoriteId"`
	ActorUID   int64  `json:"actorUid,omitempty"`
	Action     string `json:"action"`
	TargetType string `json:"targetType,omitempty"`
	TargetRef  string `json:"targetRef,omitempty"`
	TargetUID  int64  `json:"targetUid,omitempty"`
	Detail     string `json:"detail,omitempty"`
	CreatedAt  string `json:"createdAt,omitempty"`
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

func toFavoriteItemData(it api.FavoriteItem) FavoriteItemData {
	return FavoriteItemData{
		FavoriteID:       it.FavoriteID,
		TargetType:       it.TargetType,
		TargetRef:        it.TargetRef,
		VideoID:          it.VideoID,
		Title:            it.Title,
		Summary:          it.Summary,
		Cover:            it.Cover,
		Duration:         it.Duration,
		AuthorAccountID:  it.AuthorAccountID,
		AuthorUID:        it.AuthorUID,
		Note:             it.Note,
		SortWeight:       it.SortWeight,
		AddedByAccountID: it.AddedByAccountID,
		AddedAt:          formatMillis(it.AddedAt),
		UpdatedAt:        formatMillis(it.UpdatedAt),
		Available:        it.Available,
	}
}

func toFolderData(f api.Folder) FolderData {
	return FolderData{
		FavoriteID:      f.FavoriteID,
		OwnerUID:        f.OwnerUID,
		Title:           f.Title,
		Description:     f.Description,
		Cover:           f.Cover,
		Visibility:      f.Visibility,
		SubscriberCount: f.SubscriberCount,
		CreatedAt:       formatMillis(f.CreatedAt),
		UpdatedAt:       formatMillis(f.UpdatedAt),
	}
}

func toFolderDetailData(d api.FolderDetail) FolderDetailData {
	preview := make([]FavoriteItemData, 0, len(d.ItemsPreview))
	for _, it := range d.ItemsPreview {
		preview = append(preview, toFavoriteItemData(it))
	}
	return FolderDetailData{
		FolderData:   toFolderData(d.Folder),
		ItemCount:    d.ItemCount,
		ViewerRole:   d.ViewerRole,
		Subscribed:   d.Subscribed,
		ItemsPreview: preview,
	}
}

func toCollaboratorData(c api.Collaborator) CollaboratorData {
	return CollaboratorData{
		FavoriteID:      c.FavoriteID,
		CollaboratorUID: c.CollaboratorUID,
		Role:            c.Role,
		CreatedAt:       formatMillis(c.CreatedAt),
		UpdatedAt:       formatMillis(c.UpdatedAt),
	}
}

func toActivityLogData(l api.ActivityLog) ActivityLogData {
	return ActivityLogData{
		LogID:      l.LogID,
		FavoriteID: l.FavoriteID,
		ActorUID:   l.ActorUID,
		Action:     l.Action,
		TargetType: l.TargetType,
		TargetRef:  l.TargetRef,
		TargetUID:  l.TargetUID,
		Detail:     l.Detail,
		CreatedAt:  formatMillis(l.CreatedAt),
	}
}
