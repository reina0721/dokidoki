package relationships

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
	storage "github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type AccountDirectory = store.AccountDirectory
type ProfileCards = store.ProfileCards
type Privacy = store.Privacy

type ReadOutputs struct {
	Following   api.Following
	FeedAuthors api.FeedAuthors
}

func BindRead(db dbconn.Connection) (result ReadOutputs, err error) {
	s := &store.Store{DB: db}
	return ReadOutputs{Following: s, FeedAuthors: s}, nil
}

type StoreInputs struct {
	Connection dbconn.Connection
	Accounts   AccountDirectory
	Profiles   ProfileCards
	Privacy    Privacy
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	return &store.Store{
		DB:       in.Connection,
		Accounts: in.Accounts,
		Profiles: in.Profiles,
		Privacy:  in.Privacy,
	}, nil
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
