// Package eventbus provides the engine-agnostic Transactional Outbox and
// Domain Event Bus system extension.
package eventbus

import (
	"context"
	"errors"
	"log/slog"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	eventbusport "github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/eventbus/internal/relay"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type SchemaInputs struct {
	Schemas        datastoreport.SchemaSink
	RuntimeSchemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	if in.Schemas == nil {
		return errors.New("eventbus requires datastore schema receiver")
	}
	if in.RuntimeSchemas != nil {
		if err := in.RuntimeSchemas.AddSchema(quota.AsyncPolicySchemaSpec()); err != nil {
			return err
		}
	}
	return in.Schemas.AddSchema(relay.Schema())
}

// StoreRegistry exposes active scoped DataStore handles for cross-store outbox relays.
// Matches system.datastore's StoreRegistry structurally without cross-leaf imports.
type StoreRegistry interface {
	ActiveStores() []datastoreport.Store
	StoreForScope(scope spi.ConsumerScope) (datastoreport.Store, error)
}

// Subscribers collects domain event subscriptions during assembly.
type Subscribers struct {
	collection *relay.SubscriberCollection
}

// NewSubscribers constructs a passive receiver for slot "eventbus.subscribers@1".
func NewSubscribers() *Subscribers {
	return &Subscribers{collection: relay.NewSubscriberCollection()}
}

// AddSubscription registers an unscoped domain event subscription.
func (s *Subscribers) AddSubscription(sub eventbusport.Subscription) error {
	return s.collection.AddSubscription(sub)
}

// AddScopedSubscription registers a subscription tagged with its contributing ConsumerScope.
func (s *Subscribers) AddScopedSubscription(scope spi.ConsumerScope, sub eventbusport.Subscription) error {
	return s.collection.AddScopedSubscription(scope, sub)
}

// SubscriptionID returns the stable submission identity of sub.
func (s *Subscribers) SubscriptionID(sub eventbusport.Subscription) string {
	return s.collection.SubscriptionID(sub)
}

// WakeupBrokerEntry carries an optional cross-replica nudge broker contribution.
type WakeupBrokerEntry = struct {
	ID     string
	Broker realtime.Broker
}

// WakeupBrokers collects the optional cross-replica wakeup broker for slot "eventbus.wakeup-broker@1".
type WakeupBrokers struct {
	broker realtime.Broker
}

// NewWakeupBrokers constructs a passive 0..1 receiver for slot "eventbus.wakeup-broker@1".
func NewWakeupBrokers() *WakeupBrokers {
	return &WakeupBrokers{}
}

// WakeupBrokerID returns the submission identity of item.
func (w *WakeupBrokers) WakeupBrokerID(item WakeupBrokerEntry) string {
	return item.ID
}

// AddWakeupBroker registers the cross-replica wakeup broker.
func (w *WakeupBrokers) AddWakeupBroker(item WakeupBrokerEntry) error {
	if item.Broker == nil {
		return errors.New("eventbus wakeup broker is required")
	}
	w.broker = item.Broker
	return nil
}

// Inputs defines the named assembly dependencies for system.eventbus.relay.
type Inputs struct {
	Units         spi.UnitSink
	Registry      StoreRegistry
	Subscribers   *Subscribers
	WakeupBrokers *WakeupBrokers
	RuntimeCfg    runtimecfg.Reader
	Clock         clock.Source
	Logger        *slog.Logger
}

// Outputs defines the capabilities provided by system.eventbus.relay.
type Outputs struct {
	BindPublisher func(spi.ConsumerScope) (eventbusport.Publisher, error)
	Stats         func(context.Context) (eventbusport.DeliveryStats, error)
	Admin         eventbusport.OutboxAdmin
}

// Register binds the transactional outbox relay without executing I/O.
func Register(in Inputs) (result Outputs, err error) {
	if in.Registry == nil || in.Units == nil {
		return result, errors.New("system.eventbus.relay requires datastore.registry and unit sink")
	}

	var subs *relay.SubscriberCollection
	if in.Subscribers != nil {
		subs = in.Subscribers.collection
	} else {
		subs = relay.NewSubscriberCollection()
	}

	var broker realtime.Broker
	if in.WakeupBrokers != nil {
		broker = in.WakeupBrokers.broker
	}

	var asyncPol func() quota.AsyncPolicy
	if in.RuntimeCfg != nil {
		asyncPol = quota.BindAsyncPolicy(in.RuntimeCfg)
	}

	r := relay.New(relay.Options{
		Registry:    in.Registry,
		Subscribers: subs,
		Broker:      broker,
		AsyncPolicy: asyncPol,
		Clock:       in.Clock,
		Logger:      in.Logger,
	})

	if err := in.Units.Add(host.Unit{
		ID:      "system.eventbus.relay",
		Init:    r.Init,
		Start:   r.Start,
		Quiesce: r.Quiesce,
	}); err != nil {
		return result, err
	}

	return Outputs{
		BindPublisher: r.BindPublisher,
		Stats:         r.Stats,
		Admin:         r,
	}, nil
}
