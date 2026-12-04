package sqlite

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publicdetail"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/sqlite/video"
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
	TagPayload   TagPayload
	Units        spi.UnitSink
	Settings     DetailSettings
	Observer     telemetry.Observer
	Database     Database
	Rules        store.Rules
	Profiles     VideoProfiles
	Incoming     IncomingBlocks
	Boundary     transaction.Boundary
	Transactions transaction.Transactor
}

func RegisterRead(in ReadInputs) (result api.Views, err error) {
	if in.Profiles == nil || in.Incoming == nil || in.TagPayload == nil {
		return nil, errors.New("missing video read projections")
	}
	detail, err := store.Export(in.Profiles.VideoDetailSourceV1())
	if err != nil {
		return nil, err
	}
	authors, err := store.Export(in.Profiles.VideoAuthorSourceV1())
	if err != nil {
		return nil, err
	}
	incoming, err := store.Export(in.Incoming.IncomingBlockSourceV1())
	if err != nil {
		return nil, err
	}
	tag, err := store.Export(in.TagPayload.VideoTagPayloadSourceV1())
	if err != nil {
		return nil, err
	}
	r := store.Reader{DB: in.Database, Tx: in.Transactions, Boundary: in.Boundary, Rules: in.Rules, DetailSource: detail, AuthorSource: authors, TagSource: tag, IncomingSource: incoming}
	return publicdetail.Bind("domains.videos.adapter.sqlite.read", r, r, in.Settings, in.Observer, in.Units)
}
