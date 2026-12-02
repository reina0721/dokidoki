package http

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

func Ephemeral(ctx context.Context, section config.Section) (Settings, error) {
	settings, err := Load(ctx, section)
	if err == nil {
		settings.Address = "127.0.0.1:0"
	}
	return settings, err
}
