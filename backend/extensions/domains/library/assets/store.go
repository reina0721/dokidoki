package assets

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type StoreOutputs struct {
	Journal    api.Journal
	References api.References
}

func BindStore(db dbconn.Connection) (out StoreOutputs, err error) {
	repository := store.New(db)
	return StoreOutputs{repository, repository}, nil
}

type ReportInputs struct {
	Profiles, Groups, Videos media.Reader
	Pool                     dbconn.Connection
	Reports                  port.RetentionSink
}

func RegisterReport(in ReportInputs) error {
	return in.Reports.AddReport(store.New(in.Pool).Inventory(in.Profiles, in.Groups, in.Videos))
}
