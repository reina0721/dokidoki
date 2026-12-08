package store

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/api"
)

type topicHostDoc struct {
	AccountID           string `store:"accountId"`
	UID                 int64  `store:"uid"`
	AssignedByAccountID string `store:"assignedByAccountId,omitempty"`
	AssignedAt          int64  `store:"assignedAt"`
}

type pinnedWorkDoc struct {
	WorkKind string `store:"workKind"`
	WorkID   string `store:"workId"`
}

type topicDoc struct {
	TopicID          string          `store:"topicId"`
	Name             string          `store:"name"`
	NormalizedName   string          `store:"normalizedName"`
	Summary          string          `store:"summary"`
	Cover            string          `store:"cover,omitempty"`
	Category         string          `store:"category,omitempty"`
	Status           string          `store:"status"`
	Locked           bool            `store:"locked"`
	Hosts            []topicHostDoc  `store:"hosts"`
	PinnedWorks      []pinnedWorkDoc `store:"pinnedWorks"`
	CreatorAccountID string          `store:"creatorAccountId,omitempty"`
	CreatorUID       int64           `store:"creatorUid"`
	WorkCount        int64           `store:"workCount"`
	TimelineCount    int64           `store:"timelineCount"`
	ViewCount        int64           `store:"viewCount"`
	HotScore         float64         `store:"hotScore"`
	LastActivityAt   int64           `store:"lastActivityAt"`
	CreatedAt        int64           `store:"createdAt"`
	UpdatedAt        int64           `store:"updatedAt"`
}

type timelineEventDoc struct {
	EventID         string `store:"eventId"`
	TopicID         string `store:"topicId"`
	Title           string `store:"title"`
	Summary         string `store:"summary"`
	OccurredAt      int64  `store:"occurredAt"`
	SortOrder       int    `store:"sortOrder"`
	StageTag        string `store:"stageTag,omitempty"`
	LinkedWorkKind  string `store:"linkedWorkKind,omitempty"`
	LinkedWorkID    string `store:"linkedWorkId,omitempty"`
	SourceURL       string `store:"sourceUrl,omitempty"`
	AuthorAccountID string `store:"authorAccountId,omitempty"`
	AuthorUID       int64  `store:"authorUid"`
	CreatedAt       int64  `store:"createdAt"`
	UpdatedAt       int64  `store:"updatedAt"`
}

type workLinkDoc struct {
	TopicID         string  `store:"topicId"`
	WorkKind        string  `store:"workKind"`
	WorkID          string  `store:"workId"`
	AuthorAccountID string  `store:"authorAccountId,omitempty"`
	AuthorUID       int64   `store:"authorUid"`
	Engagement      int64   `store:"engagement"`
	HotScore        float64 `store:"hotScore"`
	PublishedAt     int64   `store:"publishedAt"`
	CreatedAt       int64   `store:"createdAt"`
	UpdatedAt       int64   `store:"updatedAt"`
}

func toTopicDoc(t api.Topic) topicDoc {
	hosts := make([]topicHostDoc, len(t.Hosts))
	for i, h := range t.Hosts {
		hosts[i] = topicHostDoc{
			AccountID:           h.AccountID,
			UID:                 h.UID,
			AssignedByAccountID: h.AssignedByAccountID,
			AssignedAt:          h.AssignedAt,
		}
	}
	pinned := make([]pinnedWorkDoc, len(t.PinnedWorks))
	for i, p := range t.PinnedWorks {
		pinned[i] = pinnedWorkDoc{
			WorkKind: p.WorkKind,
			WorkID:   p.WorkID,
		}
	}
	return topicDoc{
		TopicID:          t.TopicID,
		Name:             t.Name,
		NormalizedName:   t.NormalizedName,
		Summary:          t.Summary,
		Cover:            t.Cover,
		Category:         t.Category,
		Status:           t.Status,
		Locked:           t.Locked,
		Hosts:            hosts,
		PinnedWorks:      pinned,
		CreatorAccountID: t.CreatorAccountID,
		CreatorUID:       t.CreatorUID,
		WorkCount:        t.WorkCount,
		TimelineCount:    t.TimelineCount,
		ViewCount:        t.ViewCount,
		HotScore:         t.HotScore,
		LastActivityAt:   t.LastActivityAt,
		CreatedAt:        t.CreatedAt,
		UpdatedAt:        t.UpdatedAt,
	}
}

