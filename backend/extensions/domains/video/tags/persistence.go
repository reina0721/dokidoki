package tags

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/store"
)

type SearchSettings = store.Settings

func LoadSearch(ctx context.Context, section config.Section) (SearchSettings, error) {
	if err := ctx.Err(); err != nil {
		return SearchSettings{}, err
	}
	raw, ok := section.Lookup("TAG_SEARCH_QUERY_TIMEOUT")
	if !ok || raw == "" {
		return SearchSettings{QueryTimeout: 5 * time.Second}, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return SearchSettings{}, &config.FieldError{Field: "TAG_SEARCH_QUERY_TIMEOUT"}
	}
	return SearchSettings{QueryTimeout: d}, nil
}

type StoreInputs struct {
	Store    datastore.Store
	Observer telemetry.Observer
	Clock    clock.Source
	Settings SearchSettings
}

type StoreOutputs struct {
	Repository api.Repository
	Cards      api.Cards
	Resolve    api.TagResolver
}

func BindRepository(in StoreInputs) (out StoreOutputs, err error) {
	s := &store.Tags{
		Store:    in.Store,
		Observer: in.Observer,
		Clock:    in.Clock,
		Settings: in.Settings,
	}
	return StoreOutputs{
		Repository: s,
		Cards:      s,
		Resolve:    s,
	}, nil
}
