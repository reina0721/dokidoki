package badges

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

type CleanupInputs struct {
	Store Store
	Out   content.CleanupSink
}

func RegisterCleanup(in CleanupInputs) error {
	if in.Store == nil || in.Out == nil {
		return errors.New("domains.badges.cleanup requires store and cleanup sink")
	}
	return in.Out.AddCleanupHook(content.CleanupHook{
		ID:               "badges",
		AnonymizeAccount: in.Store.AnonymizeAccount,
	})
}

type ExportInputs struct {
	Store Store
	Out   content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	if in.Store == nil || in.Out == nil {
		return errors.New("domains.badges.export requires store and export sink")
	}
	return in.Out.AddExportSource(content.ExportSource{
		ID:       "badges",
		Filename: "official-verifications.json",
		Export:   in.Store.ExportAccountData,
	})
}
