package telemetry

import (
	"context"
	"log/slog"
	"os"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/telemetry/internal/logging"
)

func Load(ctx context.Context, section configport.Section) (slog.Level, error) {
	return logging.Level(ctx, section)
}
func Register(level slog.Level) (*slog.Logger, error) {
	return logging.New(os.Stdout, level).Logger(), nil
}

func Bind(units spi.UnitSink, level slog.Level) (*slog.Logger, error) {
	logger, _, err := BindManaged(units, level)
	return logger, err
}
