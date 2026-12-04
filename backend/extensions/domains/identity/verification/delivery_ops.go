package verification

import (
	"context"
	"os"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/deliveryops"
)

type DeliveryOpsSettings = deliveryops.Settings

func LoadDeliveryOps(ctx context.Context, section config.Section) (DeliveryOpsSettings, error) {
	return deliveryops.Load(ctx, section)
}

type DeliveryOpsInputs struct {
	Units            spi.UnitSink
	Settings         DeliveryOpsSettings
	Statements       api.ReceiptReview
	Clock            clock.Source
	RestrictToReader func()
}

func BindDeliveryOps(in DeliveryOpsInputs) error {
	if in.Statements == nil {
		return os.ErrInvalid
	}
	job, err := deliveryops.Job(in.Settings, in.Statements, in.Clock, os.Stdout)
	if err != nil {
		return err
	}
	if in.Settings.Action == "list" && in.RestrictToReader != nil {
		in.RestrictToReader()
	}
	return in.Units.Add(job)
}
