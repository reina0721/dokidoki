package store

import (
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/api"
)

func TestPreparationMetadataAndDocRoundTrips(t *testing.T) {
	prep := Preparation()
	if prep.ID != "topics" || prep.Order != 25 || prep.Suborder != 6 || prep.Ensure == nil {
		t.Fatalf("unexpected Preparation metadata: %+v", prep)
	}

	orig := api.Topic{
		TopicID:          "topic-01",
		Name:             "Summer Comiket",
		NormalizedName:   "summer comiket",
		Summary:          "Annual doujin festival",
		Cover:            "topic-cover-acc1-01",
		Category:         "anime",
		Status:           api.TopicStatusActive,
		Locked:           true,
		Hosts:            []api.TopicHost{{AccountID: "acc-host", UID: 1002, AssignedByAccountID: "acc-admin", AssignedAt: 1700000001000}},
		PinnedWorks:      []api.PinnedWorkRef{{WorkKind: api.WorkKindVideo, WorkID: "vid-1"}},
		CreatorAccountID: "acc-1",
		CreatorUID:       1001,
		WorkCount:        5,
		TimelineCount:    2,
		ViewCount:        100,
		HotScore:         12.3456,
		LastActivityAt:   1700000002000,
		CreatedAt:        1700000000000,
		UpdatedAt:        1700000003000,
	}
	roundTopic := fromTopicDoc(toTopicDoc(orig))
	if roundTopic.TopicID != orig.TopicID || roundTopic.NormalizedName != orig.NormalizedName ||
		roundTopic.Cover != orig.Cover || !roundTopic.Locked || len(roundTopic.Hosts) != 1 || len(roundTopic.PinnedWorks) != 1 {
		t.Fatalf("topic doc roundtrip mismatch: got %+v", roundTopic)
	}

	evOrig := api.TimelineEvent{
		EventID:         "ev-01",
		TopicID:         "topic-01",
		Title:           "Opening Day",
		Summary:         "Doors open at 10:00",
		OccurredAt:      1700000005000,
		SortOrder:       2,
		StageTag:        "live",
		LinkedWorkKind:  api.WorkKindMoment,
		LinkedWorkID:    "mom-1",
		SourceURL:       "https://example.test/opening",
		AuthorAccountID: "acc-host",
		AuthorUID:       1002,
		CreatedAt:       1700000001000,
		UpdatedAt:       1700000002000,
	}
	if got := fromTimelineEventDoc(toTimelineEventDoc(evOrig)); got != evOrig {
		t.Fatalf("timeline doc roundtrip mismatch: got %+v want %+v", got, evOrig)
	}

	linkOrig := api.TopicWorkLink{
		TopicID:         "topic-01",
		WorkKind:        api.WorkKindArticle,
		WorkID:          "art-1",
		AuthorAccountID: "acc-1",
		AuthorUID:       1001,
		Engagement:      77,
		HotScore:        4.5,
		PublishedAt:     1700000001000,
		CreatedAt:       1700000002000,
		UpdatedAt:       1700000003000,
	}
	if got := fromWorkLinkDoc(toWorkLinkDoc(linkOrig)); got != linkOrig {
		t.Fatalf("work link doc roundtrip mismatch: got %+v want %+v", got, linkOrig)
	}

	if !errors.Is(mapAssetRefError(errors.New("asset ownership mismatch for key")), api.ErrAssetOwnershipMismatch) {
		t.Fatalf("expected ErrAssetOwnershipMismatch mapping")
	}

	// Empty inputs on topics.ensure@1 fast-path cleanly without touching DB.
	st := &TopicStore{}
	if res, err := st.EnsureTopics(t.Context(), nil, "acc-1", 1001); err != nil || len(res.Topics) != 0 {
		t.Fatalf("EnsureTopics(nil): res=%+v err=%v", res, err)
	}
	if res, err := st.ExtractAndEnsure(t.Context(), "plain text without tags", "acc-1", 1001); err != nil || len(res.Topics) != 0 {
		t.Fatalf("ExtractAndEnsure(plain): res=%+v err=%v", res, err)
	}
	if res, err := st.EnsureAndLinkWork(t.Context(), nil, "video", "v-1", "acc-1", 1001, 0, 0); err != nil || res.LinkedCount != 0 {
		t.Fatalf("EnsureAndLinkWork(nil): res=%+v err=%v", res, err)
	}
}
