package worker_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/asr"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/internal/worker"
)

type stubStore struct {
	api.Store
	created []api.Subtitle
}

func (s *stubStore) CreateSubtitle(_ context.Context, sub api.Subtitle) error {
	s.created = append(s.created, sub)
	return nil
}

type stubObjects struct {
	objects map[string][]byte
}

func (s *stubObjects) DriverName() string { return "mem" }
func (s *stubObjects) PutObject(_ context.Context, in objectstore.PutInput) (objectstore.ObjectInfo, error) {
	b, err := io.ReadAll(in.Body)
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	s.objects[in.Key] = b
	return objectstore.ObjectInfo{Key: in.Key, Size: int64(len(b))}, nil
}
func (s *stubObjects) GetObject(_ context.Context, in objectstore.GetInput) (objectstore.GetOutput, error) {
	b, ok := s.objects[in.Key]
	if !ok {
		return objectstore.GetOutput{}, objectstore.ErrNotFound
	}
	return objectstore.GetOutput{
		Body:          io.NopCloser(bytes.NewReader(b)),
		Info:          objectstore.ObjectInfo{Key: in.Key, Size: int64(len(b))},
		ContentLength: int64(len(b)),
	}, nil
}
func (s *stubObjects) HeadObject(_ context.Context, key string) (objectstore.ObjectInfo, error) {
	b, ok := s.objects[key]
	if !ok {
		return objectstore.ObjectInfo{}, objectstore.ErrNotFound
	}
	return objectstore.ObjectInfo{Key: key, Size: int64(len(b))}, nil
}
func (s *stubObjects) DeleteObject(context.Context, string) error { return nil }
func (s *stubObjects) ListPrefix(context.Context, string, int, string) (objectstore.ListOutput, error) {
	return objectstore.ListOutput{}, nil
}
func (s *stubObjects) PresignPut(context.Context, objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, nil
}
func (s *stubObjects) PresignGet(_ context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{URL: "https://cdn.test/" + in.Key, Method: http.MethodGet}, nil
}
func (s *stubObjects) InitMultipart(context.Context, string, string) (objectstore.MultipartInit, error) {
	return objectstore.MultipartInit{}, nil
}
func (s *stubObjects) PresignUploadPart(context.Context, string, string, int32, time.Duration) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, nil
}
func (s *stubObjects) CompleteMultipart(context.Context, string, string, []objectstore.CompletedPart) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, nil
}
func (s *stubObjects) AbortMultipart(context.Context, string, string) error { return nil }

type stubManifests struct {
	summary worker.PlaybackManifestSummary
}

func (m stubManifests) GetManifestSummary(context.Context, string, string) (worker.PlaybackManifestSummary, bool, error) {
	return m.summary, m.summary.VideoUUID != "", nil
}

type inspectingASR struct {
	calledPath  string
	readContent []byte
}

func (a *inspectingASR) Transcribe(_ context.Context, req asr.Request) (asr.Result, error) {
	a.calledPath = req.AudioPath
	raw, err := os.ReadFile(req.AudioPath)
	if err != nil {
		return asr.Result{}, err
	}
	a.readContent = raw
	return asr.Result{
		Language: "en",
		WebVTT:   "WEBVTT\n\n00:00:00.000 --> 00:00:02.000\nHello world\n",
	}, nil
}

