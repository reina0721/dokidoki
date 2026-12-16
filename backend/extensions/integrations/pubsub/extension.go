// Package pubsub provides a vendor-neutral cross-instance message broker adapter.
package pubsub

import (
	"context"
	"errors"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	brokerimpl "github.com/reina0721/dokidoki/backend/extensions/integrations/pubsub/internal/broker"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Settings = brokerimpl.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return brokerimpl.Load(ctx, s)
}

type Inputs struct {
	Units         spi.UnitSink
	Settings      Settings
	Gates         dependency.Factory
	Topology      storage.Router
	Probers       storage.ProberSink
	SlotReporters storage.SlotReporterSink
}

func Bind(in Inputs) (broker realtime.Broker, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "realtime.broker"}, dependency.Policy{})
	if err != nil {
		return nil, err
	}
	b := brokerimpl.NewDynamic(in.Settings, gate, in.Topology)
	if in.Probers != nil {
		for _, prober := range brokerimpl.Probers() {
			if err := in.Probers.AddProber(prober); err != nil {
				return nil, err
			}
		}
	}
	if in.SlotReporters != nil {
		if err := in.SlotReporters.AddSlotReporter(storage.SlotStatusReporter{
			ID:     "pubsub",
			Report: b.SlotStatuses,
		}); err != nil {
			return nil, err
		}
	}
	if in.Units != nil {
		unit := host.Unit{
			ID: "integrations.pubsub.broker",
			Init: func(ctx context.Context, res host.ResourceScope, _ host.TaskScope) error {
				if err := b.Open(ctx); err != nil {
					return err
				}
				if err := res.Defer("pubsub broker", func(closeCtx context.Context) error {
					return b.Close(closeCtx)
				}); err != nil {
					return errors.Join(err, b.Close(ctx))
				}
				return nil
			},
			Quiesce: b.Quiesce,
		}
		if err := in.Units.Add(unit); err != nil {
			return nil, err
		}
	}
	return b, nil
}

type WakeupBrokerEntry = struct {
	ID     string
	Broker realtime.Broker
}

type WakeupBrokerSink interface {
	AddWakeupBroker(WakeupBrokerEntry) error
}

type ControlConfigWakeupInputs struct {
	Broker realtime.Broker
	Sink   WakeupBrokerSink
}

func RegisterControlConfigWakeup(in ControlConfigWakeupInputs) error {
	if in.Sink == nil || in.Broker == nil {
		return errors.New("integrations.pubsub.controlconfig-wakeup requires broker and wakeup sink")
	}
	return in.Sink.AddWakeupBroker(WakeupBrokerEntry{
		ID:     "pubsub",
		Broker: in.Broker,
	})
}

func RegisterEventBusWakeup(in ControlConfigWakeupInputs) error {
	if in.Sink == nil || in.Broker == nil {
		return errors.New("integrations.pubsub.eventbus-wakeup requires broker and wakeup sink")
	}
	return in.Sink.AddWakeupBroker(WakeupBrokerEntry{
		ID:     "pubsub",
		Broker: in.Broker,
	})
}

func RegisterHotCacheWakeup(in ControlConfigWakeupInputs) error {
	if in.Sink == nil || in.Broker == nil {
		return errors.New("integrations.pubsub.hotcache-wakeup requires broker and wakeup sink")
	}
	return in.Sink.AddWakeupBroker(WakeupBrokerEntry{
		ID:     "pubsub",
		Broker: in.Broker,
	})
}
