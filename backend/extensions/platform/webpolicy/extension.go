package webpolicy

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/api"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/access"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/cors"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/recover"
)

type Settings = cors.Settings

func Load(ctx context.Context, s config.Section) (Settings, error) { return cors.Load(ctx, s) }
func Register(cfg Settings, out transport.Layers, log *slog.Logger) error {
	return Bind(cfg, out, log, nil)
}

func Bind(cfg Settings, out transport.Layers, log *slog.Logger, observer telemetry.Observer) error {
	return BindPolicy(cfg, out, log, observer, nil)
}

func BindPolicy(cfg Settings, out transport.Layers, log *slog.Logger, observer telemetry.Observer, responses api.ResponseObservation) error {
	return BindAdmission(cfg, out, log, observer, responses, nil)
}

func BindAdmission(cfg Settings, out transport.Layers, log *slog.Logger, observer telemetry.Observer, responses api.ResponseObservation, source api.RequestSource) error {
	timeout := middleware.Timeout(20 * time.Second)
	wrap := timeout
	if source != nil {
		wrap = func(next http.Handler) http.Handler {
			return timeout(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				next.ServeHTTP(w, r.WithContext(source.Context(r)))
			}))
		}
	}
	for _, l := range []transport.Layer{
		{ID: "access-log", Order: 10, Wrap: access.Observe(log, observer, responses)},
		{ID: "recovery", Order: 20, Wrap: recover.Recover(log)},
		{ID: "cors", Order: 30, Wrap: cors.CORS(cfg)},
		{ID: "head", Order: 40, Wrap: middleware.GetHead},
		{ID: "request-timeout", Order: 50, Wrap: wrap},
	} {
		if err := out.AddLayer(l); err != nil {
			return err
		}
	}
	return nil
}
