package accounts

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	storage "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/maintenance"
)

type RetentionInputs struct {
	Store   datastore.Store
	Reports port.RetentionSink
}

func RegisterRetention(in RetentionInputs) error {
	return in.Reports.AddReport(storage.Retention(in.Store))
}
