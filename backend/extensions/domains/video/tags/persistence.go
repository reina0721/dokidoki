package tags

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type SearchSettings struct{ Timeout time.Duration }

func LoadSearch(ctx context.Context, section config.Section) (SearchSettings, error) {
	if err := ctx.Err(); err != nil {
		return SearchSettings{}, err
	}
	const key = "TAG_SEARCH_QUERY_TIMEOUT"
	raw, _ := section.Lookup(key)
	if raw == "" {
		return SearchSettings{}, nil
	}
	limit, err := time.ParseDuration(raw)
	if err != nil || limit <= 0 {
		return SearchSettings{}, &config.FieldError{Field: key}
	}
	return SearchSettings{Timeout: limit}, nil
}

type RepositoryInputs struct {
	Settings     SearchSettings
	Connection   dbconn.Connection
	Transactions transaction.Transactor
	Observer     telemetry.Observer
	Clock        clock.Source
}

func BindRepository(in RepositoryInputs) (result Repository, err error) {
	return persistence.Store{Clock: in.Clock, DB: in.Connection, Tx: in.Transactions, Observer: in.Observer, SearchTimeout: in.Settings.Timeout}, nil
}
func BindSnapshots() (result api.Snapshots, err error) { return persistence.Snapshots{}, nil }
