package logging

import (
	"context"
	"log/slog"
	"os"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

func Level(ctx context.Context, section configport.Section) (slog.Level, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	value, _ := section.Lookup("LOG_LEVEL")
	switch value {
	case "", "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	case "debug":
		return slog.LevelDebug, nil
	default:
		return 0, &configport.FieldError{Field: "LOG_LEVEL"}
	}
}

func New(level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
}
