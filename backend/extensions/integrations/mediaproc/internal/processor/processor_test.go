package processor_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/mediaproc/internal/processor"
)

type spyGate struct {
	begins   int
	finishes int
	failures int
	blockErr error
}

func (g *spyGate) Begin(ctx context.Context) (context.Context, func(bool), error) {
	g.begins++
	if g.blockErr != nil {
		return nil, nil, g.blockErr
	}
	return ctx, func(failed bool) {
		g.finishes++
		if failed {
			g.failures++
		}
	}, nil
}

func TestTranscodeAdaptiveHonorsDependencyGate(t *testing.T) {
	gateBlocked := errors.New("gate circuit open")
	gate := &spyGate{blockErr: gateBlocked}

	svc := processor.NewWithGate(processor.Settings{
		FFmpegBin:  filepath.Join(t.TempDir(), "missing-ffmpeg"),
		FFprobeBin: filepath.Join(t.TempDir(), "missing-ffprobe"),
	}, gate)

	// 1. When gate blocks, TranscodeAdaptive rejects immediately before spawning ffprobe/ffmpeg.
	_, err := svc.TranscodeAdaptive(t.Context(), mediaprocport.TranscodeRequest{
		InputPath: "/tmp/in.mp4",
		OutputDir: t.TempDir(),
	}, nil)
	if !errors.Is(err, gateBlocked) {
		t.Fatalf("expected gate block error %v, got %v", gateBlocked, err)
	}
	if gate.begins != 1 || gate.finishes != 0 {
		t.Fatalf("unexpected gate stats when blocked: %+v", gate)
	}

	// 2. When gate admits, TranscodeAdaptive runs inside the gate and reports failure to finish(true).
	gate.blockErr = nil
	_, err = svc.TranscodeAdaptive(t.Context(), mediaprocport.TranscodeRequest{
		InputPath: "/tmp/in.mp4",
		OutputDir: t.TempDir(),
	}, nil)
	if !errors.Is(err, mediaprocport.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable from missing ffprobe, got %v", err)
	}
	if gate.begins != 2 || gate.finishes != 1 || gate.failures != 1 {
		t.Fatalf("expected gate finish(true) on transcode failure, got %+v", gate)
	}
}
