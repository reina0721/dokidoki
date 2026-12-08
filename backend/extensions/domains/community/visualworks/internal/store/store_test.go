package store

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type captureRefs struct {
	attached []string
	detached []string
	failKey  string
}

func (c *captureRefs) Attach(_ context.Context, owner, purpose, entity, slot, name string) error {
	if c.failKey != "" && name == c.failKey {
		return errors.New("asset ownership mismatch")
	}
	c.attached = append(c.attached, owner+"|"+purpose+"|"+entity+"|"+slot+"|"+name)
	return nil
}

func (c *captureRefs) Mark(context.Context, string, string) error { return nil }

func (c *captureRefs) Detach(_ context.Context, owner, purpose, entity, slot string) error {
	c.detached = append(c.detached, owner+"|"+purpose+"|"+entity+"|"+slot)
	return nil
}

type stubExtMeta map[string]AssetExtendedMetadata

func (s stubExtMeta) GetExtendedMetadata(_ context.Context, key string) (AssetExtendedMetadata, bool, error) {
	v, ok := s[key]
	return v, ok, nil
}

func (s stubExtMeta) BatchExtendedMetadata(_ context.Context, keys []string) (map[string]AssetExtendedMetadata, error) {
	out := make(map[string]AssetExtendedMetadata, len(keys))
	for _, k := range keys {
		if v, ok := s[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}

func TestVisualWorkStoreEndToEnd(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.visualworks", Schema())
	refs := &captureRefs{}
	meta := stubExtMeta{
		"photo-1.jpg": {
			AssetKey: "photo-1.jpg",
			Owner:    "author-1",
			Purpose:  api.PurposePhotoOriginal,
			Width:    4000,
			Height:   3000,
			BlurHash: "L6PZfSi_.AyE_3t7t7R**0o#DgR4",
			Status:   "ready",
			EXIF: &AssetEXIF{
				Make:         "Sony",
				Model:        "ILCE-7M4",
				LensModel:    "FE 50mm F1.4 GM",
				FocalLength:  "50mm",
				Aperture:     "f/1.4",
				ExposureTime: "1/250",
				ISO:          400,
				TakenAt:      1700000000000,
				Orientation:  1,
				ColorSpace:   "sRGB",
				HasGPS:       true,
				GPSScrubbed:  true,
			},
			DominantColors: []string{"#1b3a5c", "#e8a45d"},
			EXIFScrubbed:   true,
			ScrubbedKey:    "variants/photo-1/scrubbed.jpg",
		},
	}

	st := &VisualWorkStore{
		Store:      ds,
		References: refs,
		AssetMeta:  meta,
	}

	// 1. Create photo work; verify EXIF + palette hydration + asset reference attachment.
	photo, err := st.CreateWork(ctx, api.CreateWorkInput{
		AuthorAccountID:   "author-1",
		AuthorUID:         1001,
		Kind:              api.KindPhoto,
		Title:             "Otaru Snow Night",
		Description:       "Blue hour train platform",
		Pages:             []api.WorkPage{{AssetKey: "photo-1.jpg", Caption: "Platform"}},
		TagIDs:            []int64{10, 20},
		Topics:            []string{"NightPhoto"},
		SensitivityRating: api.SensitivityAllAges,
		AIGCDeclaration:   api.AIGCNone,
		Visibility:        api.VisibilityPublic,
		DownloadPolicy:    api.DownloadPolicyAllow,
		ScrubOriginalExif: true,
		Status:            api.StatusPublished,
		AgeRating:         "all",
		YouthPoolApproved: true,
		Now:               1700000001000,
	})
	if err != nil {
		t.Fatalf("CreateWork photo failed: %v", err)
	}
	if len(photo.Pages) != 1 || photo.Pages[0].EXIF == nil || photo.Pages[0].EXIF.CameraModel != "ILCE-7M4" || !photo.Pages[0].EXIF.GPSScrubbed {
		t.Fatalf("expected hydrated EXIF on photo page, got %+v", photo.Pages)
	}
	if photo.PrimaryColorHex != "#1B3A5C" || !slices.Equal(photo.DominantColors, []string{"#1B3A5C", "#E8A45D"}) {
		t.Fatalf("expected normalized dominant colors, got primary=%q colors=%v", photo.PrimaryColorHex, photo.DominantColors)
	}
	if photo.Pages[0].ScrubbedKey != "variants/photo-1/scrubbed.jpg" || !photo.Pages[0].EXIFScrubbed {
		t.Fatalf("expected scrubbedKey hydrated, got %+v", photo.Pages[0])
	}
	if len(refs.attached) != 2 { // cover + page/0
		t.Fatalf("expected 2 asset attaches, got %v", refs.attached)
	}

	// 2. Ownership mismatch error maps to ErrAssetOwnershipMismatch cleanly.
	refs.failKey = "stolen.png"
	if _, err := st.CreateWork(ctx, api.CreateWorkInput{
		AuthorAccountID: "author-1",
		AuthorUID:       1001,
		Kind:            api.KindIllustration,
		Title:           "Bad Key",
		Pages:           []api.WorkPage{{AssetKey: "stolen.png"}},
		Now:             1700000001500,
	}); !errors.Is(err, api.ErrAssetOwnershipMismatch) {
		t.Fatalf("expected ErrAssetOwnershipMismatch, got %v", err)
	}
	refs.failKey = ""

	// 3. Create sensitive_mask AIGC generated illustration + manga series with 3 chapters.
	sensAI, err := st.CreateWork(ctx, api.CreateWorkInput{
		AuthorAccountID:   "author-2",
		AuthorUID:         1002,
		Kind:              api.KindIllustration,
		Title:             "Neon Cyber Study",
		Pages:             []api.WorkPage{{AssetKey: "ai-1.png", DominantColors: []string{"#ff00aa"}}},
		TagIDs:            []int64{10, 30},
		SensitivityRating: api.SensitivitySensitiveMask,
		AIGCDeclaration:   api.AIGCGenerated,
		AIGCModelNote:     "Diffusion v2",
		Visibility:        api.VisibilityPublic,
		Status:            api.StatusPublished,
		AgeRating:         "teen",
		Now:               1700000002000,
	})
	if err != nil {
		t.Fatalf("CreateWork sensAI failed: %v", err)
	}

	series, err := st.CreateSeries(ctx, api.CreateSeriesInput{
		AuthorAccountID:  "author-1",
		AuthorUID:        1001,
		Title:            "Starlight Chronicle",
		Summary:          "Serialized sci-fi manga",
		CoverKey:         "series-cover.png",
		ReadingDirection: api.ReadingDirectionWebtoon,
		Status:           api.SeriesStatusOngoing,
		TagIDs:           []int64{10},
		Now:              1700000003000,
	})
	if err != nil {
		t.Fatalf("CreateSeries failed: %v", err)
	}

	ch1, err := st.CreateWork(ctx, api.CreateWorkInput{
		AuthorAccountID:   "author-1",
		AuthorUID:         1001,
		Kind:              api.KindManga,
		Title:             "Chapter 1: Departure",
		SeriesID:          series.SeriesID,
		VolumeNumber:      1,
		ChapterNumber:     1,
		Pages:             []api.WorkPage{{AssetKey: "m-ch1-p1.png"}, {AssetKey: "m-ch1-p2.png"}},
		TagIDs:            []int64{10},
		SensitivityRating: api.SensitivityAllAges,
		AIGCDeclaration:   api.AIGCNone,
		Visibility:        api.VisibilityPublic,
		Status:            api.StatusPublished,
		AgeRating:         "all",
		YouthPoolApproved: true,
		Now:               1700000004000,
	})
	if err != nil {
		t.Fatalf("CreateWork ch1 failed: %v", err)
	}
	if ch1.ReadingDirection != api.ReadingDirectionWebtoon {
		t.Fatalf("expected ch1 to inherit webtoon readingDirection from series, got %q", ch1.ReadingDirection)
	}

	// Duplicate chapter number in same series & volume must fail with ErrDuplicateChapter.
	if _, err := st.CreateWork(ctx, api.CreateWorkInput{
		AuthorAccountID: "author-1",
		AuthorUID:       1001,
		Kind:            api.KindManga,
		Title:           "Duplicate Ch1",
		SeriesID:        series.SeriesID,
		VolumeNumber:    1,
		ChapterNumber:   1,
		Pages:           []api.WorkPage{{AssetKey: "dup.png"}},
		Now:             1700000004500,
	}); !errors.Is(err, api.ErrDuplicateChapter) {
		t.Fatalf("expected ErrDuplicateChapter, got %v", err)
	}

	ch2, err := st.CreateWork(ctx, api.CreateWorkInput{
		AuthorAccountID:   "author-1",
		AuthorUID:         1001,
		Kind:              api.KindManga,
		Title:             "Chapter 2: Storm (Sensitive)",
		SeriesID:          series.SeriesID,
		VolumeNumber:      1,
		ChapterNumber:     2,
		Pages:             []api.WorkPage{{AssetKey: "m-ch2-p1.png"}},
		SensitivityRating: api.SensitivitySensitiveMask,
		AIGCDeclaration:   api.AIGCAssisted,
		Visibility:        api.VisibilityPublic,
		Status:            api.StatusPublished,
		Now:               1700000005000,
	})
	if err != nil {
		t.Fatalf("CreateWork ch2 failed: %v", err)
	}

	ch3, err := st.CreateWork(ctx, api.CreateWorkInput{
		AuthorAccountID:   "author-1",
		AuthorUID:         1001,
		Kind:              api.KindManga,
		Title:             "Chapter 3: Dawn",
		SeriesID:          series.SeriesID,
		VolumeNumber:      1,
		ChapterNumber:     3,
		Pages:             []api.WorkPage{{AssetKey: "m-ch3-p1.png"}},
		SensitivityRating: api.SensitivityAllAges,
		AIGCDeclaration:   api.AIGCNone,
		Visibility:        api.VisibilityPublic,
		Status:            api.StatusPublished,
		AgeRating:         "all",
		YouthPoolApproved: true,
		Now:               1700000006000,
	})
	if err != nil {
		t.Fatalf("CreateWork ch3 failed: %v", err)
	}

	// Verify series chapterCount was automatically updated to 3.
	reloadedSeries, err := st.GetSeries(ctx, series.SeriesID)
	if err != nil || reloadedSeries.ChapterCount != 3 {
		t.Fatalf("expected chapterCount=3, got %+v err=%v", reloadedSeries, err)
	}

	// 4. Verify navigation prev/next in normal mode vs youth mode (skips sensitive_mask ch2).
	navNormal, err := st.GetChapterNavigation(ctx, ch2.WorkID, false)
	if err != nil {
		t.Fatalf("GetChapterNavigation normal failed: %v", err)
	}
	if navNormal.TotalChapters != 3 || navNormal.PreviousChapter == nil || navNormal.PreviousChapter.WorkID != ch1.WorkID ||
		navNormal.NextChapter == nil || navNormal.NextChapter.WorkID != ch3.WorkID {
		t.Fatalf("unexpected normal navigation for ch2: %+v", navNormal)
	}
	navYouth, err := st.GetChapterNavigation(ctx, ch1.WorkID, true)
	if err != nil {
		t.Fatalf("GetChapterNavigation youth failed: %v", err)
	}
	if navYouth.TotalChapters != 2 || navYouth.PreviousChapter != nil || navYouth.NextChapter == nil || navYouth.NextChapter.WorkID != ch3.WorkID {
		t.Fatalf("expected youth navigation to skip ch2 and link ch1 -> ch3, got %+v", navYouth)
	}

	// 5. Public list filters: colorHex, youthOnly, excludeAigc, aigcOnly, deprioritizeGenerated.
	byColor, totalColor, err := st.ListPublicWorks(ctx, api.PublicListQuery{ColorHex: "#1B3A5C", Page: 1, PageSize: 20})
	if err != nil || totalColor != 1 || len(byColor) != 1 || byColor[0].WorkID != photo.WorkID {
		t.Fatalf("color filter failed: total=%d items=%+v err=%v", totalColor, byColor, err)
	}
	youthList, _, err := st.ListPublicWorks(ctx, api.PublicListQuery{YouthOnly: true, Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("youthOnly list failed: %v", err)
	}
	for _, w := range youthList {
		if w.SensitivityRating == api.SensitivitySensitiveMask {
			t.Fatalf("youthOnly leaked sensitive_mask work %s", w.WorkID)
		}
	}
	aigcOnlyList, aigcTotal, err := st.ListPublicWorks(ctx, api.PublicListQuery{AIGCOnly: true, Page: 1, PageSize: 20})
	if err != nil || aigcTotal != 2 || len(aigcOnlyList) != 2 {
		t.Fatalf("aigcOnly expected 2 (generated + assisted), got total=%d len=%d err=%v", aigcTotal, len(aigcOnlyList), err)
	}
	noAIGCList, noAIGCTotal, err := st.ListPublicWorks(ctx, api.PublicListQuery{ExcludeAIGC: true, Page: 1, PageSize: 20})
	if err != nil || noAIGCTotal != 3 {
		t.Fatalf("excludeAigc expected 3, got total=%d len=%d err=%v", noAIGCTotal, len(noAIGCList), err)
	}
	deprioList, _, err := st.ListPublicWorks(ctx, api.PublicListQuery{DeprioritizeGenerated: true, Page: 1, PageSize: 20})
	if err != nil || len(deprioList) != 5 || deprioList[len(deprioList)-1].WorkID != sensAI.WorkID {
		t.Fatalf("expected generated AIGC work %s ranked last in deprioritize mode, got %+v err=%v", sensAI.WorkID, deprioList, err)
	}

	// 6. tags.content-sources@1 queries enforce youthOnly and tag IDs.
	tagged, hasMore, err := st.ListWorksByTagIDs(ctx, content.TagContentQuery{TagIDs: []int64{10}, YouthOnly: true, Limit: 10})
	if err != nil || hasMore || len(tagged) != 2 { // photo + ch1 (sensAI is sensitive_mask!)
		t.Fatalf("expected 2 youth-safe works for tag 10, got %d hasMore=%v err=%v", len(tagged), hasMore, err)
	}
	tagCnt, err := st.CountWorksByTagIDs(ctx, []int64{10})
	if err != nil || tagCnt != 3 {
		t.Fatalf("expected 3 total public works for tag 10, got %d err=%v", tagCnt, err)
	}

	// 7. Archive one work & verify AssetReader scans active works, scrubbedKey, removed works, and series cover!
	if err := st.DeleteWork(ctx, ch3.WorkID, "author-1", false, 1700000007000); err != nil {
		t.Fatalf("DeleteWork failed: %v", err)
	}
	reloadedSeries, _ = st.GetSeries(ctx, series.SeriesID)
	if reloadedSeries.ChapterCount != 2 {
		t.Fatalf("expected chapterCount decremented to 2 after delete, got %d", reloadedSeries.ChapterCount)
	}

	var observedUses []media.Use
	reader := AssetReader{Store: ds}
	if err := reader.AssetUses(ctx, 16, func(p media.Page) error {
		observedUses = append(observedUses, p.Uses...)
		return nil
	}); err != nil {
		t.Fatalf("AssetUses scan failed: %v", err)
	}
	wantFPs := []string{
		media.Fingerprint("photo-1.jpg"),
		media.Fingerprint("variants/photo-1/scrubbed.jpg"),
		media.Fingerprint("m-ch3-p1.png"), // archived in removed-visual-works
		media.Fingerprint("series-cover.png"),
	}
	gotFPs := map[string]bool{}
	for _, u := range observedUses {
		gotFPs[u.Fingerprint] = true
	}
	for _, fp := range wantFPs {
		if !gotFPs[fp] {
			t.Fatalf("AssetReader missed expected asset fingerprint %s (observed %d uses)", fp, len(observedUses))
		}
	}
}
