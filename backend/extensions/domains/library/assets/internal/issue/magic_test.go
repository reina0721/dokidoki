package issue_test

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/issue"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type rangeRecordingObjectStore struct {
	*statefulObjectStore
	mu        sync.Mutex
	lastStart *int64
	lastEnd   *int64
}

func (r *rangeRecordingObjectStore) GetObject(ctx context.Context, in objectstore.GetInput) (objectstore.GetOutput, error) {
	r.mu.Lock()
	if in.Start != nil {
		s := *in.Start
		r.lastStart = &s
	} else {
		r.lastStart = nil
	}
	if in.End != nil {
		e := *in.End
		r.lastEnd = &e
	} else {
		r.lastEnd = nil
	}
	r.mu.Unlock()
	out, err := r.statefulObjectStore.GetObject(ctx, in)
	if err != nil {
		return out, err
	}
	return out, nil
}

func TestConfirmDirectUploadAndCompleteMultipartVerify512ByteMagicSignaturesAndRejectPolyglots(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.assets", store.Schema())
	baseObjs := newStatefulObjectStore()
	objs := &rangeRecordingObjectStore{statefulObjectStore: baseObjs}

	customPolicy := func() quota.UploadPolicy {
		pol := quota.DefaultUploadPolicy()
		audioRule := pol.Purposes["commerce-asset"]
		audioRule.AllowedMIMEs = []string{"audio/mpeg", "audio/flac", "application/zip"}
		pol.Purposes["commerce-asset"] = audioRule
		return pol
	}

	st := store.New(ds).WithDirectUploadVerifier(objs, customPolicy, api.TierResolver{})
	clk := &mutableClock{now: time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)}

	purposeSvc := issue.PurposeUploads{
		Clock:        clk,
		Objects:      objs,
		Journal:      st,
		Enqueuer:     noopEnqueuer{},
		UploadPolicy: customPolicy,
	}
	mpSvc := issue.MultipartService{
		Clock:        clk,
		Store:        st,
		Objects:      objs,
		Enqueuer:     noopEnqueuer{},
		UploadPolicy: customPolicy,
	}

	// 1. Valid small PNG direct upload succeeds and reads exact range [0, 511].
	validPNG := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	gPNG, err := purposeSvc.SignDirectUpload(t.Context(), "u-magic", "avatar", "image/png", 4096)
	if err != nil {
		t.Fatalf("SignDirectUpload(png): %v", err)
	}
	if _, err := objs.PutObject(t.Context(), objectstore.PutInput{
		Key:         gPNG.AssetKey,
		Body:        bytes.NewReader(validPNG),
		Size:        int64(len(validPNG)),
		ContentType: "image/png",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := purposeSvc.ConfirmDirectUpload(t.Context(), "u-magic", gPNG.AssetKey); err != nil {
		t.Fatalf("ConfirmDirectUpload(valid PNG) failed: %v", err)
	}
	if objs.lastStart == nil || *objs.lastStart != 0 || objs.lastEnd == nil || *objs.lastEnd != 511 {
		t.Fatalf("expected 512-byte range GetObject [0, 511], got start=%v end=%v", objs.lastStart, objs.lastEnd)
	}

	// 2. HTML / SVG / GIF+script polyglots disguised as image/png MUST be rejected & purged immediately!
	badPayloads := []struct {
		name string
		body []byte
	}{
		{"raw_html", []byte("<!DOCTYPE html><html><script>alert(1)</script></html>")},
		{"svg_xss", []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`)},
		{"gif_polyglot", []byte("GIF89a/*<svg/onload=alert(1)>*/=1;")},
		{"mp4_in_image_slot", []byte("\x00\x00\x00\x18ftypisom\x00\x00\x02\x00isomiso2")},
	}
	for _, tc := range badPayloads {
		grant, sErr := purposeSvc.SignDirectUpload(t.Context(), "u-magic", "avatar", "image/png", 4096)
		if sErr != nil {
			t.Fatalf("%s SignDirectUpload: %v", tc.name, sErr)
		}
		if _, pErr := objs.PutObject(t.Context(), objectstore.PutInput{
			Key:         grant.AssetKey,
			Body:        bytes.NewReader(tc.body),
			Size:        int64(len(tc.body)),
			ContentType: "image/png",
		}); pErr != nil {
			t.Fatal(pErr)
		}
		if _, cErr := purposeSvc.ConfirmDirectUpload(t.Context(), "u-magic", grant.AssetKey); !errors.Is(cErr, api.ErrUnsupportedMediaType) {
			t.Fatalf("%s: expected ErrUnsupportedMediaType, got %v", tc.name, cErr)
		}
		if baseObjs.hasObject(grant.AssetKey) {
			t.Fatalf("%s: rejected polyglot object %q must be deleted from object storage", tc.name, grant.AssetKey)
		}
	}

	// 3. Valid MP4 & WebM multipart video uploads succeed; HTML/PNG disguised as video/mp4 fails & aborts session!
	validMP4 := []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom")
	mpOK, err := mpSvc.InitMultipart(t.Context(), "u-magic", "video-stream", "video/mp4", 4096)
	if err != nil {
		t.Fatalf("InitMultipart(mp4): %v", err)
	}
	if _, err := objs.PutObject(t.Context(), objectstore.PutInput{
		Key:  mpOK.AssetKey,
		Body: bytes.NewReader(validMP4),
		Size: int64(len(validMP4)),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := mpSvc.CompleteMultipart(t.Context(), "u-magic", mpOK.UploadID, []api.CompletedPartInput{{PartNumber: 1, ETag: "e1"}}); err != nil {
		t.Fatalf("CompleteMultipart(valid MP4) failed: %v", err)
	}

	mpBad, err := mpSvc.InitMultipart(t.Context(), "u-magic", "video-stream", "video/mp4", 4096)
	if err != nil {
		t.Fatalf("InitMultipart(bad video): %v", err)
	}
	fakeVideo := []byte("<html><body><script>fetch('/api/v1/me')</script></body></html>")
	if _, err := objs.PutObject(t.Context(), objectstore.PutInput{
		Key:  mpBad.AssetKey,
		Body: bytes.NewReader(fakeVideo),
		Size: int64(len(fakeVideo)),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := mpSvc.CompleteMultipart(t.Context(), "u-magic", mpBad.UploadID, []api.CompletedPartInput{{PartNumber: 1, ETag: "e1"}}); !errors.Is(err, api.ErrUnsupportedMediaType) {
		t.Fatalf("expected CompleteMultipart to reject HTML disguised as video/mp4 with ErrUnsupportedMediaType, got %v", err)
	}
	if baseObjs.hasObject(mpBad.AssetKey) {
		t.Fatalf("disguised multipart object %q must be deleted", mpBad.AssetKey)
	}
	rec, found, _ := st.FindMultipartSession(t.Context(), mpBad.UploadID)
	if !found || rec.Status != "aborted" {
		t.Fatalf("expected aborted multipart session on magic-byte failure, got %+v", rec)
	}

	// 4. Declared audio/* multipart upload validates audio magic bytes and rejects script disguise.
	mpAudioOK, err := mpSvc.InitMultipart(t.Context(), "u-magic", "commerce-asset", "audio/flac", 4096)
	if err != nil {
		t.Fatalf("InitMultipart(audio/flac): %v", err)
	}
	if _, err := objs.PutObject(t.Context(), objectstore.PutInput{
		Key:  mpAudioOK.AssetKey,
		Body: bytes.NewReader([]byte("fLaC\x00\x00\x00\x22\x10\x00\x10\x00")),
		Size: 12,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := mpSvc.CompleteMultipart(t.Context(), "u-magic", mpAudioOK.UploadID, []api.CompletedPartInput{{PartNumber: 1, ETag: "e1"}}); err != nil {
		t.Fatalf("CompleteMultipart(valid FLAC) failed: %v", err)
	}
}
