package accounts

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	storage "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type RetentionInputs struct {
	Connection dbconn.Connection
	Reports    port.RetentionSink
}

func RegisterRetention(in RetentionInputs) error {
	return in.Reports.AddReport(storage.Retention(in.Connection))
}
