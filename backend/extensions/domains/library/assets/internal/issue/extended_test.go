package issue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
)

type fakeEnqueuer struct {
	mu      sync.Mutex
	reqs    []jobs.Request
	nextID  string
	err     error
}

func (f *fakeEnqueuer) Enqueue(_ context.Context, req jobs.Request) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, req)
	if f.err != nil {
		return "", f.err
	}
	if f.nextID != "" {
		return f.nextID, nil
	}
	return "job-1", nil
}

func (*fakeEnqueuer) CancelByDedupe(context.Context, string) error { return nil }
func (*fakeEnqueuer) GetStatus(context.Context, string) (jobs.Record, bool, error) {
	return jobs.Record{}, false, nil
}

type fakeObjects struct {
	mu     sync.Mutex
	source map[string][]byte
	puts   map[string]putRecord
}

type putRecord struct {
	data         []byte
	size         int64
	contentType  string
	cacheControl string
}

func newFakeObjects(source map[string][]byte) *fakeObjects {
	return &fakeObjects{
		source: source,
		puts:   map[string]putRecord{},
	}
}

func (*fakeObjects) DriverName() string { return "mem" }

func (f *fakeObjects) PutObject(_ context.Context, in objectstore.PutInput) (objectstore.ObjectInfo, error) {
	b, err := io.ReadAll(in.Body)
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.puts[in.Key] = putRecord{
		data:         b,
		size:         in.Size,
		contentType:  in.ContentType,
		cacheControl: in.CacheControl,
	}
	return objectstore.ObjectInfo{Key: in.Key, Size: int64(len(b))}, nil
}

func (f *fakeObjects) GetObject(_ context.Context, in objectstore.GetInput) (objectstore.GetOutput, error) {
	f.mu.Lock()
	data, ok := f.source[in.Key]
	f.mu.Unlock()
	if !ok {
		return objectstore.GetOutput{}, objectstore.ErrNotFound
	}
	return objectstore.GetOutput{
		Body: io.NopCloser(bytes.NewReader(data)),
		Info: objectstore.ObjectInfo{Key: in.Key, Size: int64(len(data))},
	}, nil
}

func (*fakeObjects) HeadObject(context.Context, string) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, objectstore.ErrNotFound
}
func (*fakeObjects) DeleteObject(context.Context, string) error { return nil }
func (*fakeObjects) ListPrefix(context.Context, string, int, string) (objectstore.ListOutput, error) {
	return objectstore.ListOutput{}, nil
}
func (*fakeObjects) PresignPut(_ context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{
		URL:       "https://storage.invalid/put/" + in.Key,
		Method:    "PUT",
		ExpiresAt: time.UnixMilli(1700000660000),
	}, nil
}
func (*fakeObjects) PresignGet(context.Context, objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, nil
}
func (*fakeObjects) InitMultipart(_ context.Context, key, _ string) (objectstore.MultipartInit, error) {
	return objectstore.MultipartInit{UploadID: "provider-" + key}, nil
}
func (*fakeObjects) PresignUploadPart(context.Context, string, string, int32, time.Duration) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, nil
}
func (*fakeObjects) CompleteMultipart(_ context.Context, key, _ string, _ []objectstore.CompletedPart) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{Key: key, ETag: "etag-1", Size: 1024}, nil
}
func (*fakeObjects) AbortMultipart(context.Context, string, string) error { return nil }

type fakeMetadataStore struct {
	mu       sync.Mutex
	upserted []api.AssetExtendedMetadata
}

func (*fakeMetadataStore) UpsertMetadata(context.Context, api.AssetMetadata) error { return nil }
func (*fakeMetadataStore) GetMetadata(context.Context, string) (api.AssetMetadata, bool, error) {
	return api.AssetMetadata{}, false, nil
}
func (*fakeMetadataStore) BatchMetadata(context.Context, []string) (map[string]api.AssetMetadata, error) {
	return nil, nil
}
func (s *fakeMetadataStore) UpsertExtendedMetadata(_ context.Context, meta api.AssetExtendedMetadata) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.upserted = append(s.upserted, meta)
	return nil
}
func (s *fakeMetadataStore) GetExtendedMetadata(_ context.Context, key string) (api.AssetExtendedMetadata, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.upserted) - 1; i >= 0; i-- {
		if s.upserted[i].AssetKey == key {
			return s.upserted[i], true, nil
		}
	}
	return api.AssetExtendedMetadata{}, false, nil
}
func (s *fakeMetadataStore) BatchExtendedMetadata(_ context.Context, keys []string) (map[string]api.AssetExtendedMetadata, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]api.AssetExtendedMetadata, len(keys))
	for _, k := range keys {
		for i := len(s.upserted) - 1; i >= 0; i-- {
			if s.upserted[i].AssetKey == k {
				out[k] = s.upserted[i]
				break
			}
		}
	}
	return out, nil
}

