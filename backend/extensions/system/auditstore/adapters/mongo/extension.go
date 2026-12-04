package mongo

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/system/auditstore/internal/store/mongo"
)

type Settings = mongostore.Settings
type Database = mongostore.Database
type Inputs struct {
	Settings Settings
	Database Database
	Clock    clock.Source
}

func Load(ctx context.Context, s config.Section) (Settings, error) { return mongostore.Parse(ctx, s) }
func Bind(in Inputs) (destination audit.Destination, err error) {
	return &mongostore.Destination{Config: in.Settings, DB: in.Database, Clock: in.Clock}, nil
}
