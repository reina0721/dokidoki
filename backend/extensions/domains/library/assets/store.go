//go:build !dokidoki_independent_store

package assets

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	mongoassets "github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/mongo"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

type Database = mongoassets.Pool

type StoreOutputs struct {
	Journal    api.Journal
	References api.References
}

func BindStore(db Database) (out StoreOutputs, err error) {
	store := mongoassets.Store{Pool: db}
	return StoreOutputs{store, store}, nil
}

type ReportInputs struct {
	Profiles, Groups, Videos media.Reader
	Pool                     Database
	Reports                  port.RetentionSink
}

func RegisterReport(in ReportInputs) error {
	return in.Reports.AddReport((mongoassets.Store{Pool: in.Pool}).Inventory(in.Profiles, in.Groups, in.Videos))
}
