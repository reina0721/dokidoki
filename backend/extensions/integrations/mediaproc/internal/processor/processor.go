package processor

import (
	"context"
	"sync/atomic"

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/mediaproc/internal/ffmpeg"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/mediaproc/internal/imgproc"
)

type engineSet struct {
	settings Settings
	video    *ffmpeg.Engine
	image    *imgproc.Engine
}

func buildEngines(s Settings) *engineSet {
	s = normalizeSettings(s)
	vid := ffmpeg.New(s.FFmpegBin, s.FFprobeBin, s.Threads)
	img := imgproc.New(s.MaxPixels, vid.EncodeStillImage)
	return &engineSet{
		settings: s,
		video:    vid,
		image:    img,
	}
}

// Service implements contracts/infra/mediaproc.Processor using local ffmpeg/ffprobe and Go image libraries.
type Service struct {
	base     Settings
	gate     dependency.Gate
	reader   runtimecfg.Reader
	snap     runtimecfg.Snapshot[Settings]
	liveSnap bool
	engines  atomic.Pointer[engineSet]
}

// New constructs a Service without executing any I/O or starting goroutines during registration.
func New(s Settings) *Service {
	return NewWithGate(s, nil)
}

// NewWithGate constructs a Service with an optional dependency gate for bounded subprocess calls.
func NewWithGate(s Settings, gate dependency.Gate) *Service {
	svc := &Service{
		base: normalizeSettings(s),
		gate: gate,
	}
	svc.engines.Store(buildEngines(svc.base))
	return svc
}

// WithRuntimeCfg binds optional dynamic Console configuration for live hot-reload.
func (s *Service) WithRuntimeCfg(reader runtimecfg.Reader) *Service {
	s.reader = reader
	if reader == nil {
		return s
	}
	_, s.liveSnap = reader.(runtimecfg.SnapshotProvider)
	s.snap = runtimecfg.NewSnapshot(reader, Namespace, s.base)
	if s.liveSnap {
		s.engines.Store(buildEngines(s.snap.Get()))
		s.snap.Watch(func(_, next Settings) {
			s.engines.Store(buildEngines(next))
		})
	}
	return s
}

func (s *Service) activeEngines(ctx context.Context) *engineSet {
	if s.reader != nil && !s.liveSnap {
		if loaded, _, err := runtimecfg.Load(ctx, s.reader, Namespace, s.base); err == nil {
			norm := normalizeSettings(loaded)
			cur := s.engines.Load()
			if cur != nil && cur.settings == norm {
				return cur
			}
			next := buildEngines(norm)
			s.engines.Store(next)
			return next
		}
	}
	return s.engines.Load()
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
	eng := s.activeEngines(ctx)
	var out mediaprocport.MediaInfo
	err := s.runGated(ctx, func(c context.Context) error {
		var pErr error
		out, pErr = eng.video.Probe(c, inputPath)
		return pErr
	})
	return out, err
}

func (s *Service) TranscodeAdaptive(ctx context.Context, req mediaprocport.TranscodeRequest, progress mediaprocport.ProgressFunc) (mediaprocport.TranscodeResult, error) {
	eng := s.activeEngines(ctx)
	var out mediaprocport.TranscodeResult
	err := s.runGated(ctx, func(c context.Context) error {
		var tErr error
		out, tErr = eng.video.TranscodeAdaptive(c, req, progress)
		return tErr
	})
	return out, err
}

func (s *Service) ExtractCandidateCovers(ctx context.Context, inputPath, outputDir string, count int) ([]string, error) {
	eng := s.activeEngines(ctx)
	var out []string
	err := s.runGated(ctx, func(c context.Context) error {
		var eErr error
		out, eErr = eng.video.ExtractCandidateCovers(c, inputPath, outputDir, count)
		return eErr
	})
	return out, err
}

func (s *Service) GenerateSprites(ctx context.Context, req mediaprocport.SpriteRequest) (mediaprocport.SpriteResult, error) {
	eng := s.activeEngines(ctx)
	var out mediaprocport.SpriteResult
	err := s.runGated(ctx, func(c context.Context) error {
		var gErr error
		out, gErr = eng.video.GenerateSprites(c, req)
		return gErr
	})
	return out, err
}

func (s *Service) ProcessImage(ctx context.Context, req mediaprocport.ImageRequest) (mediaprocport.ImageResult, error) {
	eng := s.activeEngines(ctx)
	var out mediaprocport.ImageResult
	err := s.runGated(ctx, func(c context.Context) error {
		var iErr error
		out, iErr = eng.image.ProcessImage(c, req)
		return iErr
	})
	return out, err
}
