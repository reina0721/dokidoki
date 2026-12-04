package mongo

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publicdetail"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/mongo/video"
)

type DetailSettings = publicdetail.Settings

func LoadDetail(ctx context.Context, cfg config.Section) (DetailSettings, error) {
	return publicdetail.Load(ctx, cfg)
}

type VideoProfiles interface {
	VideoDetailSourceV1() string
	VideoAuthorSourceV1() string
}
type IncomingBlocks interface{ IncomingBlockSourceV1() string }
type TagPayload interface{ VideoTagPayloadSourceV1() string }
type ReadInputs struct {
	TagPayload TagPayload
	Profiles   VideoProfiles
	Incoming   IncomingBlocks
	Boundary   transaction.Boundary
	Units      spi.UnitSink
	Settings   DetailSettings
	Observer   telemetry.Observer
	Database   Database
	Documents  Documents
	Rules      persistence.ContentRules
}

func RegisterRead(in ReadInputs) (result api.Views, err error) {
	if in.Profiles == nil || in.Incoming == nil || in.TagPayload == nil {
		return nil, errors.New("missing video read projections")
	}
	strict := persistence.Reader{DB: in.Database, Docs: in.Documents, Profiles: persistence.ProfileJoins{Detail: in.Profiles.VideoDetailSourceV1(), Author: in.Profiles.VideoAuthorSourceV1(), Tag: in.TagPayload.VideoTagPayloadSourceV1()}, Blocking: persistence.HomePolicy{Rules: in.Rules, Incoming: in.Incoming.IncomingBlockSourceV1()}}
	return publicdetail.Bind("domains.videos.adapter.mongo.read", strict, persistence.PublicDetails{Reader: strict, Boundary: in.Boundary}, in.Settings, in.Observer, in.Units)
}
