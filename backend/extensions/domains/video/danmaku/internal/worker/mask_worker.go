// Package worker executes asynchronous danmaku anti-occlusion mask generation jobs.
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/masksvg"
)

const maskJobLease = 5 * time.Minute

type maskJobPayload struct {
	VideoUUID          string `json:"videoUuid"`
	PartID             int    `json:"partId"`
	DurationMs         int64  `json:"durationMs"`
	Mode               string `json:"mode"`
	UseBaseline        bool   `json:"useBaseline,omitempty"`
	Template           bool   `json:"template,omitempty"`
	RequestedByAccount string `json:"requestedByAccount"`
}

// MaskHandler builds the jobs.HandlerSpec contributed to jobs.handlers@1 for "danmaku.generate-mask".
func MaskHandler(st api.Store, clk clock.Source) jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    api.JobKindGenerateMask,
		Queue: jobs.QueueGeneral,
		Kind:  api.JobKindGenerateMask,
		Lease: maskJobLease,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			return runGenerateMask(ctx, st, clk, job)
		},
	}
}

func runGenerateMask(ctx context.Context, st api.Store, clk clock.Source, job jobs.JobContext) error {
	if st == nil {
		return errors.New("danmaku store unavailable")
	}
	var payload maskJobPayload
	if err := json.Unmarshal(job.Payload, &payload); err != nil {
		return fmt.Errorf("decode mask generation payload: %w", err)
	}
	payload.VideoUUID = strings.TrimSpace(payload.VideoUUID)
	if payload.VideoUUID == "" {
		return errors.New("mask generation payload missing video identifier")
	}
	partID := api.NormalizePartID(payload.PartID)
	mode, ok := masksvg.ValidMode(payload.Mode)
	if !ok {
		return fmt.Errorf("unsupported mask generation mode %q", payload.Mode)
	}

	heartbeat := func(pct int, stage string) {
		if job.Heartbeat != nil {
			// Progress heartbeats are advisory; worker lease renewal is handled independently.
			_ = job.Heartbeat(ctx, pct, stage)
		}
	}

	// Honest boundary: without a real frame-by-frame video segmentation engine wired,
	// do NOT silently overwrite or populate the video with fake static center-screen rectangles/ellipses
	// unless the caller explicitly opted into a static geometric baseline/template mask.
	if !payload.UseBaseline && !payload.Template {
		heartbeat(100, "skipped_no_segmentation_source")
		return nil
	}

	heartbeat(10, "generating_keyframes")
	segments, err := masksvg.GenerateBaseline(payload.DurationMs, mode)
	if err != nil {
		return fmt.Errorf("generate baseline mask segments: %w", err)
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	heartbeat(60, "persisting_segments")
	actor := strings.TrimSpace(payload.RequestedByAccount)
	if actor == "" {
		actor = "system:mask-template-worker"
	}
	if _, err := st.UpsertMaskSegments(ctx, api.UpsertMasksInput{
		VideoRef:       payload.VideoUUID,
		PartID:         partID,
		ActorAccountID: actor,
		IsAdmin:        true,
		Format:         api.MaskFormatSVG,
		ReplaceAll:     true,
		Segments:       segments,
		Now:            clock.Now(clk).UnixMilli(),
	}); err != nil {
		return fmt.Errorf("persist generated mask segments: %w", err)
	}

	heartbeat(100, "completed")
	return nil
}
