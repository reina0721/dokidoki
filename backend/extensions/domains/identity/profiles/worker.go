package profiles

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/extlink"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/store"
)

type WorkerSettings struct {
	ServerRootURL string
}

func LoadWorkerSettings(_ context.Context, section config.Section) (WorkerSettings, error) {
	var rootURL string
	if section != nil {
		rootURL, _ = section.Lookup("SERVER_ROOT_URL")
	}
	return WorkerSettings{ServerRootURL: strings.TrimSpace(rootURL)}, nil
}

type WorkerInputs struct {
	Settings  WorkerSettings
	Store     datastore.Store
	Clock     clock.Source
	Cards     api.CardInvalidator
	SafeHTTP  SafeHTTPClient
	Handlers  jobs.HandlerSink
	Schedules jobs.ScheduleSink
}

func RegisterWorker(in WorkerInputs) error {
	verifier := extlink.Verifier{
		HTTPClient:    in.SafeHTTP,
		ServerRootURL: in.Settings.ServerRootURL,
	}
	if err := in.Handlers.AddHandler(store.VerifyExtLinkHandler(in.Store, in.Clock, verifier)); err != nil {
		return err
	}
	if err := in.Handlers.AddHandler(store.ExpireMoodsHandler(in.Store, in.Cards, in.Clock)); err != nil {
		return err
	}
	return in.Schedules.AddSchedule(store.MoodSweepSchedule())
}

type ExportInputs struct {
	Store datastore.Store
	Out   content.ExportSink
}

func RegisterDataExport(in ExportInputs) error {
	return in.Out.AddExportSource(content.ExportSource{
		ID:       "profiles",
		Filename: "profiles-data.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			return store.ExportAccountData(ctx, in.Store, accountID)
		},
	})
}

type CleanupInputs struct {
	Store datastore.Store
	Cards api.CardInvalidator
	Clock clock.Source
	Out   content.CleanupSink
}

func RegisterCleanup(in CleanupInputs) error {
	return in.Out.AddCleanupHook(content.CleanupHook{
		ID: "profiles",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			return store.AnonymizeAccount(ctx, in.Store, in.Cards, in.Clock, accountID)
		},
	})
}
