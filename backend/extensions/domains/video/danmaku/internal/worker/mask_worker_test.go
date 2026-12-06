package worker

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
)

type stubStore struct {
	api.Store
	lastUpsert api.UpsertMasksInput
	called     int
}

func (s *stubStore) UpsertMaskSegments(_ context.Context, in api.UpsertMasksInput) (api.MaskBatchMeta, error) {
	s.called++
	s.lastUpsert = in
	return api.MaskBatchMeta{
		VideoUUID:    in.VideoRef,
		PartID:       in.PartID,
		Version:      1,
		SegmentCount: len(in.Segments),
	}, nil
}

func TestMaskWorkerGeneratesAndPersistsBaselineSegments(t *testing.T) {
	st := &stubStore{}
	spec := MaskHandler(st, nil)
	if spec.Kind != api.JobKindGenerateMask || spec.Queue != jobs.QueueGeneral {
		t.Fatalf("unexpected handler spec: %+v", spec)
	}

	var stages []string
	err := spec.Handle(t.Context(), jobs.JobContext{
		JobID:   "job-1",
		Kind:    api.JobKindGenerateMask,
		Payload: []byte(`{"videoUuid":"vid-42","partId":2,"durationMs":30000,"mode":"subtitle_safe","requestedByAccount":"acct-1"}`),
		Heartbeat: func(_ context.Context, _ int, stage string) error {
			stages = append(stages, stage)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("worker failed: %v", err)
	}
	if st.called != 1 {
		t.Fatalf("expected 1 upsert call, got %d", st.called)
	}
	if st.lastUpsert.VideoRef != "vid-42" || st.lastUpsert.PartID != 2 || !st.lastUpsert.ReplaceAll || len(st.lastUpsert.Segments) != 3 {
		t.Fatalf("unexpected upsert input: %+v", st.lastUpsert)
	}
	if len(stages) != 3 || stages[2] != "completed" {
		t.Fatalf("unexpected heartbeat stages: %v", stages)
	}
}

func TestMaskWorkerRejectsIncompletePayload(t *testing.T) {
	st := &stubStore{}
	spec := MaskHandler(st, nil)
	if err := spec.Handle(t.Context(), jobs.JobContext{Payload: []byte(`{"partId":1}`)}); err == nil {
		t.Fatal("expected error for missing videoUuid")
	}
	if st.called != 0 {
		t.Fatal("store should not be called on invalid payload")
	}
}
