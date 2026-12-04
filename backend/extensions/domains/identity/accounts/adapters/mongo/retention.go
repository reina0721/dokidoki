package mongo

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	native "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store/mongo/maintenance"
)

type RetentionInputs struct {
	Reader  native.Counter
	Reports port.RetentionSink
}

func RegisterRetention(in RetentionInputs) error {
	return in.Reports.AddReport(native.Retention(in.Reader))
}
