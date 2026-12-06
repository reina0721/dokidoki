package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/collections/api"
)

type EpisodeDTO struct {
	VideoUUID     string  `json:"videoUuid"`
	VideoID       int64   `json:"videoId,omitempty"`
	EpisodeNumber int     `json:"episodeNumber"`
	SortOrder     int     `json:"sortOrder"`
	CustomTitle   string  `json:"customTitle,omitempty"`
	VideoTitle    string  `json:"videoTitle,omitempty"`
	VideoCover    string  `json:"videoCover,omitempty"`
	Duration      float64 `json:"duration,omitempty"`
}

type SeasonDTO struct {
	SeasonNumber int          `json:"seasonNumber"`
	Title        string       `json:"title"`
	Episodes     []EpisodeDTO `json:"episodes"`
}

type CreateCollectionRequest struct {
	Kind        string      `json:"kind,omitempty"`
	Title       string      `json:"title"`
	Description string      `json:"description,omitempty"`
	Cover       string      `json:"cover,omitempty"`
	Visibility  string      `json:"visibility,omitempty"`
	Seasons     []SeasonDTO `json:"seasons,omitempty"`
}

type UpdateCollectionRequest struct {
	Kind        transport.Optional[string] `json:"kind"`
	Title       transport.Optional[string] `json:"title"`
	Description transport.Optional[string] `json:"description"`
	Cover       transport.Optional[string] `json:"cover"`
	Visibility  transport.Optional[string] `json:"visibility"`
}

type PutSeasonsRequest struct {
	Seasons []SeasonDTO `json:"seasons"`
}

type CoverUploadGrantData struct {
	AssetKey  string            `json:"assetKey"`
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	ExpiresAt string            `json:"expiresAt"`
}

type OwnerData struct {
	UID      int64  `json:"uid"`
	Username string `json:"username,omitempty"`
	Nickname string `json:"nickname,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
}

type CollectionData struct {
	CollectionID    string      `json:"collectionId"`
	Owner           OwnerData   `json:"owner"`
	Kind            string      `json:"kind"`
	Title           string      `json:"title"`
	Description     string      `json:"description,omitempty"`
	Cover           string      `json:"cover,omitempty"`
	Visibility      string      `json:"visibility"`
	Seasons         []SeasonDTO `json:"seasons"`
	SubscriberCount int64       `json:"subscriberCount"`
	IsSubscribed    bool        `json:"isSubscribed,omitempty"`
	CreatedAt       string      `json:"createdAt,omitempty"`
	UpdatedAt       string      `json:"updatedAt,omitempty"`
}

type SubscriptionData struct {
	CollectionID    string `json:"collectionId"`
	Subscribed      bool   `json:"subscribed"`
	SubscriberCount int64  `json:"subscriberCount"`
}

type SubscriptionItemData struct {
	Collection   CollectionData `json:"collection"`
	SubscribedAt string         `json:"subscribedAt,omitempty"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toCollectionData(c api.Collection, owner *ProfileCard, cards map[string]VideoCard, subscribed bool) CollectionData {
	seasons := make([]SeasonDTO, 0, len(c.Seasons))
	for _, s := range c.Seasons {
		eps := make([]EpisodeDTO, 0, len(s.Episodes))
		for _, ep := range s.Episodes {
			dto := EpisodeDTO{
				VideoUUID:     ep.VideoUUID,
				EpisodeNumber: ep.EpisodeNumber,
				SortOrder:     ep.SortOrder,
				CustomTitle:   ep.CustomTitle,
			}
			if card, ok := cards[ep.VideoUUID]; ok {
				dto.VideoID = card.VideoID
				dto.VideoTitle = card.Title
				dto.VideoCover = card.Cover
				dto.Duration = card.Duration
			}
			eps = append(eps, dto)
		}
		seasons = append(seasons, SeasonDTO{
			SeasonNumber: s.SeasonNumber,
			Title:        s.Title,
			Episodes:     eps,
		})
	}
	od := OwnerData{UID: c.OwnerUID}
	if owner != nil {
		od.Username = owner.Username
		od.Nickname = owner.Nickname
		od.Avatar = owner.Avatar
		if od.UID == 0 {
			od.UID = owner.UID
		}
	}
	return CollectionData{
		CollectionID:    c.CollectionID,
		Owner:           od,
		Kind:            c.Kind,
		Title:           c.Title,
		Description:     c.Description,
		Cover:           c.Cover,
		Visibility:      c.Visibility,
		Seasons:         seasons,
		SubscriberCount: c.SubscriberCount,
		IsSubscribed:    subscribed,
		CreatedAt:       formatMillis(c.CreatedAt),
		UpdatedAt:       formatMillis(c.UpdatedAt),
	}
}
