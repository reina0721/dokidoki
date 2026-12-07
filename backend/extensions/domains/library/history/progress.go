package history

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/progress"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type ProgressInputs struct {
	Database docconn.Connection
	Observer telemetry.Observer
	Units    spi.UnitSink
}

func BindProgress(in ProgressInputs) (result api.ProgressStore, err error) {
	repo := store.NewProgressRepo(in.Database)
	buf := progress.New(repo, in.Observer)
	if err := in.Units.Add(buf.Unit("domains.history.progress")); err != nil {
		return nil, err
	}
	return buf, nil
}
