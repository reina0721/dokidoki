package store

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/api"
)

type topicHostDoc struct {
	AccountID           string `bson:"accountId"`
	UID                 int64  `bson:"uid"`
	AssignedByAccountID string `bson:"assignedByAccountId,omitempty"`
	AssignedAt          int64  `bson:"assignedAt"`
}

type pinnedWorkDoc struct {
	WorkKind string `bson:"workKind"`
	WorkID   string `bson:"workId"`
}

type topicDoc struct {
	TopicID          string          `bson:"topicId"`
	Name             string          `bson:"name"`
	NormalizedName   string          `bson:"normalizedName"`
	Summary          string          `bson:"summary"`
	Cover            string          `bson:"cover,omitempty"`
	Category         string          `bson:"category,omitempty"`
	Status           string          `bson:"status"`
	Locked           bool            `bson:"locked"`
	Hosts            []topicHostDoc  `bson:"hosts"`
	PinnedWorks      []pinnedWorkDoc `bson:"pinnedWorks"`
	CreatorAccountID string          `bson:"creatorAccountId,omitempty"`
	CreatorUID       int64           `bson:"creatorUid"`
	WorkCount        int64           `bson:"workCount"`
	TimelineCount    int64           `bson:"timelineCount"`
	ViewCount        int64           `bson:"viewCount"`
	HotScore         float64         `bson:"hotScore"`
	LastActivityAt   int64           `bson:"lastActivityAt"`
	CreatedAt        int64           `bson:"createdAt"`
	UpdatedAt        int64           `bson:"updatedAt"`
}

type timelineEventDoc struct {
	EventID         string `bson:"eventId"`
	TopicID         string `bson:"topicId"`
	Title           string `bson:"title"`
	Summary         string `bson:"summary"`
	OccurredAt      int64  `bson:"occurredAt"`
	SortOrder       int    `bson:"sortOrder"`
	StageTag        string `bson:"stageTag,omitempty"`
	LinkedWorkKind  string `bson:"linkedWorkKind,omitempty"`
	LinkedWorkID    string `bson:"linkedWorkId,omitempty"`
	SourceURL       string `bson:"sourceUrl,omitempty"`
	AuthorAccountID string `bson:"authorAccountId,omitempty"`
	AuthorUID       int64  `bson:"authorUid"`
	CreatedAt       int64  `bson:"createdAt"`
	UpdatedAt       int64  `bson:"updatedAt"`
}

type workLinkDoc struct {
	TopicID         string  `bson:"topicId"`
	WorkKind        string  `bson:"workKind"`
	WorkID          string  `bson:"workId"`
	AuthorAccountID string  `bson:"authorAccountId,omitempty"`
	AuthorUID       int64   `bson:"authorUid"`
	Engagement      int64   `bson:"engagement"`
	HotScore        float64 `bson:"hotScore"`
	PublishedAt     int64   `bson:"publishedAt"`
	CreatedAt       int64   `bson:"createdAt"`
	UpdatedAt       int64   `bson:"updatedAt"`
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
