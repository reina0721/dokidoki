package store

import (
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func TestFeedStoreInboxDeduplicationUnreadAndWatermark(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.feed", Schema())
	now := time.Now().UTC().Truncate(time.Millisecond)
	st := &FeedStore{Store: ds, Clock: fixedClock{t: now}}

	exp := now.Add(24 * time.Hour).UnixMilli()
	item1 := content.FeedItem{
		Kind:            "moment",
		ID:              "m-1",
		Title:           "First",
		AuthorAccountID: "author-1",
		CreatedAt:       now.UnixMilli() - 2000,
	}
	item2 := content.FeedItem{
		Kind:            "video",
		ID:              "v-2",
		Title:           "Second",
		AuthorAccountID: "author-1",
		CreatedAt:       now.UnixMilli() - 1000,
	}

	inserted, err := st.BatchInsertInbox(ctx, item1, []string{"viewer-1", "viewer-2"}, exp)
	if err != nil || inserted != 2 {
		t.Fatalf("BatchInsertInbox #1 = (%d, %v), want (2, nil)", inserted, err)
	}
	// Duplicate recipient is skipped cleanly while new recipient inserts.
	inserted, err = st.BatchInsertInbox(ctx, item1, []string{"viewer-1", "viewer-3"}, exp)
	if err != nil || inserted != 1 {
		t.Fatalf("BatchInsertInbox dup = (%d, %v), want (1, nil)", inserted, err)
	}
	inserted, err = st.BatchInsertInbox(ctx, item2, []string{"viewer-1"}, exp)
	if err != nil || inserted != 1 {
		t.Fatalf("BatchInsertInbox item2 = (%d, %v), want (1, nil)", inserted, err)
	}

	items, hasMore, err := st.ListInbox(ctx, api.InboxQuery{
		RecipientAccountID: "viewer-1",
		AuthorAccountIDs:   []string{"author-1"},
		Limit:              1,
		Now:                now.UnixMilli(),
	})
	if err != nil || !hasMore || len(items) != 1 || items[0].ID != "v-2" {
		t.Fatalf("ListInbox page 1 = (%+v, %v, %v)", items, hasMore, err)
	}

	unread, capped, err := st.CountInboxUnread(ctx, "viewer-1", []string{"author-1"}, api.KindAll, now.UnixMilli()-3000, 1, now.UnixMilli())
	if err != nil || unread != 1 || !capped {
		t.Fatalf("CountInboxUnread capped = (%d, %v, %v), want (1, true, nil)", unread, capped, err)
	}

	wm, err := st.UpsertWatermark(ctx, "viewer-1", "all", now.UnixMilli(), "v-2", now.UnixMilli())
	if err != nil || wm.LastItemID != "v-2" {
		t.Fatalf("UpsertWatermark = (%+v, %v)", wm, err)
	}
	got, found, err := st.GetWatermark(ctx, "viewer-1", "all")
	if err != nil || !found || got.LastReadAt != now.UnixMilli() || got.LastItemID != "v-2" {
		t.Fatalf("GetWatermark = (%+v, %v, %v)", got, found, err)
	}

	// Verify ListInbox and CountInboxUnread query by recipientAccountId alone when AuthorAccountIDs is empty/nil!
	recipientOnlyItems, _, err := st.ListInbox(ctx, api.InboxQuery{
		RecipientAccountID: "viewer-1",
		Limit:              10,
		Now:                now.UnixMilli(),
	})
	if err != nil || len(recipientOnlyItems) != 2 || recipientOnlyItems[0].ID != "v-2" || recipientOnlyItems[1].ID != "m-1" {
		t.Fatalf("ListInbox(recipient-only) = (%+v, %v), want [v-2, m-1]", recipientOnlyItems, err)
	}
	unreadAll, cappedAll, err := st.CountInboxUnread(ctx, "viewer-1", nil, api.KindAll, now.UnixMilli()-3000, 10, now.UnixMilli())
	if err != nil || unreadAll != 2 || cappedAll {
		t.Fatalf("CountInboxUnread(recipient-only) = (%d, %v, %v), want (2, false, nil)", unreadAll, cappedAll, err)
	}
}
