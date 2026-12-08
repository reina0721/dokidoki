package store

import (
	"fmt"
	"slices"
	"testing"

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
