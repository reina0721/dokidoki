package relationships

import (
	"context"
	"errors"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
	storage "github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/store"
)

type AccountDirectory = store.AccountDirectory
type ProfileCards = store.ProfileCards
type Privacy = store.Privacy
type BlockRelations = store.BlockRelations
type ContentPolicy = store.ContentPolicy

type StoreSettings struct {
	MaxFollowing int
}

func LoadStoreSettings(_ context.Context, s config.Section) (StoreSettings, error) {
	cfg := StoreSettings{MaxFollowing: store.DefaultMaxFollowing}
	if raw, _ := s.Lookup("RELATIONSHIPS_MAX_FOLLOWING"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100000 {
			return StoreSettings{}, &config.FieldError{Field: "RELATIONSHIPS_MAX_FOLLOWING"}
		}
		cfg.MaxFollowing = n
	}
	return cfg, nil
}

type ReadOutputs struct {
	Following        api.Following
	FeedAuthors      api.FeedAuthors
	Mutual           api.MutualChecker
	SpecialFollowers api.SpecialFollowers
	Aliases          api.AliasReader
}

func BindRead(ds datastore.Store) (result ReadOutputs, err error) {
	s := &store.Store{Store: ds}
	return ReadOutputs{
		Following:        s,
		FeedAuthors:      s,
		Mutual:           s,
		SpecialFollowers: s,
		Aliases:          s,
	}, nil
}

func BindUnfollow(ds datastore.Store) (result api.MutualUnfollower, err error) {
	return &store.Store{Store: ds}, nil
}

type StoreInputs struct {
	Settings      StoreSettings
	Store         datastore.Store
	Accounts      AccountDirectory
	Profiles      ProfileCards
	Privacy       Privacy
	Blocking      BlockRelations
	ContentPolicy ContentPolicy
	RuntimeCfg    runtimecfg.Reader
	HotCache      hotcache.Factory
	Clock         clock.Source
}

type StoreOutputs struct {
	Store       api.Store
	BatchFollow api.BatchFollower
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	peerCache, err := store.NewPeerRecCache(in.HotCache)
	if err != nil {
		return StoreOutputs{}, err
	}
	st := &store.Store{
		Store:         in.Store,
		Accounts:      in.Accounts,
		Profiles:      in.Profiles,
		Privacy:       in.Privacy,
		Blocking:      in.Blocking,
		ContentPolicy: in.ContentPolicy,
		RuntimeCfg:    in.RuntimeCfg,
		PeerRecCache:  peerCache,
		Clock:         in.Clock,
		MaxFollowing:  in.Settings.MaxFollowing,
	}
	return StoreOutputs{Store: st, BatchFollow: st}, nil
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.relationships.schema requires schemas sink")
	}
	return in.Schemas.AddSchema(store.SchemaSpec())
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

type RepairSink interface{ AddRepair(port.Repair) error }

type RepairInputs struct {
	Store datastore.Store
	Out   RepairSink
}

func RegisterRepair(in RepairInputs) error {
	r, err := storage.Repair(in.Store)
	if err != nil {
		return err
	}
	return in.Out.AddRepair(r)
}

type ExportInputs struct {
	Store datastore.Store
	Out   content.ExportSink
}

func RegisterDataExport(in ExportInputs) error {
	st := &store.Store{Store: in.Store}
	return in.Out.AddExportSource(content.ExportSource{
		ID:       "relationships",
		Filename: "relationships-following.json",
		Export:   st.ExportFollowing,
	})
}
