package feedgroups

import (
	"context"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
	storage "github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/store"
)

type AccountDirectory = store.AccountDirectory
type AssetReferences = store.AssetReferences
type BlockRelations = store.BlockRelations

type RepositorySettings struct {
	MaxMembers int
}

func LoadRepositorySettings(_ context.Context, s config.Section) (RepositorySettings, error) {
	cfg := RepositorySettings{MaxMembers: store.DefaultMaxGroupMembers}
	if raw, _ := s.Lookup("FEEDGROUPS_MAX_MEMBERS"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 10000 {
			return RepositorySettings{}, &config.FieldError{Field: "FEEDGROUPS_MAX_MEMBERS"}
		}
		cfg.MaxMembers = n
	}
	return cfg, nil
}

type AuthorsOutputs struct {
	Authors    api.Authors
	Membership api.MembershipChecker
}

func BindAuthors(ds datastore.Store) (out AuthorsOutputs, err error) {
	fg := &store.FeedGroups{Store: ds}
	return AuthorsOutputs{Authors: fg, Membership: fg}, nil
}

type StoreInputs struct {
	Settings   RepositorySettings
	Store      datastore.Store
	Accounts   AccountDirectory
	References AssetReferences
	Blocking   BlockRelations
}

func BindRepository(in StoreInputs) (result api.Repository, err error) {
	return &store.FeedGroups{
		Store:      in.Store,
		Accounts:   in.Accounts,
		References: in.References,
		Blocking:   in.Blocking,
		MaxMembers: in.Settings.MaxMembers,
	}, nil
}

type SetupInputs struct{ Schemas datastore.SchemaSink }

func RegisterSetup(in SetupInputs) error {
	return in.Schemas.AddSchema(store.Schema())
}

type InspectionInputs struct {
	Store datastore.Store
	Out   port.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(storage.Inspection(in.Store))
}
