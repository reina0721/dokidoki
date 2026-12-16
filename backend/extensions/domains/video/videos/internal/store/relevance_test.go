package store

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
)

func TestPublishedRelevanceDeduplicatesBeforePagination(t *testing.T) {
	ctx, st, _, _, db := newTestVideoStore(t)
	for id := int64(1); id <= 4; id++ {
		status := api.StatusPublished
		if id == 2 {
			status = api.StatusPending
		}
		err := db.Collection("videos").InsertOne(ctx, datastore.Document{
			"videoUuid": fmt.Sprintf("0194a1b0-7c42-7000-8c30-%012d", id),
			"videoId":   id, "status": status, "pendingReview": id == 2, "visibility": api.VisibilityPublic,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for page, want := range [][]int64{{3, 1}, {4}, {}} {
		rows, total, err := st.ListPublished(ctx, api.ListQuery{
			SortBy: "relevance", CandidateIDs: []int64{99, 3, 2, 3, 1, 3, 4, 1}, Page: page + 1, PageSize: 2,
		})
		if err != nil {
			t.Fatal(err)
		}
		var got []int64
		for _, row := range rows {
			got = append(got, row.VideoID)
		}
		if total != 3 || !slices.Equal(got, want) {
			t.Errorf("page %d: got ids %v, total %d, want %v and 3", page+1, got, total, want)
		}
	}
}

type stubStoreAccountDir struct {
	byUID map[int64]domain.AccountSummary
}

func (d stubStoreAccountDir) ByUID(_ context.Context, uid int64) (domain.AccountSummary, bool, error) {
	acc, ok := d.byUID[uid]
	return acc, ok, nil
}

func TestListPublishedPreserves50HistoricalVideosAfterPrettyUIDSwap(t *testing.T) {
	ctx, st, _, _, db := newTestVideoStore(t)

	// Alice originally had UID 10042 ("acc-alice") and published 50 historical videos stored with uploaderId=10042, uploaderUUID="acc-alice".
	for i := int64(1); i <= 50; i++ {
		if err := db.Collection("videos").InsertOne(ctx, datastore.Document{
			"videoUuid":    fmt.Sprintf("0194a1b0-9000-7000-8000-%012d", i),
			"videoId":      i,
			"uploaderId":   int64(10042),
			"uploaderUUID": "acc-alice",
			"videoTitle":   fmt.Sprintf("Alice Historical Video #%d", i),
			"uploadDate":   int64(1700000000000 + i*1000),
			"status":       api.StatusPublished,
			"visibility":   api.VisibilityPublic,
		}); err != nil {
			t.Fatal(err)
		}
	}

	// Alice swaps her UID from 10042 -> pretty UID 888 in accounts.directory!
	st.SetAccountDirectory(stubStoreAccountDir{
		byUID: map[int64]domain.AccountSummary{
			888: {AccountID: "acc-alice", UID: 888},
		},
	})

	prettyUID := int64(888)
	rows, total, err := st.ListPublished(ctx, api.ListQuery{
		AuthorUID: &prettyUID,
		Page:      1,
		PageSize:  50,
		SortBy:    "uploadedAt",
		SortOrder: "desc",
	})
	if err != nil {
		t.Fatalf("ListPublished(?authorUid=888): %v", err)
	}
	if total != 50 || len(rows) != 50 {
		t.Fatalf("expected all 50 historical videos preserved after pretty-UID swap, got total=%d len=%d", total, len(rows))
	}
}
