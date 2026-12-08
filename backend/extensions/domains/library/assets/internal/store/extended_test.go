package store

import (
	"slices"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestMetadataDocStoreOmitEmptyAndRoundTrip(t *testing.T) {
	minimal := metadataDoc{
		AssetKey:  "moment-image-1-abc",
		Owner:     "1",
		Purpose:   "moment-image",
		Width:     800,
		Height:    600,
		BlurHash:  "L00000",
		Status:    "ready",
		UpdatedAt: 1700000000000,
	}
	m, err := datastore.EncodeDoc(minimal)
	if err != nil {
		t.Fatalf("encode minimal metadataDoc: %v", err)
	}
	for _, omitted := range []string{"exif", "dominantColors", "exifScrubbed", "scrubbedKey"} {
		if _, exists := m[omitted]; exists {
			t.Fatalf("expected empty optional field %q to be omitted from encoded doc, got %v", omitted, m)
		}
	}

	full := metadataDoc{
		AssetKey: "photo-original-9-xyz",
		Owner:    "9",
		Purpose:  "photo-original",
		Width:    6000,
		Height:   4000,
		BlurHash: "L6PZfSi_.AyE_3t7t7R**0o#DgR4",
		Status:   "ready",
		Variants: []variantDoc{
			{Preset: "thumb", Format: "webp", Width: 400, Height: 267, Key: "variants/photo-original-9-xyz/thumb.webp", Bytes: 12000},
		},
		EXIF: &exifDoc{
			Make:         "Canon",
			Model:        "EOS R5",
			LensModel:    "RF50mm F1.2 L USM",
			FocalLength:  "50mm",
			Aperture:     "f/1.2",
			ExposureTime: "1/1000",
			ISO:          200,
			TakenAt:      1700000000123,
			Orientation:  1,
			ColorSpace:   "Display P3",
			HasGPS:       true,
			GPSScrubbed:  true,
		},
		DominantColors: []string{"#102030", "#405060"},
		EXIFScrubbed:   true,
		ScrubbedKey:    "variants/photo-original-9-xyz/scrubbed.jpg",
		UpdatedAt:      1700000005000,
	}
	encoded, err := datastore.EncodeDoc(full)
	if err != nil {
		t.Fatalf("encode full metadataDoc: %v", err)
	}
	var decoded metadataDoc
	if err := datastore.DecodeDoc(encoded, &decoded); err != nil {
		t.Fatalf("decode full metadataDoc: %v", err)
	}

	base := toAPIMetadata(decoded)
	if base.AssetKey != full.AssetKey || base.Width != 6000 || len(base.Variants) != 1 {
		t.Fatalf("unexpected base AssetMetadata: %+v", base)
	}

	ext := toAPIExtendedMetadata(decoded)
	if ext.EXIF == nil || ext.EXIF.Make != "Canon" || ext.EXIF.Model != "EOS R5" ||
		ext.EXIF.LensModel != "RF50mm F1.2 L USM" || ext.EXIF.ISO != 200 ||
		!ext.EXIF.HasGPS || !ext.EXIF.GPSScrubbed ||
		!slices.Equal(ext.DominantColors, []string{"#102030", "#405060"}) ||
		!ext.EXIFScrubbed || ext.ScrubbedKey != "variants/photo-original-9-xyz/scrubbed.jpg" {
		t.Fatalf("unexpected extended AssetExtendedMetadata: %+v", ext)
	}
}

func TestBuildExtendedMetadataUpdate(t *testing.T) {
	withExt := buildExtendedMetadataUpdate(api.AssetExtendedMetadata{
		AssetKey: "k1",
		Owner:    "u1",
		Purpose:  "photo-original",
		Width:    100,
		Height:   100,
		Status:   "ready",
		EXIF: &api.AssetEXIF{
			Make:        "Fujifilm",
			Model:       "X-T5",
			ISO:         160,
			HasGPS:      true,
			GPSScrubbed: true,
		},
		DominantColors: []string{"#ffffff"},
		EXIFScrubbed:   true,
		ScrubbedKey:    "variants/k1/scrubbed.jpg",
		UpdatedAt:      123,
	})
	setFields := map[string]any{}
	for _, step := range withExt.Steps {
		if step.Op == datastore.MutUnset {
			t.Fatalf("expected no MutUnset when all extended fields populated, got %+v", step)
		}
		if step.Op == datastore.MutSet {
			setFields[step.Field] = step.Value
		}
	}
	if _, ok := setFields["exif"]; !ok {
		t.Fatal("expected exif in MutSet")
	}
	if setFields["exifScrubbed"] != true || setFields["scrubbedKey"] != "variants/k1/scrubbed.jpg" {
		t.Fatalf("unexpected MutSet values: %+v", setFields)
	}

	withoutExt := buildExtendedMetadataUpdate(api.AssetExtendedMetadata{
		AssetKey:  "k2",
		Owner:     "u1",
		Purpose:   "moment-image",
		Width:     100,
		Height:    100,
		Status:    "ready",
		UpdatedAt: 456,
	})
	unsetFields := map[string]bool{}
	for _, step := range withoutExt.Steps {
		if step.Op == datastore.MutUnset {
			unsetFields[step.Field] = true
		}
	}
	for _, field := range []string{"exif", "dominantColors", "exifScrubbed", "scrubbedKey"} {
		if !unsetFields[field] {
			t.Fatalf("expected %q in MutUnset, got %+v", field, unsetFields)
		}
	}
}

func TestExtendedMetadataAndMultipartPersistence(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.assets", Schema())
	s := New(ds)
	ctx := t.Context()

	err := s.UpsertExtendedMetadata(ctx, api.AssetExtendedMetadata{
		AssetKey:       "photo-1",
		Owner:          "u1",
		Purpose:        "photo-original",
		Width:          1920,
		Height:         1080,
		Status:         "ready",
		EXIF:           &api.AssetEXIF{Make: "Sony", Model: "A7IV", ISO: 100},
		DominantColors: []string{"#112233"},
		EXIFScrubbed:   true,
		ScrubbedKey:    "scrubbed/photo-1.jpg",
		UpdatedAt:      1000,
	})
	if err != nil {
		t.Fatalf("UpsertExtendedMetadata: %v", err)
	}
	got, ok, err := s.GetExtendedMetadata(ctx, "photo-1")
	if err != nil || !ok || got.EXIF == nil || got.EXIF.Make != "Sony" {
		t.Fatalf("GetExtendedMetadata=(%+v,%v,%v)", got, ok, err)
	}
	batch, err := s.BatchExtendedMetadata(ctx, []string{"photo-1", "missing"})
	if err != nil || len(batch) != 1 || batch["photo-1"].ScrubbedKey != "scrubbed/photo-1.jpg" {
		t.Fatalf("BatchExtendedMetadata=%+v err=%v", batch, err)
	}

	now := time.Now().UTC().Truncate(time.Millisecond)
	if err := s.CreateMultipartSession(ctx, api.MultipartSessionRecord{
		UploadID:         "up-1",
		ProviderUploadID: "prov-1",
		ObjectKey:        "videos/up-1.mp4",
		Owner:            "u1",
		Purpose:          "video-stream",
		ContentType:      "video/mp4",
		DeclaredBytes:    1024,
		Status:           "open",
		CreatedAt:        now,
		ExpiresAt:        now.Add(time.Hour),
	}); err != nil {
		t.Fatalf("CreateMultipartSession: %v", err)
	}
	rec, found, err := s.FindMultipartSession(ctx, "up-1")
	if err != nil || !found || rec.Status != "open" {
		t.Fatalf("FindMultipartSession=(%+v,%v,%v)", rec, found, err)
	}
	matched, err := s.MarkMultipartStatus(ctx, "up-1", "open", "completed")
	if err != nil || !matched {
		t.Fatalf("MarkMultipartStatus=(%v,%v)", matched, err)
	}
}
