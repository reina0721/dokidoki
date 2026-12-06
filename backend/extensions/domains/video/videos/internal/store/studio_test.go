package store

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
)

func TestBuildReplacementPartsPreservesChaptersAndDuration(t *testing.T) {
	introStart, introEnd := 5.0, 20.0
	existing := []videoPartDoc{
		{
			PartID:   1,
			Title:    "Original Part 1",
			Link:     "stream/old-p1",
			Duration: 120,
			Chapters: []chapterDoc{
				{Title: "Opening", StartSeconds: 0, EndSeconds: 30},
				{Title: "Ending", StartSeconds: 90, EndSeconds: 115},
			},
			Segments: &partSegmentsDoc{IntroStartSeconds: &introStart, IntroEndSeconds: &introEnd},
		},
	}

	parts, total, err := buildReplacementParts(existing, []api.StudioPartSource{
		{PartID: 1, Title: "", Link: "stream/new-p1-hd", Duration: 100},
		{PartID: 2, Title: "Bonus", Link: "stream/new-p2-hd", Duration: 50},
	})
	if err != nil {
		t.Fatalf("buildReplacementParts: %v", err)
	}
	if total != 150 {
		t.Fatalf("total duration = %v, want 150", total)
	}
	if len(parts) != 2 {
		t.Fatalf("parts len = %d, want 2", len(parts))
	}
	if parts[0].Title != "Original Part 1" {
		t.Fatalf("expected inherited title, got %q", parts[0].Title)
	}
	if parts[0].Link != "stream/new-p1-hd" {
		t.Fatalf("expected replaced link, got %q", parts[0].Link)
	}
	// First chapter (0..30) fits within 100s, second (90..115) exceeds 100s and is trimmed cleanly.
	if len(parts[0].Chapters) != 1 || parts[0].Chapters[0].Title != "Opening" {
		t.Fatalf("unexpected preserved chapters: %+v", parts[0].Chapters)
	}
	if parts[0].Segments == nil || parts[0].Segments.IntroEndSeconds == nil || *parts[0].Segments.IntroEndSeconds != 20 {
		t.Fatalf("expected intro segment preserved, got %+v", parts[0].Segments)
	}
	if _, _, err := buildReplacementParts(existing, nil); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput on empty parts, got %v", err)
	}
	if _, _, err := buildReplacementParts(existing, []api.StudioPartSource{{PartID: 1, Link: ""}}); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput on empty link, got %v", err)
	}
}

func TestMergeVideoTagIDsAndBatchPatchValidation(t *testing.T) {
	merged := mergeVideoTagIDs([]int64{10, 20, 30}, []int64{20, 40, 50}, []int64{10, 50})
	want := []int64{20, 30, 40}
	if !slices.Equal(merged, want) {
		t.Fatalf("merged = %v, want %v", merged, want)
	}

	if _, err := validateStudioBatchPatch(api.StudioBatchPatch{}); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for empty patch, got %v", err)
	}
	pw := api.VisibilityPassword
	if _, err := validateStudioBatchPatch(api.StudioBatchPatch{Visibility: &pw}); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for password visibility in batch, got %v", err)
	}
	unlisted := api.VisibilityUnlisted
	gotVis, err := validateStudioBatchPatch(api.StudioBatchPatch{Visibility: &unlisted})
	if err != nil || gotVis == nil || *gotVis != api.VisibilityUnlisted {
		t.Fatalf("validateStudioBatchPatch unlisted: vis=%v err=%v", gotVis, err)
	}
}

func TestStudioPortValidationWithoutDB(t *testing.T) {
	st := &VideoStore{}
	if _, err := st.ReplaceStreamSource(context.Background(), "", nil, 1000); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if _, err := st.BatchUpdate(context.Background(), "", []string{"u1"}, api.StudioBatchPatch{}, 1000); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if score := scoreSearchVideo(videoDoc{Title: "Go Tutorial", WatchedCount: 999}, "go tutorial"); score <= 10 {
		t.Fatalf("expected exact title match bonus > 10, got %v", score)
	}
}
