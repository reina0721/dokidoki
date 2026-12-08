package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestSchemaMetadataAndDocRoundTrips(t *testing.T) {
	spec := Schema()
	if spec.ID != "topics" || spec.Order != 25 || spec.Suborder != 6 || len(spec.Collections) != 3 {
		t.Fatalf("unexpected Schema metadata: %+v", spec)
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

func TestTopicStoreEndToEnd(t *testing.T) {
	ctx := context.Background()
	ds := datastoretest.NewStore(t, "domains.topics", Schema())
	st := &TopicStore{Store: ds}
	now := time.Now().UTC().Truncate(time.Second).UnixMilli()

	// 1. Idempotent topic creation & lookup.
	createdTopic, created, err := st.EnsureTopic(ctx, api.EnsureTopicInput{
		Name:             "Summer Comiket",
		Summary:          "Annual festival",
		Cover:            "cover-key-1",
		Category:         "anime",
		CreatorAccountID: "acc-1",
		CreatorUID:       1001,
		Now:              now,
	})
	if err != nil || !created || createdTopic.NormalizedName != "summer comiket" {
		t.Fatalf("EnsureTopic(1): created=%v topic=%+v err=%v", created, createdTopic, err)
	}
	again, created2, err := st.EnsureTopic(ctx, api.EnsureTopicInput{Name: "SUMMER COMIKET", Now: now + 1})
	if err != nil || created2 || again.TopicID != createdTopic.TopicID {
		t.Fatalf("EnsureTopic(2): created=%v topic=%+v err=%v", created2, again, err)
	}

	// 2. Host assignment & revocation.
	withHost, changed, err := st.AssignHost(ctx, api.AssignHostInput{
		TopicID:   createdTopic.TopicID,
		AccountID: "acc-host",
		UID:       2002,
		MaxHosts:  3,
		Now:       now + 10,
	})
	if err != nil || !changed || len(withHost.Hosts) != 1 {
		t.Fatalf("AssignHost: changed=%v hosts=%+v err=%v", changed, withHost.Hosts, err)
	}
	afterRevoke, err := st.RevokeHost(ctx, createdTopic.TopicID, 2002, now+20)
	if err != nil || len(afterRevoke.Hosts) != 0 {
		t.Fatalf("RevokeHost: hosts=%+v err=%v", afterRevoke.Hosts, err)
	}

	// 3. Timeline events & counter updates.
	ev, err := st.CreateTimelineEvent(ctx, api.CreateTimelineEventInput{
		TopicID:         createdTopic.TopicID,
		Title:           "Opening",
		Summary:         "Day 1",
		OccurredAt:      now + 30,
		AuthorAccountID: "acc-1",
		AuthorUID:       1001,
		MaxEvents:       10,
		Now:             now + 30,
	})
	if err != nil {
		t.Fatalf("CreateTimelineEvent: %v", err)
	}
	events, total, err := st.ListTimelineEvents(ctx, api.ListTimelineQuery{TopicID: createdTopic.TopicID, Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(events) != 1 || events[0].EventID != ev.EventID {
		t.Fatalf("ListTimelineEvents: total=%d events=%+v err=%v", total, events, err)
	}
	if err := st.DeleteTimelineEvent(ctx, createdTopic.TopicID, ev.EventID, now+40); err != nil {
		t.Fatalf("DeleteTimelineEvent: %v", err)
	}

	// 4. Work link attachment, search, and asset reader.
	outcome, err := st.AttachWork(ctx, api.AttachWorkInput{
		TopicID:         createdTopic.TopicID,
		WorkKind:        api.WorkKindVideo,
		WorkID:          "vid-42",
		AuthorAccountID: "acc-1",
		AuthorUID:       1001,
		Engagement:      50,
		PublishedAt:     now + 50,
		Now:             now + 50,
	})
	if err != nil || !outcome.Created || outcome.TopicWorks != 1 {
		t.Fatalf("AttachWork: outcome=%+v err=%v", outcome, err)
	}
	found, err := st.SearchLocalTopics(ctx, content.SearchFallbackQuery{Keyword: "Comiket", Limit: 10})
	if err != nil || len(found) != 1 || found[0].ID != createdTopic.TopicID {
		t.Fatalf("SearchLocalTopics: found=%+v err=%v", found, err)
	}
	var uses []media.Use
	if err := (AssetReader{Store: ds}).AssetUses(ctx, 50, func(page media.Page) error {
		uses = append(uses, page.Uses...)
		return nil
	}); err != nil || len(uses) != 1 || uses[0].Entity != "topic/"+createdTopic.TopicID {
		t.Fatalf("AssetUses: uses=%+v err=%v", uses, err)
	}
}
