// Package httpapi implements the HTTP transport handlers and wire DTOs for domains.topics.
package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/api"
)

type UserCardDTO struct {
	UID      int64  `json:"uid"`
	Username string `json:"username,omitempty"`
	Nickname string `json:"nickname,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
}

type CoverUploadSessionRequest struct {
	ContentType string `json:"contentType"`
	MaxBytes    int64  `json:"maxBytes"`
}

type CoverUploadGrantDTO struct {
	AssetKey  string            `json:"assetKey"`
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers,omitempty"`
	ExpiresAt string            `json:"expiresAt"`
	Purpose   string            `json:"purpose"`
}

type EnsureTopicRequest struct {
	Name     string `json:"name"`
	Summary  string `json:"summary"`
	Cover    string `json:"cover"`
	Category string `json:"category"`
}

type PinnedWorkRefDTO struct {
	WorkKind string `json:"workKind"`
	WorkID   string `json:"workId"`
}

type UpdateTopicRequest struct {
	Summary        *string            `json:"summary"`
	Cover          *string            `json:"cover"`
	Category       *string            `json:"category"`
	PinnedWorks    []PinnedWorkRefDTO `json:"pinnedWorks"`
	PinnedWorksSet bool               `json:"-"`
	Locked         *bool              `json:"locked"`
}

type TopicHostDTO struct {
	UID        int64        `json:"uid"`
	User       *UserCardDTO `json:"user,omitempty"`
	AssignedAt string       `json:"assignedAt"`
}

type WorkSummaryDTO struct {
	Kind       string       `json:"kind"`
	ID         string       `json:"id"`
	ShortCode  string       `json:"shortCode,omitempty"`
	Title      string       `json:"title"`
	Summary    string       `json:"summary,omitempty"`
	CoverURL   string       `json:"coverUrl,omitempty"`
	AuthorUID  int64        `json:"authorUid"`
	Author     *UserCardDTO `json:"author,omitempty"`
	Popularity int64        `json:"popularity"`
	CreatedAt  string       `json:"createdAt,omitempty"`
}

type PinnedWorkDTO struct {
	WorkKind string          `json:"workKind"`
	WorkID   string          `json:"workId"`
	Work     *WorkSummaryDTO `json:"work,omitempty"`
}

type TopicSummaryDTO struct {
	TopicID        string  `json:"topicId"`
	Name           string  `json:"name"`
	NormalizedName string  `json:"normalizedName"`
	Summary        string  `json:"summary"`
	Cover          string  `json:"cover,omitempty"`
	Category       string  `json:"category,omitempty"`
	Status         string  `json:"status"`
	Locked         bool    `json:"locked"`
	CreatorUID     int64   `json:"creatorUid"`
	HostCount      int     `json:"hostCount"`
	WorkCount      int64   `json:"workCount"`
	TimelineCount  int64   `json:"timelineCount"`
	ViewCount      int64   `json:"viewCount"`
	HotScore       float64 `json:"hotScore"`
	LastActivityAt string  `json:"lastActivityAt,omitempty"`
	CreatedAt      string  `json:"createdAt"`
	UpdatedAt      string  `json:"updatedAt"`
}

type TopicDetailDTO struct {
	TopicSummaryDTO
	Created      *bool           `json:"created,omitempty"`
	Hosts        []TopicHostDTO  `json:"hosts"`
	PinnedWorks  []PinnedWorkDTO `json:"pinnedWorks"`
	ViewerIsHost bool            `json:"viewerIsHost"`
}

type CreateTimelineEventRequest struct {
	Title          string `json:"title"`
	Summary        string `json:"summary"`
	OccurredAt     string `json:"occurredAt"`
	SortOrder      int    `json:"sortOrder"`
	StageTag       string `json:"stageTag"`
	LinkedWorkKind string `json:"linkedWorkKind"`
	LinkedWorkID   string `json:"linkedWorkId"`
	SourceURL      string `json:"sourceUrl"`
}

type UpdateTimelineEventRequest struct {
	Title          *string `json:"title"`
	Summary        *string `json:"summary"`
	OccurredAt     *string `json:"occurredAt"`
	SortOrder      *int    `json:"sortOrder"`
	StageTag       *string `json:"stageTag"`
	LinkedWorkKind *string `json:"linkedWorkKind"`
	LinkedWorkID   *string `json:"linkedWorkId"`
	SourceURL      *string `json:"sourceUrl"`
}

