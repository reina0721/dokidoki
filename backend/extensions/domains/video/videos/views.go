package videos

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/viewcount"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type ViewRecorder interface {
	Record(videoUUID, viewerKey string) bool
}

type ViewSettings struct {
	DedupWindow time.Duration
}

func LoadViewSettings(_ context.Context, s config.Section) (ViewSettings, error) {
	cfg := ViewSettings{DedupWindow: viewcount.DefaultDedupWindow}
	if raw, _ := s.Lookup("VIDEOS_VIEW_DEDUP_WINDOW"); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d < time.Minute || d > 168*time.Hour {
			return ViewSettings{}, &config.FieldError{Field: "VIDEOS_VIEW_DEDUP_WINDOW"}
		}
		cfg.DedupWindow = d
	}
	return cfg, nil
}

type ViewInputs struct {
	Settings   ViewSettings
	Connection dbconn.Connection
	Clock      clock.Source
	Units      spi.UnitSink
}

func BindViews(in ViewInputs) (result ViewRecorder, err error) {
	buf := viewcount.NewWithFlusher(persistence.ViewFlusher{DB: in.Connection}, in.Clock, viewcount.Settings{
		DedupWindow: in.Settings.DedupWindow,
	})
	if in.Units != nil {
		if err := in.Units.Add(buf.Unit("domains.videos.views")); err != nil {
			return nil, err
		}
	}
	return buf, nil
}
