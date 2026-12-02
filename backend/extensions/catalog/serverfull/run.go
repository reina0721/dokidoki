package serverfull

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

// Run starts the full profile, waits for cancellation or a host fault, then drains it.
func Run(ctx context.Context) error {
	plan, err := assemble.Build(ctx, Catalog(), nil)
	if err != nil {
		return err
	}
	application, err := host.New(plan, host.Options{})
	if err != nil {
		return err
	}
	startup, finishStartup := context.WithTimeout(ctx, startupTimeout(plan))
	err = application.Start(startup)
	finishStartup()
	if err != nil {
		return err
	}
	cause := application.Wait(ctx)
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Second)
	defer cancel()
	return errors.Join(cause, application.Stop(shutdown))
}

// The full site reserves fifteen seconds for setup outside the owners' budgets.
func startupTimeout(plan host.Plan) time.Duration {
	total := 15 * time.Second
	for _, unit := range plan.Units {
		total += unit.InitBudget
	}
	return total
}