type TimelineEventDTO struct {
	EventID        string          `json:"eventId"`
	TopicID        string          `json:"topicId"`
	Title          string          `json:"title"`
	Summary        string          `json:"summary"`
	OccurredAt     string          `json:"occurredAt"`
	SortOrder      int             `json:"sortOrder"`
	StageTag       string          `json:"stageTag,omitempty"`
	LinkedWorkKind string          `json:"linkedWorkKind,omitempty"`
	LinkedWorkID   string          `json:"linkedWorkId,omitempty"`
	LinkedWork     *WorkSummaryDTO `json:"linkedWork,omitempty"`
	SourceURL      string          `json:"sourceUrl,omitempty"`
	AuthorUID      int64           `json:"authorUid"`
	Author         *UserCardDTO    `json:"author,omitempty"`
	CreatedAt      string          `json:"createdAt"`
	UpdatedAt      string          `json:"updatedAt"`
}

type AttachWorkRequest struct {
	WorkKind    string `json:"workKind"`
	WorkID      string `json:"workId"`
	Engagement  int64  `json:"engagement"`
	PublishedAt string `json:"publishedAt"`
}

type AttachWorkResultDTO struct {
	TopicID       string  `json:"topicId"`
	WorkKind      string  `json:"workKind"`
	WorkID        string  `json:"workId"`
	Engagement    int64   `json:"engagement"`
	HotScore      float64 `json:"hotScore"`
	TopicHotScore float64 `json:"topicHotScore"`
	TopicWorks    int64   `json:"topicWorkCount"`
	Created       bool    `json:"created"`
	PublishedAt   string  `json:"publishedAt"`
	AttachedAt    string  `json:"attachedAt"`
}

type TopicWorkItemDTO struct {
	TopicID     string          `json:"topicId"`
	WorkKind    string          `json:"workKind"`
	WorkID      string          `json:"workId"`
	AuthorUID   int64           `json:"authorUid"`
	Author      *UserCardDTO    `json:"author,omitempty"`
	Engagement  int64           `json:"engagement"`
	HotScore    float64         `json:"hotScore"`
	Pinned      bool            `json:"pinned"`
	Work        *WorkSummaryDTO `json:"work,omitempty"`
	PublishedAt string          `json:"publishedAt"`
	AttachedAt  string          `json:"attachedAt"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toUserCard(card ProfileCard, ok bool) *UserCardDTO {
	if !ok {
		return nil
	}
	return &UserCardDTO{
		UID:      card.UID,
		Username: card.Username,
		Nickname: card.Nickname,
		Avatar:   card.Avatar,
	}
}

func toWorkSummaryDTO(ws content.WorkSummary, author *UserCardDTO) *WorkSummaryDTO {
	return &WorkSummaryDTO{
		Kind:       ws.Kind,
		ID:         ws.ID,
		ShortCode:  ws.ShortCode,
		Title:      ws.Title,
		Summary:    ws.Summary,
		CoverURL:   ws.CoverURL,
		AuthorUID:  ws.AuthorUID,
		Author:     author,
		Popularity: ws.Popularity,
		CreatedAt:  formatMillis(ws.CreatedAt),
	}
}

func toTopicSummary(t api.Topic) TopicSummaryDTO {
	return TopicSummaryDTO{
		TopicID:        t.TopicID,
		Name:           t.Name,
		NormalizedName: t.NormalizedName,
		Summary:        t.Summary,
		Cover:          t.Cover,
		Category:       t.Category,
		Status:         t.Status,
		Locked:         t.Locked,
		CreatorUID:     t.CreatorUID,
		HostCount:      len(t.Hosts),
		WorkCount:      t.WorkCount,
		TimelineCount:  t.TimelineCount,
		ViewCount:      t.ViewCount,
		HotScore:       t.HotScore,
		LastActivityAt: formatMillis(t.LastActivityAt),
		CreatedAt:      formatMillis(t.CreatedAt),
		UpdatedAt:      formatMillis(t.UpdatedAt),
	}
}

func toTimelineEventDTO(ev api.TimelineEvent, author *UserCardDTO, linked *WorkSummaryDTO) TimelineEventDTO {
	return TimelineEventDTO{
		EventID:        ev.EventID,
		TopicID:        ev.TopicID,
		Title:          ev.Title,
		Summary:        ev.Summary,
		OccurredAt:     formatMillis(ev.OccurredAt),
		SortOrder:      ev.SortOrder,
		StageTag:       ev.StageTag,
		LinkedWorkKind: ev.LinkedWorkKind,
		LinkedWorkID:   ev.LinkedWorkID,
		LinkedWork:     linked,
		SourceURL:      ev.SourceURL,
		AuthorUID:      ev.AuthorUID,
		Author:         author,
		CreatedAt:      formatMillis(ev.CreatedAt),
		UpdatedAt:      formatMillis(ev.UpdatedAt),
	}
}
