package relationships

import (
	"context"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
	storage "github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type AccountDirectory = store.AccountDirectory
type ProfileCards = store.ProfileCards
type Privacy = store.Privacy
type BlockRelations = store.BlockRelations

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
	Following   api.Following
	FeedAuthors api.FeedAuthors
	Mutual      api.MutualChecker
}

func BindRead(db dbconn.Connection) (result ReadOutputs, err error) {
	s := &store.Store{DB: db}
	return ReadOutputs{Following: s, FeedAuthors: s, Mutual: s}, nil
}

func BindUnfollow(db dbconn.Connection) (result api.MutualUnfollower, err error) {
	return &store.Store{DB: db}, nil
}

type StoreInputs struct {
	Settings   StoreSettings
	Connection dbconn.Connection
	Accounts   AccountDirectory
	Profiles   ProfileCards
	Privacy    Privacy
	Blocking   BlockRelations
	Clock      clock.Source
}

type StoreOutputs struct {
	Store       api.Store
	BatchFollow api.BatchFollower
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	st := &store.Store{
		DB:           in.Connection,
		Accounts:     in.Accounts,
		Profiles:     in.Profiles,
		Privacy:      in.Privacy,
		Blocking:     in.Blocking,
		Clock:        in.Clock,
		MaxFollowing: in.Settings.MaxFollowing,
	}
	return StoreOutputs{Store: st, BatchFollow: st}, nil
}

type SetupInputs struct{ Setups dbconn.Preparations }

func RegisterSetup(in SetupInputs) error {
	return in.Setups.AddSetup(store.Preparation())
}

type InspectionInputs struct {
	Connection dbconn.Connection
	Out        port.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(storage.Inspection(in.Connection))
}

type RepairSink interface{ AddRepair(port.Repair) error }

type RepairInputs struct {
	Connection dbconn.Connection
	Out        RepairSink
}

func RegisterRepair(in RepairInputs) error {
	r, err := storage.Repair(in.Connection)
	if err != nil {
		return err
	}
	return in.Out.AddRepair(r)
}

type ExportInputs struct {
	Connection dbconn.Connection
	Out        content.ExportSink
}

func RegisterDataExport(in ExportInputs) error {
	st := &store.Store{DB: in.Connection}
	return in.Out.AddExportSource(content.ExportSource{
		ID:       "relationships",
		Filename: "relationships-following.json",
		Export:   st.ExportFollowing,
	})
}