func TestASRWorkerNeverSendsM3U8PlaylistAndEnforcesMaxSize(t *testing.T) {
	vidUUID := "0194c100-0000-7000-8000-000000000099"

	t.Run("skips .m3u8 playlist in favor of SourceObjectKey and cleans temp file", func(t *testing.T) {
		st := &stubStore{}
		objs := &stubObjects{objects: map[string][]byte{
			"renditions/" + vidUUID + "/1/v1/audio_only.m3u8": []byte("#EXTM3U\n#EXT-X-VERSION:7\n"),
			"renditions/" + vidUUID + "/1/v1/master.m3u8":     []byte("#EXTM3U\n#EXT-X-VERSION:7\n"),
			"uploads/raw/video.mp4":                           []byte("BINARY-MP4-MEDIA-STREAM"),
		}}
		transcriber := &inspectingASR{}
		spec := worker.Handler(st, objs, transcriber, stubManifests{summary: worker.PlaybackManifestSummary{
			VideoUUID:    vidUUID,
			PartID:       "1",
			Status:       "ready",
			AudioOnlyKey: "renditions/" + vidUUID + "/1/v1/audio_only.m3u8",
			HLSMasterKey: "renditions/" + vidUUID + "/1/v1/master.m3u8",
		}}, nil, nil)

		payload, _ := json.Marshal(worker.ASRPayload{
			VideoUUID:       vidUUID,
			PartID:          "1",
			SourceObjectKey: "uploads/raw/video.mp4",
			LanguageHint:    "en",
		})
		if err := spec.Handle(t.Context(), jobs.JobContext{Payload: payload}); err != nil {
			t.Fatalf("ASR worker failed: %v", err)
		}
		if strings.HasSuffix(strings.ToLower(transcriber.calledPath), ".m3u8") {
			t.Fatalf("ASR received .m3u8 playlist path %q", transcriber.calledPath)
		}
		if string(transcriber.readContent) != "BINARY-MP4-MEDIA-STREAM" {
			t.Fatalf("ASR received unexpected bytes %q", string(transcriber.readContent))
		}
		if _, statErr := os.Stat(transcriber.calledPath); !os.IsNotExist(statErr) {
			t.Fatalf("expected temp ASR media file %q to be cleaned up, statErr=%v", transcriber.calledPath, statErr)
		}
	})

	t.Run("rejects bare .m3u8 text playlist when no binary audio or source object exists", func(t *testing.T) {
		st := &stubStore{}
		objs := &stubObjects{objects: map[string][]byte{
			"renditions/" + vidUUID + "/1/v1/audio_only.m3u8": []byte("#EXTM3U\n#EXT-X-VERSION:7\n"),
		}}
		transcriber := &inspectingASR{}
		spec := worker.Handler(st, objs, transcriber, stubManifests{summary: worker.PlaybackManifestSummary{
			VideoUUID:    vidUUID,
			PartID:       "1",
			Status:       "ready",
			AudioOnlyKey: "renditions/" + vidUUID + "/1/v1/audio_only.m3u8",
		}}, nil, nil)

		payload, _ := json.Marshal(worker.ASRPayload{VideoUUID: vidUUID, PartID: "1"})
		if err := spec.Handle(t.Context(), jobs.JobContext{Payload: payload}); err == nil {
			t.Fatal("expected error when only a segmentless .m3u8 text playlist exists")
		}
		if transcriber.calledPath != "" {
			t.Fatalf("transcriber must NOT be invoked with .m3u8 text file, got %q", transcriber.calledPath)
		}
	})

	t.Run("reassembles CMAF fMP4 audio segments into .m4a when SourceObjectKey is absent", func(t *testing.T) {
		st := &stubStore{}
		prefix := "renditions/" + vidUUID + "/1/v1/"
		objs := &stubObjects{objects: map[string][]byte{
			prefix + "audio_only.m3u8":       []byte("#EXTM3U\n#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"audio\",NAME=\"ENG\",URI=\"audio_0/playlist.m3u8\"\n"),
			prefix + "audio_0/playlist.m3u8": []byte("#EXTM3U\n#EXT-X-MAP:URI=\"init.mp4\"\n#EXTINF:4.0,\nseg_000.m4s\n#EXTINF:4.0,\nseg_001.m4s\n"),
			prefix + "audio_0/init.mp4":      []byte("INIT|"),
			prefix + "audio_0/seg_000.m4s":   []byte("SEG0|"),
			prefix + "audio_0/seg_001.m4s":   []byte("SEG1"),
		}}
		transcriber := &inspectingASR{}
		spec := worker.Handler(st, objs, transcriber, stubManifests{summary: worker.PlaybackManifestSummary{
			VideoUUID:    vidUUID,
			PartID:       "1",
			Status:       "ready",
			AudioOnlyKey: prefix + "audio_only.m3u8",
		}}, nil, nil)

		payload, _ := json.Marshal(worker.ASRPayload{VideoUUID: vidUUID, PartID: "1"})
		if err := spec.Handle(t.Context(), jobs.JobContext{Payload: payload}); err != nil {
			t.Fatalf("reassembled CMAF audio ASR failed: %v", err)
		}
		if !strings.HasSuffix(transcriber.calledPath, ".m4a") || string(transcriber.readContent) != "INIT|SEG0|SEG1" {
			t.Fatalf("unexpected reassembled audio: path=%q body=%q", transcriber.calledPath, string(transcriber.readContent))
		}
	})

	t.Run("enforces max source size ceiling during streaming download", func(t *testing.T) {
		st := &stubStore{}
		objs := &stubObjects{objects: map[string][]byte{
			"uploads/huge.mp4": bytes.Repeat([]byte("A"), 2048),
		}}
		transcriber := &inspectingASR{}
		spec := worker.HandlerWithMaxBytes(st, objs, transcriber, nil, nil, nil, 1024)

		payload, _ := json.Marshal(worker.ASRPayload{
			VideoUUID:       vidUUID,
			PartID:          "1",
			SourceObjectKey: "uploads/huge.mp4",
		})
		if err := spec.Handle(t.Context(), jobs.JobContext{Payload: payload}); err == nil {
			t.Fatal("expected error when source object exceeds maxSourceBytes")
		}
		if transcriber.calledPath != "" {
			t.Fatalf("transcriber must not run on oversized media, got %q", transcriber.calledPath)
		}
	})
}