type fakeProcessor struct {
	mu       sync.Mutex
	lastReq  mediaproc.ImageRequest
	onInvoke func(ctx context.Context, req mediaproc.ImageRequest) (mediaproc.ImageResult, error)
}

func (*fakeProcessor) Probe(context.Context, string) (mediaproc.MediaInfo, error) {
	return mediaproc.MediaInfo{}, nil
}
func (*fakeProcessor) TranscodeAdaptive(context.Context, mediaproc.TranscodeRequest, mediaproc.ProgressFunc) (mediaproc.TranscodeResult, error) {
	return mediaproc.TranscodeResult{}, nil
}
func (*fakeProcessor) ExtractCandidateCovers(context.Context, string, string, int) ([]string, error) {
	return nil, nil
}
func (*fakeProcessor) GenerateSprites(context.Context, mediaproc.SpriteRequest) (mediaproc.SpriteResult, error) {
	return mediaproc.SpriteResult{}, nil
}
func (p *fakeProcessor) ProcessImage(ctx context.Context, req mediaproc.ImageRequest) (mediaproc.ImageResult, error) {
	p.mu.Lock()
	p.lastReq = req
	fn := p.onInvoke
	p.mu.Unlock()
	if fn != nil {
		return fn(ctx, req)
	}
	return mediaproc.ImageResult{Width: 100, Height: 100, BlurHash: "L00000"}, nil
}

type fakeMultipartStore struct {
	discardJournal
	mu       sync.Mutex
	sessions map[string]api.MultipartSessionRecord
}

func newFakeMultipartStore() *fakeMultipartStore {
	return &fakeMultipartStore{sessions: map[string]api.MultipartSessionRecord{}}
}

func (s *fakeMultipartStore) CreateMultipartSession(_ context.Context, rec api.MultipartSessionRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[rec.UploadID] = rec
	return nil
}

func (s *fakeMultipartStore) FindMultipartSession(_ context.Context, uploadID string) (api.MultipartSessionRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.sessions[uploadID]
	return rec, ok, nil
}

func (s *fakeMultipartStore) MarkMultipartStatus(_ context.Context, uploadID, expectedStatus, newStatus string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.sessions[uploadID]
	if !ok || rec.Status != expectedStatus {
		return false, nil
	}
	rec.Status = newStatus
	s.sessions[uploadID] = rec
	return true, nil
}

func TestNewPurposesAcceptedAndClassified(t *testing.T) {
	newImagePurposes := []string{
		"illustration-image", "manga-page", "photo-original",
		"qa-image", "wiki-image", "poll-image",
		"commerce-cover", "merch-image", "promo-creative",
	}
	newNonImagePurposes := []string{
		"form-attachment", "form-export", "commerce-asset",
	}

	objs := newFakeObjects(nil)
	signer := PurposeUploads{
		Clock:   frozenTime{time.UnixMilli(1700000000000)},
		Objects: objs,
		Journal: discardJournal{},
	}
	fallbackSigner := PurposeUploads{
		Clock:        frozenTime{time.UnixMilli(1700000000000)},
		ImageAdapter: &captureSign{},
		Journal:      discardJournal{},
	}

	for _, purpose := range newImagePurposes {
		if !validPurpose(purpose) || !isImagePurpose(purpose) {
			t.Fatalf("purpose %q should be valid and image", purpose)
		}
		grant, err := signer.SignDirectUpload(t.Context(), "u-42", purpose, "image/png", 1024)
		if err != nil || !strings.HasPrefix(grant.AssetKey, purpose+"-u-42-") {
			t.Fatalf("SignDirectUpload(%q) failed: grant=%+v err=%v", purpose, grant, err)
		}
		fbGrant, err := fallbackSigner.SignDirectUpload(t.Context(), "u-42", purpose, "image/png", 1024)
		if err != nil || fbGrant.Method != "POST" {
			t.Fatalf("fallback SignDirectUpload(%q) failed: grant=%+v err=%v", purpose, fbGrant, err)
		}
	}

	for _, purpose := range newNonImagePurposes {
		if !validPurpose(purpose) || isImagePurpose(purpose) {
			t.Fatalf("purpose %q should be valid and non-image", purpose)
		}
		grant, err := signer.SignDirectUpload(t.Context(), "u-42", purpose, "application/pdf", 2048)
		if err != nil || !strings.HasPrefix(grant.AssetKey, purpose+"-u-42-") {
			t.Fatalf("SignDirectUpload(%q) failed: grant=%+v err=%v", purpose, grant, err)
		}
		if _, err := fallbackSigner.SignDirectUpload(t.Context(), "u-42", purpose, "application/pdf", 2048); !errors.Is(err, objectstore.ErrUnavailable) {
			t.Fatalf("non-image purpose %q unexpectedly used ImageAdapter fallback: %v", purpose, err)
		}
	}

	if _, err := signer.SignDirectUpload(t.Context(), "u-42", "unknown-purpose", "image/png", 1024); err == nil {
		t.Fatal("expected unknown purpose to be rejected")
	}
}

