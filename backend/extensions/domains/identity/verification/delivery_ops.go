package verification

import (
	"context"
	"os"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/deliveryops"
)

type DeliveryOpsSettings = deliveryops.Settings

func LoadDeliveryOps(ctx context.Context, section config.Section) (DeliveryOpsSettings, error) {
	return deliveryops.Load(ctx, section)
}

func BindDeliveryOps(out spi.UnitSink, cfg DeliveryOpsSettings, ledger *DeliveryStatements, source clock.Source) error {
	if ledger == nil {
		return os.ErrInvalid
	}
	job, err := deliveryops.Job(cfg, ledger, source, os.Stdout)
	if err != nil {
		return err
	}
	return out.Add(job)
}