func fromTopicDoc(d topicDoc) api.Topic {
	hosts := make([]api.TopicHost, len(d.Hosts))
	for i, h := range d.Hosts {
		hosts[i] = api.TopicHost{
			AccountID:           h.AccountID,
			UID:                 h.UID,
			AssignedByAccountID: h.AssignedByAccountID,
			AssignedAt:          h.AssignedAt,
		}
	}
	pinned := make([]api.PinnedWorkRef, len(d.PinnedWorks))
	for i, p := range d.PinnedWorks {
		pinned[i] = api.PinnedWorkRef{
			WorkKind: p.WorkKind,
			WorkID:   p.WorkID,
		}
	}
	return api.Topic{
		TopicID:          d.TopicID,
		Name:             d.Name,
		NormalizedName:   d.NormalizedName,
		Summary:          d.Summary,
		Cover:            d.Cover,
		Category:         d.Category,
		Status:           d.Status,
		Locked:           d.Locked,
		Hosts:            hosts,
		PinnedWorks:      pinned,
		CreatorAccountID: d.CreatorAccountID,
		CreatorUID:       d.CreatorUID,
		WorkCount:        d.WorkCount,
		TimelineCount:    d.TimelineCount,
		ViewCount:        d.ViewCount,
		HotScore:         d.HotScore,
		LastActivityAt:   d.LastActivityAt,
		CreatedAt:        d.CreatedAt,
		UpdatedAt:        d.UpdatedAt,
	}
}

func toTimelineEventDoc(e api.TimelineEvent) timelineEventDoc {
	return timelineEventDoc{
		EventID:         e.EventID,
		TopicID:         e.TopicID,
		Title:           e.Title,
		Summary:         e.Summary,
		OccurredAt:      e.OccurredAt,
		SortOrder:       e.SortOrder,
		StageTag:        e.StageTag,
		LinkedWorkKind:  e.LinkedWorkKind,
		LinkedWorkID:    e.LinkedWorkID,
		SourceURL:       e.SourceURL,
		AuthorAccountID: e.AuthorAccountID,
		AuthorUID:       e.AuthorUID,
		CreatedAt:       e.CreatedAt,
		UpdatedAt:       e.UpdatedAt,
	}
}

func fromTimelineEventDoc(d timelineEventDoc) api.TimelineEvent {
	return api.TimelineEvent{
		EventID:         d.EventID,
		TopicID:         d.TopicID,
		Title:           d.Title,
		Summary:         d.Summary,
		OccurredAt:      d.OccurredAt,
		SortOrder:       d.SortOrder,
		StageTag:        d.StageTag,
		LinkedWorkKind:  d.LinkedWorkKind,
		LinkedWorkID:    d.LinkedWorkID,
		SourceURL:       d.SourceURL,
		AuthorAccountID: d.AuthorAccountID,
		AuthorUID:       d.AuthorUID,
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}

func toWorkLinkDoc(l api.TopicWorkLink) workLinkDoc {
	return workLinkDoc{
		TopicID:         l.TopicID,
		WorkKind:        l.WorkKind,
		WorkID:          l.WorkID,
		AuthorAccountID: l.AuthorAccountID,
		AuthorUID:       l.AuthorUID,
		Engagement:      l.Engagement,
		HotScore:        l.HotScore,
		PublishedAt:     l.PublishedAt,
		CreatedAt:       l.CreatedAt,
		UpdatedAt:       l.UpdatedAt,
	}
}

func fromWorkLinkDoc(d workLinkDoc) api.TopicWorkLink {
	return api.TopicWorkLink{
		TopicID:         d.TopicID,
		WorkKind:        d.WorkKind,
		WorkID:          d.WorkID,
		AuthorAccountID: d.AuthorAccountID,
		AuthorUID:       d.AuthorUID,
		Engagement:      d.Engagement,
		HotScore:        d.HotScore,
		PublishedAt:     d.PublishedAt,
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}