func TestEnqueueImageProcessValidationAndPayload(t *testing.T) {
	enq := &fakeEnqueuer{nextID: "job-img-99"}
	svc := PurposeUploads{Enqueuer: enq}

	if _, err := svc.EnqueueImageProcess(t.Context(), api.ImageProcessEnqueueInput{Owner: "u1", Purpose: "photo-original"}); err == nil {
		t.Fatal("expected error for missing assetKey")
	}
	if _, err := svc.EnqueueImageProcess(t.Context(), api.ImageProcessEnqueueInput{AssetKey: "k1", Purpose: "photo-original"}); err == nil {
		t.Fatal("expected error for missing owner")
	}
	for _, nonImg := range []string{"", "form-attachment", "form-export", "commerce-asset", "unknown"} {
		if _, err := svc.EnqueueImageProcess(t.Context(), api.ImageProcessEnqueueInput{AssetKey: "k1", Owner: "u1", Purpose: nonImg}); err == nil {
			t.Fatalf("expected error for non-image purpose %q", nonImg)
		}
	}

	unavailable := PurposeUploads{}
	if _, err := unavailable.EnqueueImageProcess(t.Context(), api.ImageProcessEnqueueInput{AssetKey: "k1", Owner: "u1", Purpose: "photo-original"}); !errors.Is(err, jobs.ErrUnavailable) {
		t.Fatalf("expected jobs.ErrUnavailable with nil enqueuer, got %v", err)
	}

	jobID, err := svc.EnqueueImageProcess(t.Context(), api.ImageProcessEnqueueInput{
		AssetKey:          "photo-original-u1-abc-123",
		Owner:             "u1",
		Purpose:           "photo-original",
		ExtractEXIF:       true,
		StripGPS:          true,
		ExtractPalette:    true,
		PaletteMaxColors:  6,
		ScrubOriginalEXIF: true,
		WatermarkEnabled:  true,
		WatermarkText:     "© artist",
		WatermarkOpacity:  0.35,
	})
	if err != nil {
		t.Fatalf("EnqueueImageProcess failed: %v", err)
	}
	if jobID != "job-img-99" {
		t.Fatalf("unexpected jobID: %q", jobID)
	}
	if len(enq.reqs) != 1 {
		t.Fatalf("expected 1 enqueued request, got %d", len(enq.reqs))
	}
	req := enq.reqs[0]
	if req.Queue != jobs.QueueMedia || req.Kind != JobKindProcessImage || req.DedupeKey != "imgproc:photo-original-u1-abc-123" {
		t.Fatalf("unexpected job request metadata: %+v", req)
	}
	var got ImageProcessPayload
	if err := json.Unmarshal(req.Payload, &got); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if got.AssetKey != "photo-original-u1-abc-123" || got.Owner != "u1" || got.Purpose != "photo-original" ||
		!got.ExtractEXIF || !got.StripGPS || !got.ExtractPalette || got.PaletteMaxColors != 6 ||
		!got.ScrubOriginalEXIF || !got.WatermarkEnabled || got.WatermarkText != "© artist" || got.WatermarkOpacity != 0.35 {
		t.Fatalf("unexpected enqueued payload: %+v", got)
	}
}

