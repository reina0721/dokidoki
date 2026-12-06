package processor

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/mediaproc/internal/ffmpeg"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/mediaproc/internal/imgproc"
)

// Service implements contracts/infra/mediaproc.Processor using local ffmpeg/ffprobe and Go image libraries.
type Service struct {
	video *ffmpeg.Engine
	image *imgproc.Engine
	gate  dependency.Gate
}

// New constructs a Service without executing any I/O or starting goroutines during registration.
func New(s Settings) *Service {
	return NewWithGate(s, nil)
}

// NewWithGate constructs a Service with an optional dependency gate for bounded subprocess calls.
func NewWithGate(s Settings, gate dependency.Gate) *Service {
	vid := ffmpeg.New(s.FFmpegBin, s.FFprobeBin, s.Threads)
	img := imgproc.New(s.MaxPixels, vid.EncodeStillImage)
	return &Service{
		video: vid,
		image: img,
		gate:  gate,
	}
}

func (s *Service) runGated(ctx context.Context, fn func(context.Context) error) error {
	callCtx, finish, err := dependency.Begin(ctx, s.gate)
	if err != nil {
		return err
	}
	runErr := fn(callCtx)
	finish(runErr != nil)
	return runErr
}

func (s *Service) Probe(ctx context.Context, inputPath string) (mediaprocport.MediaInfo, error) {
	var out mediaprocport.MediaInfo
	err := s.runGated(ctx, func(c context.Context) error {
		var pErr error
		out, pErr = s.video.Probe(c, inputPath)
		return pErr
	})
	return out, err
}

func (s *Service) TranscodeAdaptive(ctx context.Context, req mediaprocport.TranscodeRequest, progress mediaprocport.ProgressFunc) (mediaprocport.TranscodeResult, error) {
	return s.video.TranscodeAdaptive(ctx, req, progress)
}

func (s *Service) ExtractCandidateCovers(ctx context.Context, inputPath, outputDir string, count int) ([]string, error) {
	var out []string
	err := s.runGated(ctx, func(c context.Context) error {
		var eErr error
		out, eErr = s.video.ExtractCandidateCovers(c, inputPath, outputDir, count)
		return eErr
	})
	return out, err
}

func (s *Service) GenerateSprites(ctx context.Context, req mediaprocport.SpriteRequest) (mediaprocport.SpriteResult, error) {
	var out mediaprocport.SpriteResult
	err := s.runGated(ctx, func(c context.Context) error {
		var gErr error
		out, gErr = s.video.GenerateSprites(c, req)
		return gErr
	})
	return out, err
}

func (s *Service) ProcessImage(ctx context.Context, req mediaprocport.ImageRequest) (mediaprocport.ImageResult, error) {
	var out mediaprocport.ImageResult
	err := s.runGated(ctx, func(c context.Context) error {
		var iErr error
		out, iErr = s.image.ProcessImage(c, req)
		return iErr
	})
	return out, err
}
