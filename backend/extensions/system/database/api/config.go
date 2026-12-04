package api

import (
	"context"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/system/database/internal/pool"
)

type Config pool.Config

func Parse(ctx context.Context, section configport.Section) (Config, error) {
	cfg, err := pool.Parse(ctx, section)
	return Config(cfg), err
}
