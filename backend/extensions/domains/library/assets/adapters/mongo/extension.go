package mongo

import (
	"errors"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	mongoassets "github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/store/mongo"
)

type Database = mongoassets.Pool

type StoreOutputs struct {
	Journal    api.Journal
	References api.References
}

type StoreInputs struct {
	Database Database
	Boundary transaction.Boundary
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	if in.Database == nil || in.Boundary == nil {
		return out, errors.New("missing asset storage dependency")
	}
	store := mongoassets.Store{Pool: in.Database, Transactions: in.Boundary}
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
