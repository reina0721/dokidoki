package webpolicy

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/access"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/cors"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/recover"
)

type Settings = cors.Settings

func Load(ctx context.Context, s config.Section) (Settings, error) { return cors.Load(ctx, s) }
func Register(cfg Settings, out transport.Layers, log *slog.Logger) error {
	for _, l := range []transport.Layer{
		{ID: "access-log", Order: 10, Wrap: access.AccessLog(log)},
		{ID: "recovery", Order: 20, Wrap: recover.Recover(log)},
		{ID: "cors", Order: 30, Wrap: cors.CORS(cfg)},
		{ID: "head", Order: 40, Wrap: middleware.GetHead},
		{ID: "request-timeout", Order: 50, Wrap: middleware.Timeout(20 * time.Second)},
	} {
		if err := out.AddLayer(l); err != nil {
			return err
		}
	}
	return nil
}
