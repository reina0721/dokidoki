package assets

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

func LoadReceipt(ctx context.Context, s config.Section) (string, error) {
	receipt, _ := s.Lookup("ASSET_COMPLETION_RECEIPT")
	if receipt == "" || len(receipt) > 4096 {
		return "", config.InvalidField(s, "ASSET_COMPLETION_RECEIPT")
	}
	return receipt, ctx.Err()
}

type CompletionInputs struct {
	Units        spi.UnitSink
	Receipt      string
	Verifier     media.CompletionVerifier
	Store        api.CompletionStore
	Transactions transaction.Transactor
}

// BindVerification registers a private RunOnce operation. Only the selected
// service can supply evidence. A transaction retry never repeats its HTTP call.
func BindVerification(in CompletionInputs) error {
	if in.Verifier == nil || in.Store == nil || in.Transactions == nil {
		return errors.New("missing upload verification dependencies")
	}
	return in.Units.Add(host.Unit{ID: "domains.assets.verify-upload", Start: func(ctx context.Context, _ host.ResourceScope, _ host.TaskScope) error {
		c, err := in.Verifier.VerifyCompletion(ctx, in.Receipt)
		if err != nil {
			return err
		}
		if !api.ValidCompletion(c) {
			return api.ErrCompletion
		}
		return in.Transactions.Within(ctx, func(tx context.Context) error { return in.Store.RecordCompletion(tx, c) })
	}})
}