func TestImageProcessHandlerRichPurposeDefaultsAndOverrides(t *testing.T) {
	for _, richPurpose := range []string{"illustration-image", "manga-page", "photo-original"} {
		t.Run("defaults-"+richPurpose, func(t *testing.T) {
			key := richPurpose + "-u1-1"
			objs := newFakeObjects(map[string][]byte{key: []byte("raw-image-bytes")})
			proc := &fakeProcessor{}
			st := &fakeMetadataStore{}
			spec := ImageProcessHandler(st, objs, proc, frozenTime{time.UnixMilli(1700000001000)})

			payload, err := json.Marshal(ImageProcessPayload{
				AssetKey: key,
				Owner:    "u1",
				Purpose:  richPurpose,
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := spec.Handle(t.Context(), jobs.JobContext{Payload: payload}); err != nil {
				t.Fatalf("handler failed: %v", err)
			}
			if !proc.lastReq.ExtractEXIF || !proc.lastReq.StripGPS || !proc.lastReq.ExtractPalette || proc.lastReq.PaletteMaxColors != 5 {
				t.Fatalf("expected rich defaults for %q, got %+v", richPurpose, proc.lastReq)
			}
		})
	}

	t.Run("explicit-zero-override", func(t *testing.T) {
		key := "photo-original-u1-override"
		objs := newFakeObjects(map[string][]byte{key: []byte("raw")})
		proc := &fakeProcessor{}
		st := &fakeMetadataStore{}
		spec := ImageProcessHandler(st, objs, proc, frozenTime{time.UnixMilli(1700000001000)})

		rawJSON := []byte(`{"assetKey":"photo-original-u1-override","owner":"u1","purpose":"photo-original","extractExif":false,"stripGps":false,"extractPalette":false,"paletteMaxColors":0}`)
		if err := spec.Handle(t.Context(), jobs.JobContext{Payload: rawJSON}); err != nil {
			t.Fatalf("handler failed: %v", err)
		}
		if proc.lastReq.ExtractEXIF || proc.lastReq.StripGPS || proc.lastReq.ExtractPalette || proc.lastReq.PaletteMaxColors != 0 {
			t.Fatalf("explicit zero overrides were clobbered: %+v", proc.lastReq)
		}
	})

	t.Run("partial-override-with-watermark", func(t *testing.T) {
		key := "illustration-image-u1-wm"
		objs := newFakeObjects(map[string][]byte{key: []byte("raw")})
		proc := &fakeProcessor{}
		st := &fakeMetadataStore{}
		spec := ImageProcessHandler(st, objs, proc, frozenTime{time.UnixMilli(1700000001000)})

		payload, err := json.Marshal(ImageProcessPayload{
			AssetKey:          key,
			Owner:             "u1",
			Purpose:           "illustration-image",
			PaletteMaxColors:  8,
			ScrubOriginalEXIF: true,
			WatermarkEnabled:  true,
			WatermarkText:     "@dokidoki",
			WatermarkOpacity:  0.4,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := spec.Handle(t.Context(), jobs.JobContext{Payload: payload}); err != nil {
			t.Fatalf("handler failed: %v", err)
		}
		req := proc.lastReq
		if !req.ExtractEXIF || !req.StripGPS || !req.ExtractPalette || req.PaletteMaxColors != 8 ||
			!req.ScrubOriginalEXIF || !req.Watermark.Enabled || req.Watermark.Text != "@dokidoki" || req.Watermark.Opacity != 0.4 {
			t.Fatalf("unexpected processor request: %+v", req)
		}
	})

	t.Run("non-rich-purpose-no-defaults", func(t *testing.T) {
		key := "qa-image-u1-1"
		objs := newFakeObjects(map[string][]byte{key: []byte("raw")})
		proc := &fakeProcessor{}
		st := &fakeMetadataStore{}
		spec := ImageProcessHandler(st, objs, proc, frozenTime{time.UnixMilli(1700000001000)})

		payload, err := json.Marshal(ImageProcessPayload{
			AssetKey: key,
			Owner:    "u1",
			Purpose:  "qa-image",
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := spec.Handle(t.Context(), jobs.JobContext{Payload: payload}); err != nil {
			t.Fatalf("handler failed: %v", err)
		}
		if proc.lastReq.ExtractEXIF || proc.lastReq.StripGPS || proc.lastReq.ExtractPalette || proc.lastReq.PaletteMaxColors != 0 {
			t.Fatalf("non-rich purpose unexpectedly got rich defaults: %+v", proc.lastReq)
		}
	})
}

func TestImageProcessHandlerUploadsScrubbedOriginalAndPersistsExtendedMetadata(t *testing.T) {
	const assetKey = "photo-original-42-deadbeef-1700000000000"
	objs := newFakeObjects(map[string][]byte{assetKey: []byte("jpeg-source-bytes")})
	st := &fakeMetadataStore{}
	clk := frozenTime{time.UnixMilli(1700000005555)}

	proc := &fakeProcessor{
		onInvoke: func(_ context.Context, req mediaproc.ImageRequest) (mediaproc.ImageResult, error) {
			thumbPath := filepath.Join(req.OutputDir, "thumb.webp")
			thumbData := []byte("webp-thumb-bytes")
			if err := os.WriteFile(thumbPath, thumbData, 0o600); err != nil {
				return mediaproc.ImageResult{}, err
			}
			scrubbedPath := filepath.Join(req.OutputDir, "original-clean.jpg")
			scrubbedData := []byte("scrubbed-jpeg-bytes-without-gps")
			if err := os.WriteFile(scrubbedPath, scrubbedData, 0o600); err != nil {
				return mediaproc.ImageResult{}, err
			}
			return mediaproc.ImageResult{
				Width:    4000,
				Height:   3000,
				BlurHash: "LEHV6nWB2yk8pyo0adR*.7kCMdnj",
				Variants: []mediaproc.ImageVariant{
					{
						Preset: "thumb",
						Format: "webp",
						Width:  400,
						Height: 300,
						Path:   thumbPath,
						Bytes:  int64(len(thumbData)),
					},
				},
				EXIF: &mediaproc.EXIFMetadata{
					Make:         "SONY",
					Model:        "ILCE-7M4",
					LensModel:    "FE 35mm F1.4 GM",
					FocalLength:  "35mm",
					Aperture:     "f/1.4",
					ExposureTime: "1/500",
					ISO:          100,
					TakenAt:      1700000000000,
					Orientation:  1,
					ColorSpace:   "sRGB",
					HasGPS:       true,
					GPSScrubbed:  true,
				},
				DominantColors:       []string{"#223344", "#ddeeff", "#aa5522"},
				EXIFScrubbed:         true,
				ScrubbedOriginalPath: scrubbedPath,
			}, nil
		},
	}

	payload, err := json.Marshal(ImageProcessPayload{
		AssetKey:          assetKey,
		Owner:             "42",
		Purpose:           "photo-original",
		ScrubOriginalEXIF: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	spec := ImageProcessHandler(st, objs, proc, clk)
	if err := spec.Handle(t.Context(), jobs.JobContext{Payload: payload}); err != nil {
		t.Fatalf("ImageProcessHandler failed: %v", err)
	}

	wantScrubbedKey := "variants/" + assetKey + "/scrubbed.jpg"
	scrubbedPut, ok := objs.puts[wantScrubbedKey]
	if !ok {
		t.Fatalf("expected scrubbed upload at %q, puts=%v", wantScrubbedKey, objs.puts)
	}
	if string(scrubbedPut.data) != "scrubbed-jpeg-bytes-without-gps" ||
		scrubbedPut.size != int64(len("scrubbed-jpeg-bytes-without-gps")) ||
		scrubbedPut.contentType != "image/jpeg" {
		t.Fatalf("unexpected scrubbed upload record: %+v", scrubbedPut)
	}
	if _, ok := objs.puts["variants/"+assetKey+"/thumb.webp"]; !ok {
		t.Fatalf("expected variant upload for thumb.webp")
	}

	if len(st.upserted) != 1 {
		t.Fatalf("expected 1 metadata upsert, got %d", len(st.upserted))
	}
	meta := st.upserted[0]
	if meta.AssetKey != assetKey || meta.Owner != "42" || meta.Purpose != "photo-original" ||
		meta.Width != 4000 || meta.Height != 3000 || meta.BlurHash != "LEHV6nWB2yk8pyo0adR*.7kCMdnj" ||
		meta.Status != "ready" || meta.UpdatedAt != 1700000005555 ||
		!meta.EXIFScrubbed || meta.ScrubbedKey != wantScrubbedKey ||
		!slices.Equal(meta.DominantColors, []string{"#223344", "#ddeeff", "#aa5522"}) {
		t.Fatalf("unexpected persisted metadata: %+v", meta)
	}
	if meta.EXIF == nil || meta.EXIF.Make != "SONY" || meta.EXIF.Model != "ILCE-7M4" ||
		meta.EXIF.LensModel != "FE 35mm F1.4 GM" || meta.EXIF.FocalLength != "35mm" ||
		meta.EXIF.Aperture != "f/1.4" || meta.EXIF.ExposureTime != "1/500" ||
		meta.EXIF.ISO != 100 || meta.EXIF.TakenAt != 1700000000000 ||
		meta.EXIF.Orientation != 1 || meta.EXIF.ColorSpace != "sRGB" ||
		!meta.EXIF.HasGPS || !meta.EXIF.GPSScrubbed {
		t.Fatalf("unexpected persisted EXIF: %+v", meta.EXIF)
	}
}

func TestCompleteMultipartEnqueuesImageJobOnlyForImagePurposes(t *testing.T) {
	enq := &fakeEnqueuer{}
	mpStore := newFakeMultipartStore()
	svc := MultipartService{
		Clock:    frozenTime{time.UnixMilli(1700000000000)},
		Store:    mpStore,
		Objects:  newFakeObjects(nil),
		Enqueuer: enq,
	}

	imgSess, err := svc.InitMultipart(t.Context(), "u1", "photo-original", "image/jpeg", 4096)
	if err != nil {
		t.Fatalf("InitMultipart(photo-original): %v", err)
	}
	if _, err := svc.CompleteMultipart(t.Context(), "u1", imgSess.UploadID, []api.CompletedPartInput{{PartNumber: 1, ETag: "e1"}}); err != nil {
		t.Fatalf("CompleteMultipart(photo-original): %v", err)
	}

	nonImgSess, err := svc.InitMultipart(t.Context(), "u1", "commerce-asset", "application/zip", 8192)
	if err != nil {
		t.Fatalf("InitMultipart(commerce-asset): %v", err)
	}
	if _, err := svc.CompleteMultipart(t.Context(), "u1", nonImgSess.UploadID, []api.CompletedPartInput{{PartNumber: 1, ETag: "e2"}}); err != nil {
		t.Fatalf("CompleteMultipart(commerce-asset): %v", err)
	}

	if len(enq.reqs) != 1 || enq.reqs[0].DedupeKey != "imgproc:"+imgSess.AssetKey {
		t.Fatalf("expected exactly 1 image job for photo-original, got %+v", enq.reqs)
	}
}

type fakePartListingObjects struct {
	*fakeObjects
	parts []objectstore.UploadedPart
}

func (f fakePartListingObjects) ListMultipartParts(_ context.Context, _, _ string) ([]objectstore.UploadedPart, error) {
	return slices.Clone(f.parts), nil
}

func TestGetMultipartStatusEnforcesOwnerExpiryAndSortedParts(t *testing.T) {
	mpStore := newFakeMultipartStore()
	now := time.UnixMilli(1700000000000).UTC()
	svc := MultipartService{
		Clock: frozenTime{now},
		Store: mpStore,
		Objects: fakePartListingObjects{
			fakeObjects: newFakeObjects(nil),
			parts: []objectstore.UploadedPart{
				{PartNumber: 2, ETag: "etag-2", Size: 8388608},
				{PartNumber: 1, ETag: "etag-1", Size: 8388608},
			},
		},
	}

	sess, err := svc.InitMultipart(t.Context(), "acc-owner", "video-stream", "video/mp4", 32*1024*1024)
	if err != nil {
		t.Fatalf("InitMultipart: %v", err)
	}

	if _, err := svc.GetMultipartStatus(t.Context(), "acc-intruder", sess.UploadID); !errors.Is(err, objectstore.ErrOwnershipMismatch) {
		t.Fatalf("expected ErrOwnershipMismatch for intruder, got %v", err)
	}

	st, err := svc.GetMultipartStatus(t.Context(), "acc-owner", sess.UploadID)
	if err != nil {
		t.Fatalf("GetMultipartStatus: %v", err)
	}
	if st.UploadID != sess.UploadID || st.AssetKey != sess.AssetKey || st.Purpose != "video-stream" || st.DeclaredBytes != 32*1024*1024 || len(st.Parts) != 2 {
		t.Fatalf("unexpected status: %+v", st)
	}
	if st.Parts[0].PartNumber != 1 || st.Parts[0].ETag != "etag-1" || st.Parts[1].PartNumber != 2 || st.Parts[1].ETag != "etag-2" {
		t.Fatalf("expected sorted uploaded parts, got %+v", st.Parts)
	}

	expiredSvc := svc
	expiredSvc.Clock = frozenTime{now.Add(7 * time.Hour)}
	if _, err := expiredSvc.GetMultipartStatus(t.Context(), "acc-owner", sess.UploadID); !errors.Is(err, objectstore.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after session expiry, got %v", err)
	}
}
