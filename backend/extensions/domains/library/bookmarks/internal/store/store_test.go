package store

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/bookmarks/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestBookmarkKindDerivationAndTagNormalization(t *testing.T) {
	ts := 42.5
	if got := deriveKind(&ts, "", ""); got != api.KindTimestamp {
		t.Fatalf("expected timestamp kind, got %q", got)
	}
	if got := deriveKind(nil, "p-1", "quoted text"); got != api.KindHighlight {
		t.Fatalf("expected highlight kind, got %q", got)
	}
	b := toAPIBookmark(bookmarkDoc{
		BookmarkID: "bm-1",
		AccountID:  "acct-1",
		TargetType: api.TargetArticle,
		TargetID:   "art-1",
		QuoteText:  "excerpt",
	})
	if b.Kind != api.KindHighlight || b.Tags == nil || len(b.Tags) != 0 {
		t.Fatalf("unexpected bookmark projection: %+v", b)
	}
}

func TestBookmarksStoreCRUDTagsExportAndCleanup(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.bookmarks", Schema())
	st := New(ds, nil, nil)
	ctx := t.Context()

	ts := 12.5
	b1, err := st.Create(ctx, api.CreateInput{
		AccountID:   "acct-1",
		UID:         1,
		TargetType:  api.TargetVideo,
		TargetID:    "v-1",
		WorkTitle:   "Intro Video",
		TimeSeconds: &ts,
		Note:        "Great scene",
		Tags:        []string{"anime", "fav"},
		Now:         1000,
	})
	if err != nil {
		t.Fatalf("Create b1: %v", err)
	}
	if _, err := st.Create(ctx, api.CreateInput{
		AccountID:  "acct-1",
		UID:        1,
		TargetType: api.TargetArticle,
		TargetID:   "a-1",
		QuoteText:  "Notable quote",
		Tags:       []string{"anime"},
		Now:        2000,
	}); err != nil {
		t.Fatalf("Create b2: %v", err)
	}

	items, total, err := st.List(ctx, api.ListQuery{AccountID: "acct-1", Query: "scene", Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(items) != 1 || items[0].BookmarkID != b1.BookmarkID {
		t.Fatalf("List search=%+v total=%d err=%v", items, total, err)
	}

	tags, err := st.ListTags(ctx, "acct-1")
	if err != nil || len(tags) != 2 || tags[0].Tag != "anime" || tags[0].Count != 2 || tags[1].Tag != "fav" || tags[1].Count != 1 {
		t.Fatalf("ListTags=%+v err=%v", tags, err)
	}

	newNote := "Updated note"
	updated, err := st.Update(ctx, api.UpdateInput{
		BookmarkID: b1.BookmarkID,
		AccountID:  "acct-1",
		Note:       &newNote,
		Now:        3000,
	})
	if err != nil || updated.Note != newNote {
		t.Fatalf("Update=%+v err=%v", updated, err)
	}

	raw, err := ExportAccountBookmarks(ctx, ds, "acct-1")
	if err != nil || len(raw) == 0 {
		t.Fatalf("ExportAccountBookmarks: err=%v len=%d", err, len(raw))
	}

	if err := st.Delete(ctx, "acct-1", b1.BookmarkID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := CleanupAccountBookmarks(ctx, ds, "acct-1"); err != nil {
		t.Fatalf("CleanupAccountBookmarks: %v", err)
	}
	remaining, totalAfter, err := st.List(ctx, api.ListQuery{AccountID: "acct-1", Page: 1, PageSize: 10})
	if err != nil || totalAfter != 0 || len(remaining) != 0 {
		t.Fatalf("expected 0 remaining after cleanup, got %d (%v)", totalAfter, err)
	}
}
