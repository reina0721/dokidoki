// Package reactions binds the polymorphic likes, multi-key emoji reactions,
// atomic coin tipping, one-click triple combo, and reaction/coin history leaf.
package reactions

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/reactions/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/reactions/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/reactions/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type Guard = httpapi.Guard
type VideoResolver = store.VideoResolver
type WorkLookup = store.WorkLookup
type AccountDirectory = store.AccountDirectory
type PrivacyReader = store.PrivacyReader
type FollowingReader = store.FollowingReader
type BlockRelations = store.BlockRelations
type DefaultVideoFavoriter = store.DefaultVideoFavoriter
type CoinLedger = store.CoinLedger

type SetupInputs struct {
	Setups docconn.Preparations
}

func RegisterSetup(in SetupInputs) error {
	return in.Setups.AddSetup(store.Preparation())
}

type StoreInputs struct {
	Connection   docconn.Connection
	Transactions transaction.Transactor
	Videos       VideoResolver
	Works        WorkLookup
	Accounts     AccountDirectory
	Privacy      PrivacyReader
	Following    FollowingReader
	Blocking     BlockRelations
	Favorites    DefaultVideoFavoriter
	Coins        CoinLedger
	HotCache     hotcache.Factory
	Clock        clock.Source
}

type StoreOutputs struct {
	Store api.Store
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	st, err := store.New(in.Connection, in.Transactions, store.Dependencies{
		Videos:    in.Videos,
		Works:     in.Works,
		Accounts:  in.Accounts,
		Privacy:   in.Privacy,
		Following: in.Following,
		Blocking:  in.Blocking,
		Favorites: in.Favorites,
		Coins:     in.Coins,
		HotCache:  in.HotCache,
		Clock:     in.Clock,
	})
	if err != nil {
		return StoreOutputs{}, err
	}
	return StoreOutputs{Store: st}, nil
}

type RouteInputs struct {
	Routes    transport.Routes
	Store     api.Store
	Guard     Guard
	Responder transport.Responder
	Audit     audit.Recorder
	Admission admission.Policy
	Clock     clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:     in.Store,
		Guard:     in.Guard,
		Responder: in.Responder,
		Audit:     in.Audit,
		Admission: in.Admission,
		Clock:     in.Clock,
	}.Register(in.Routes)
}

type ExportInputs struct {
	Store   api.Store
	Sources content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	return in.Sources.AddExportSource(content.ExportSource{
		ID:       "reactions",
		Filename: "reactions-export.json",
		Export:   in.Store.ExportAccountData,
	})
}

type CleanupInputs struct {
	Store api.Store
	Hooks content.CleanupSink
}

func RegisterCleanup(in CleanupInputs) error {
	return in.Hooks.AddCleanupHook(content.CleanupHook{
		ID:               "reactions",
		AnonymizeAccount: in.Store.AnonymizeAccount,
	})
}
