package relay

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	eventbusport "github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

const (
	DefaultPollInterval  = 250 * time.Millisecond
	DefaultLeaseDuration = 30 * time.Second
	DefaultBaseBackoff   = 1 * time.Second
	DefaultMaxBackoff    = 5 * time.Minute
	DefaultMaxRetries    = 5
	DefaultOpTimeout     = 10 * time.Second
	DefaultBatchLimit    = 64
	maxLastErrorBytes    = 2048
)

// StoreRegistry matches system.datastore's registry structurally without cross-leaf imports.
type StoreRegistry interface {
	ActiveStores() []datastoreport.Store
	StoreForScope(scope spi.ConsumerScope) (datastoreport.Store, error)
}

// Options configures a transactional outbox Relay instance.
type Options struct {
	Registry          StoreRegistry
	Subscribers       *SubscriberCollection
	Broker            realtime.Broker
	Clock             clock.Source
	Logger            *slog.Logger
	AsyncPolicy       func() quota.AsyncPolicy
	PollInterval      time.Duration
	LeaseDuration     time.Duration
	BaseBackoff       time.Duration
	MaxBackoff        time.Duration
	DefaultMaxRetries int
	OpTimeout         time.Duration
	BatchLimit        int
}

// Relay coordinates scoped transactional outbox publishing, multi-store leased
// polling, wildcard topic fan-out, consumer-side idempotent inbox deduplication,
// exponential backoff retries, dead-letter transitions, and graceful draining.
type Relay struct {
	registry          StoreRegistry
	subscribers       *SubscriberCollection
	broker            realtime.Broker
	clock             clock.Source
	waiter            clock.Waiter
	logger            *slog.Logger
	asyncPolicy       func() quota.AsyncPolicy
	pollInterval      time.Duration
	leaseDuration     time.Duration
	baseBackoff       time.Duration
	maxBackoff        time.Duration
	defaultMaxRetries int
	opTimeout         time.Duration
	batchLimit        int

	nudgeCh chan struct{}
	closed  atomic.Bool

	subsMu        sync.RWMutex
	frozenSubs    []ScopedSubscription
	subsFrozen    bool
	unsubMu       sync.Mutex
	brokerUnsub   func()
	brokerUnsubed bool

	lifeMu     sync.Mutex
	started    bool
	stopping   bool
	stopLoop   context.CancelFunc
	drained    chan struct{}
	drainOnce  sync.Once
	workerDone chan struct{}
}

// New constructs a Relay without performing I/O or spawning goroutines.
func New(opts Options) *Relay {
	pollInterval := opts.PollInterval
	if pollInterval <= 0 {
		pollInterval = DefaultPollInterval
	}
	leaseDuration := opts.LeaseDuration
	if leaseDuration <= 0 {
		leaseDuration = DefaultLeaseDuration
	}
	baseBackoff := opts.BaseBackoff
	if baseBackoff <= 0 {
		baseBackoff = DefaultBaseBackoff
	}
	maxBackoff := opts.MaxBackoff
	if maxBackoff <= 0 {
		maxBackoff = DefaultMaxBackoff
	}
	if maxBackoff < baseBackoff {
		maxBackoff = baseBackoff
	}
	defaultMaxRetries := opts.DefaultMaxRetries
	if defaultMaxRetries <= 0 {
		defaultMaxRetries = DefaultMaxRetries
	}
	opTimeout := opts.OpTimeout
	if opTimeout <= 0 {
		opTimeout = DefaultOpTimeout
	}
	batchLimit := opts.BatchLimit
	if batchLimit <= 0 {
		batchLimit = DefaultBatchLimit
	}
	subs := opts.Subscribers
	if subs == nil {
		subs = NewSubscriberCollection()
	}
	var waiter clock.Waiter
	if opts.Clock != nil {
		waiter, _ = opts.Clock.(clock.Waiter)
	}
	return &Relay{
		registry:          opts.Registry,
		subscribers:       subs,
		broker:            opts.Broker,
		clock:             opts.Clock,
		waiter:            waiter,
		logger:            opts.Logger,
		asyncPolicy:       opts.AsyncPolicy,
		pollInterval:      pollInterval,
		leaseDuration:     leaseDuration,
		baseBackoff:       baseBackoff,
		maxBackoff:        maxBackoff,
		defaultMaxRetries: defaultMaxRetries,
		opTimeout:         opTimeout,
		batchLimit:        batchLimit,
		nudgeCh:           make(chan struct{}, 1),

		drained: make(chan struct{}),
	}
}

// BindPublisher returns a consumer-scoped transactional outbox Publisher bound to scope.
// Safe to call during registration without executing I/O.
func (r *Relay) BindPublisher(scope spi.ConsumerScope) (eventbusport.Publisher, error) {
	if r.registry == nil {
		return nil, errors.New("eventbus relay requires datastore.registry")
	}
	store, err := r.registry.StoreForScope(scope)
	if err != nil {
		return nil, err
	}
	producer := scopeOwner(scope)
	if producer == "" {
		producer = store.Owner()
	}
	return &scopedPublisher{
		relay:    r,
		scope:    scope,
		producer: producer,
		store:    store,
	}, nil
}

// Init freezes collected subscriptions and backfills missing "owner" fields on legacy
// _inbox_processed rows so shared-collection OwnerField migration never strands them.
func (r *Relay) Init(ctx context.Context, _ host.ResourceScope, _ host.TaskScope) error {
	if r.registry == nil {
		return errors.New("eventbus relay requires datastore.registry")
	}
	r.freezeSubscriptions()
	r.backfillLegacyInboxOwners(ctx)
	return nil
}

func (r *Relay) backfillLegacyInboxOwners(ctx context.Context) {
	if r.registry == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	seen := map[string]bool{}
	for _, sub := range r.subscriptionList() {
		if !sub.Sub.Deduplicate || scopeOwner(sub.Scope) == "" {
			continue
		}
		consumer := sub.Sub.Consumer
		if consumer == "" {
			consumer = sub.Sub.ID
		}
		st, err := r.registry.StoreForScope(sub.Scope)
		if err != nil || st == nil || st.Owner() == "" {
			continue
		}
		key := st.Owner() + "\x00" + consumer
		if seen[key] {
			continue
		}
		seen[key] = true

		opCtx, cancel := context.WithTimeout(st.DetachTx(ctx), r.opTimeout)
		filter := datastoreport.And(
			datastoreport.Eq("consumer", consumer),
			datastoreport.Or(
				datastoreport.Exists("owner", false),
				datastoreport.Eq("owner", ""),
			),
		)
		if _, err := st.Collection(InboxCollection).UpdateMany(opCtx, filter, datastoreport.NewMutation().Set("owner", st.Owner())); err != nil {
			r.logWarn("eventbus legacy inbox owner backfill failed", "owner", st.Owner(), "consumer", consumer, "error", err)
		}
		cancel()
	}
}

// Start subscribes to optional cross-replica nudge broadcasts and launches the
// supervised outbox relay worker via tasks.Go.
func (r *Relay) Start(ctx context.Context, res host.ResourceScope, tasks host.TaskScope) error {
	r.lifeMu.Lock()
	if r.started || r.stopping {
		r.lifeMu.Unlock()
		return errors.New("eventbus relay already started or stopped")
	}
	r.lifeMu.Unlock()

	r.freezeSubscriptions()

	if res != nil {
		if err := res.Defer("eventbus-relay-drain", r.Quiesce); err != nil {
			return err
		}
	}

	if r.broker != nil {
		unsub, err := r.broker.Subscribe(ctx, NudgeChannel, func(_ context.Context, _ []byte) {
			r.nudgeLocal()
		})
		if err != nil {
			return fmt.Errorf("eventbus subscribe nudge channel: %w", err)
		}
		r.setBrokerUnsub(unsub)
		if res != nil {
			if err := res.Defer("eventbus-broker-unsub", func(context.Context) error {
				r.unsubBroker()
				return nil
			}); err != nil {
				r.unsubBroker()
				return err
			}
		}
	}

	r.lifeMu.Lock()
	if r.stopping {
		r.lifeMu.Unlock()
		r.unsubBroker()
		return errors.New("eventbus relay stopped during startup")
	}
	workerDone := make(chan struct{})
	r.started = true
	r.workerDone = workerDone
	r.lifeMu.Unlock()

	if err := tasks.Go("eventbus-relay", false, func(taskCtx context.Context) error {
		defer close(workerDone)
		defer r.markDrained()
		loopCtx, cancelLoop := r.attachLoopCancel(taskCtx)
		defer cancelLoop()
		r.runLoop(loopCtx, taskCtx)
		return nil
	}); err != nil {
		r.lifeMu.Lock()
		r.started = false
		r.workerDone = nil
		r.lifeMu.Unlock()
		close(workerDone)
		r.unsubBroker()
		return err
	}
	return nil
}

// Quiesce stops new Publish admission, unsubscribes from cross-replica nudges,
// halts new outbox claims, and waits until any in-flight delivery settles and the
// worker goroutine exits cleanly.
func (r *Relay) Quiesce(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	r.closed.Store(true)
	r.unsubBroker()

	r.lifeMu.Lock()
	r.stopping = true
	cancel := r.stopLoop
	r.stopLoop = nil
	started := r.started
	workerDone := r.workerDone
	r.lifeMu.Unlock()

	if cancel != nil {
		cancel()
	}
	if !started {
		return nil
	}

	select {
	case <-workerDone:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Relay) attachLoopCancel(taskCtx context.Context) (context.Context, context.CancelFunc) {
	loopCtx, cancel := context.WithCancel(taskCtx)
	r.lifeMu.Lock()
	if r.stopping {
		r.lifeMu.Unlock()
		cancel()
		return loopCtx, cancel
	}
	r.stopLoop = cancel
	r.lifeMu.Unlock()
	return loopCtx, cancel
}

func (r *Relay) markDrained() {
	r.drainOnce.Do(func() { close(r.drained) })
}

func (r *Relay) setBrokerUnsub(fn func()) {
	r.unsubMu.Lock()
	if r.brokerUnsubed {
		r.unsubMu.Unlock()
		if fn != nil {
			fn()
		}
		return
	}
	r.brokerUnsub = fn
	r.unsubMu.Unlock()
}

func (r *Relay) unsubBroker() {
	r.unsubMu.Lock()
	r.brokerUnsubed = true
	fn := r.brokerUnsub
	r.brokerUnsub = nil
	r.unsubMu.Unlock()
	if fn != nil {
		fn()
	}
}

func (r *Relay) isClosed() bool {
	return r.closed.Load()
}

func (r *Relay) nowMillis() int64 {
	return clock.Now(r.clock).UTC().UnixMilli()
}

func (r *Relay) nudgeLocal() {
	select {
	case r.nudgeCh <- struct{}{}:
	default:
	}
}

func (r *Relay) publishBrokerNudge(ctx context.Context, topic string) {
	if r.broker == nil {
		return
	}
	nudgeCtx, cancel := context.WithTimeout(ctx, defaultNudgeTimeout)
	defer cancel()
	if err := r.broker.Publish(nudgeCtx, NudgeChannel, []byte(topic)); err != nil {
		r.logDebug("eventbus broker nudge publish failed", "topic", topic, "error", err)
	}
}

func (r *Relay) freezeSubscriptions() []ScopedSubscription {
	r.subsMu.Lock()
	defer r.subsMu.Unlock()
	if !r.subsFrozen {
		r.frozenSubs = r.subscribers.Freeze()
		r.subsFrozen = true
	}
	return r.frozenSubs
}

func (r *Relay) subscriptionList() []ScopedSubscription {
	r.subsMu.RLock()
	if r.subsFrozen {
		subs := r.frozenSubs
		r.subsMu.RUnlock()
		return subs
	}
	r.subsMu.RUnlock()
	return r.subscribers.Snapshot()
}

func (r *Relay) activePollBounds() (active, idleMax time.Duration, batchLimit, maxRetries int) {
	active = r.pollInterval
	idleMax = r.pollInterval
	batchLimit = r.batchLimit
	maxRetries = r.defaultMaxRetries
	if r.asyncPolicy != nil {
		p := r.asyncPolicy()
		if p.OutboxActivePollMs > 0 {
			active = time.Duration(p.OutboxActivePollMs) * time.Millisecond
		}
		if p.OutboxIdleMaxPollMs > 0 {
			idleMax = time.Duration(p.OutboxIdleMaxPollMs) * time.Millisecond
		}
		if idleMax < active {
			idleMax = active
		}
		if p.OutboxBatchLimit > 0 {
			batchLimit = p.OutboxBatchLimit
		}
		if p.OutboxMaxRetries > 0 {
			maxRetries = p.OutboxMaxRetries
		}
	}
	return active, idleMax, batchLimit, maxRetries
}

func (r *Relay) runLoop(loopCtx, deliverCtx context.Context) {
	var idleStreak int
	for loopCtx.Err() == nil {
		processed, hitBatchLimit, err := r.sweepAll(loopCtx, deliverCtx)
		if err != nil && loopCtx.Err() == nil {
			r.logWarn("eventbus outbox sweep error", "error", err)
		}
		if loopCtx.Err() != nil {
			return
		}
		if processed > 0 {
			idleStreak = 0
			if hitBatchLimit {
				continue
			}
		} else if idleStreak < 10 {
			idleStreak++
		}

		activeWait, idleMaxWait, _, _ := r.activePollBounds()
		waitDur := activeWait
		if idleStreak > 1 && idleMaxWait > activeWait {
			shift := min(idleStreak-1, 8)
			waitDur = activeWait * time.Duration(1<<shift)
			if waitDur > idleMaxWait {
				waitDur = idleMaxWait
			}
		}
		nudged, wErr := r.waitNextDuration(loopCtx, waitDur)
		if wErr != nil {
			return
		}
		if nudged {
			idleStreak = 0
		}
	}
}

func (r *Relay) waitNextDuration(ctx context.Context, waitDur time.Duration) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if r.waiter == nil {
		timer := time.NewTimer(waitDur)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-r.nudgeCh:
			return true, nil
		case <-timer.C:
			return false, nil
		}
	}

	waitCtx, cancelWait := context.WithCancel(ctx)
	waitDone := make(chan error, 1)
	go func() {
		waitDone <- r.waiter.Wait(waitCtx, waitDur)
	}()

	var (
		nudged bool
		retErr error
	)
	select {
	case err := <-waitDone:
		cancelWait()
		if ctx.Err() != nil {
			retErr = ctx.Err()
		} else {
			retErr = err
		}
	case <-r.nudgeCh:
		nudged = true
		cancelWait()
		<-waitDone
	case <-ctx.Done():
		cancelWait()
		<-waitDone
		retErr = ctx.Err()
	}
	return nudged, retErr
}

// SweepOnce performs one bounded sweep across all unique active stores.
// It claims due events and dispatches them to matching subscribers.
func (r *Relay) SweepOnce(ctx context.Context) (int, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	processed, _, err := r.sweepAll(ctx, ctx)
	return processed, err
}

func (r *Relay) sweepAll(claimCtx, deliverCtx context.Context) (int, bool, error) {
	stores := r.uniqueActiveStores()
	total := 0
	hitLimit := false
	var errs []error
	_, _, batchLimit, _ := r.activePollBounds()

	for _, st := range stores {
		if claimCtx.Err() != nil {
			break
		}

		perStore := 0
		for range batchLimit {
			if claimCtx.Err() != nil {
				break
			}
			rec, claimed, err := r.claimNext(claimCtx, st)
			if err != nil {
				if claimCtx.Err() != nil {
					break
				}
				errs = append(errs, fmt.Errorf("claim outbox on store %q: %w", st.StoreID(), err))
				break
			}
			if !claimed {
				break
			}
			perStore++
			total++
			if err := r.dispatchAndSettle(deliverCtx, st, rec); err != nil {
				errs = append(errs, err)
			}
		}
		if perStore >= batchLimit {
			hitLimit = true
		}
	}
	return total, hitLimit, errors.Join(errs...)
}

func (r *Relay) claimNext(ctx context.Context, st routedStore) (outboxRecord, bool, error) {
	opCtx, cancel := context.WithTimeout(st.DetachTx(ctx), r.opTimeout)
	defer cancel()

	nowMs := r.nowMillis()
	leaseToken := datastoreport.NewID()
	leaseUntil := nowMs + r.leaseDuration.Milliseconds()

	filter := datastoreport.Or(
		datastoreport.And(
			datastoreport.Eq("status", StatusPending),
			datastoreport.Lte("nextAttemptAt", nowMs),
		),
		datastoreport.And(
			datastoreport.Eq("status", StatusProcessing),
			datastoreport.Lte("leaseUntil", nowMs),
		),
	)
	mutation := datastoreport.NewMutation().
		Set("status", StatusProcessing).
		Set("leaseUntil", leaseUntil).
		Set("leaseToken", leaseToken).
		Inc("attempts", int64(1))

	var rec outboxRecord
	err := st.Collection(OutboxCollection).FindOneAndUpdate(
		opCtx,
		datastoreport.And(st.producers, filter),
		mutation,
		datastoreport.FindOneAndUpdateOptions{
			SkipLocked: true,
			Sort: []datastoreport.SortField{
				datastoreport.Asc("nextAttemptAt"),
				datastoreport.Asc("createdAt"),
			},
			ReturnAfter: true,
		},
		&rec,
	)
	if err != nil {
		if errors.Is(err, datastoreport.ErrNotFound) {
			return outboxRecord{}, false, nil
		}
		return outboxRecord{}, false, err
	}
	return rec, true, nil
}

func (r *Relay) dispatchAndSettle(deliverCtx context.Context, producerStore datastoreport.Store, rec outboxRecord) error {
	subs := r.matchingSubscriptions(rec.Topic)
	var dispatchErrs []error
	effectiveMaxRetries := 0

	_, _, _, defaultMaxRetries := r.activePollBounds()
	for _, sub := range subs {
		ev := rec.toEvent()
		if err := r.deliverToSubscriber(deliverCtx, producerStore, sub, ev); err != nil {
			dispatchErrs = append(dispatchErrs, fmt.Errorf("subscriber %s: %w", sub.Sub.ID, err))
			limit := sub.Sub.MaxRetries
			if limit <= 0 {
				limit = defaultMaxRetries
			}
			if limit > effectiveMaxRetries {
				effectiveMaxRetries = limit
			}
		}
	}

	settleCtx, cancel := context.WithTimeout(context.Background(), r.opTimeout)
	defer cancel()

	nowMs := r.nowMillis()

	if len(subs) == 0 {
		mut := datastoreport.NewMutation().Set("status", StatusUnrouted).Unset("leaseUntil", "leaseToken", "lastError", "deliveredAt")
		if err := r.settleOutbox(settleCtx, producerStore, rec, mut); err != nil {
			return fmt.Errorf("mark outbox event %q unrouted: %w", rec.recordID(), err)
		}
		return nil
	}
	if len(dispatchErrs) == 0 {
		mut := datastoreport.NewMutation().
			Set("status", StatusDelivered).
			Set("deliveredAt", nowMs).
			Unset("leaseUntil", "leaseToken", "lastError")
		if err := r.settleOutbox(settleCtx, producerStore, rec, mut); err != nil {
			return fmt.Errorf("mark outbox event %q delivered: %w", rec.recordID(), err)
		}
		return nil
	}

	if effectiveMaxRetries <= 0 {
		effectiveMaxRetries = r.defaultMaxRetries
	}
	joined := errors.Join(dispatchErrs...)
	errMsg := truncateError(joined.Error(), maxLastErrorBytes)

	if rec.Attempts >= effectiveMaxRetries {
		mut := datastoreport.NewMutation().
			Set("status", StatusDeadLetter).
			Set("lastError", errMsg).
			Unset("leaseUntil", "leaseToken")
		if err := r.settleOutbox(settleCtx, producerStore, rec, mut); err != nil {
			return fmt.Errorf("mark outbox event %q dead_letter: %w", rec.recordID(), err)
		}
		r.logWarn("eventbus outbox event moved to dead_letter",
			"eventId", rec.recordID(), "topic", rec.Topic, "attempts", rec.Attempts, "error", errMsg)
		return nil
	}

	delay := r.computeBackoff(rec.Attempts)
	nextAt := nowMs + delay.Milliseconds()
	mut := datastoreport.NewMutation().
		Set("status", StatusPending).
		Set("nextAttemptAt", nextAt).
		Set("lastError", errMsg).
		Unset("leaseUntil", "leaseToken")
	if err := r.settleOutbox(settleCtx, producerStore, rec, mut); err != nil {
		return fmt.Errorf("reschedule outbox event %q: %w", rec.recordID(), err)
	}
	return nil
}

// settleOutbox targets rec.Producer's authoritative current store first so live shared-store
// migrations mid-delivery settle on the migrated destination rather than mutating a stale copy
// on the source store, falling back to claimedStore when Matched == 0.
func (r *Relay) settleOutbox(ctx context.Context, claimedStore datastoreport.Store, rec outboxRecord, mut datastoreport.Mutation) error {
	claimFilter := datastoreport.And(
		datastoreport.Eq("_id", rec.recordID()),
		datastoreport.Eq("status", StatusProcessing),
		datastoreport.Eq("leaseToken", rec.LeaseToken),
	)
	authStore := r.storeForOwner(rec.Producer)
	if authStore != nil {
		res, err := authStore.Collection(OutboxCollection).UpdateOne(ctx, claimFilter, mut, false)
		if err == nil && res.Matched > 0 {
			return nil
		}
		if err != nil && (claimedStore == nil || authStore == claimedStore) {
			return err
		}
	}
	if claimedStore != nil && claimedStore != authStore {
		res, err := claimedStore.Collection(OutboxCollection).UpdateOne(ctx, claimFilter, mut, false)
		if err != nil {
			return err
		}
		if res.Matched > 0 {
			return nil
		}
	}
	return nil
}

func (r *Relay) storeForOwner(owner string) datastoreport.Store {
	if r.registry == nil || owner == "" {
		return nil
	}
	for _, st := range r.registry.ActiveStores() {
		if st != nil && st.Owner() == owner {
			return st
		}
	}
	st, err := r.registry.StoreForScope(spi.ConsumerScope{ManifestID: owner})
	if err != nil {
		return nil
	}
	return st
}

func (r *Relay) deliverToSubscriber(ctx context.Context, producerStore datastoreport.Store, sub ScopedSubscription, ev eventbusport.Event) error {
	ctx = producerStore.DetachTx(ctx)
	if !sub.Sub.Deduplicate {
		return invokeHandler(ctx, sub.Sub.Handle, ev)
	}
	if scopeOwner(sub.Scope) == "" || r.registry == nil {
		return datastoreport.ErrUnavailable
	}
	store, err := r.registry.StoreForScope(sub.Scope)
	if err != nil {
		return fmt.Errorf("resolve inbox for %q: %w", sub.Sub.ID, err)
	}
	if store == nil {
		return datastoreport.ErrUnavailable
	}
	consumer := sub.Sub.Consumer
	if consumer == "" {
		consumer = sub.Sub.ID
	}
	rec := inboxRecord{DocID: inboxDocID(consumer, ev.ID), Owner: store.Owner(), Consumer: consumer, EventID: ev.ID, Topic: ev.Topic, ProcessedAt: r.nowMillis()}
	inbox := store.Collection(InboxCollection)
	// Only a duplicate of the marker can indicate a replay. A duplicate
	// returned by the handler is a normal delivery failure.
	duplicate := errors.New("inbox marker already exists")
	err = store.WithinTx(ctx, func(tx context.Context) error {
		if err := inbox.InsertOne(tx, rec); err != nil {
			if errors.Is(err, datastoreport.ErrDuplicateKey) {
				return duplicate
			}
			return fmt.Errorf("reserve inbox for %q: %w", consumer, err)
		}
		return invokeHandler(tx, sub.Sub.Handle, ev)
	})
	if !errors.Is(err, duplicate) {
		return err
	}
	var prior inboxRecord
	if err := inbox.FindOne(ctx, datastoreport.Eq("_id", rec.DocID), datastoreport.FindOneOptions{}, &prior); err != nil {
		return fmt.Errorf("verify inbox for %q: %w", consumer, err)
	}
	if prior.Consumer != consumer || prior.EventID != ev.ID || (prior.Owner != "" && prior.Owner != rec.Owner) {
		return duplicate
	}
	return nil
}

func (r *Relay) matchingSubscriptions(topic string) []ScopedSubscription {
	all := r.subscriptionList()
	var matched []ScopedSubscription
	for _, sub := range all {
		if topicMatches(sub.Sub.Topic, topic) {
			matched = append(matched, sub)
		}
	}
	return matched
}

// Stats aggregates pending, delivered, and dead-letter outbox counts across all
// deduplicated active physical DataStores.
func (r *Relay) Stats(ctx context.Context) (eventbusport.DeliveryStats, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return eventbusport.DeliveryStats{}, err
	}
	if r.registry == nil {
		return eventbusport.DeliveryStats{}, errors.New("eventbus relay requires datastore.registry")
	}

	var stats eventbusport.DeliveryStats
	for _, st := range r.uniqueActiveStores() {
		if err := ctx.Err(); err != nil {
			return eventbusport.DeliveryStats{}, err
		}
		readCtx := st.DetachTx(ctx)
		col := st.Collection(OutboxCollection)

		pending, err := col.Count(readCtx, datastoreport.And(st.producers, datastoreport.In("status", []string{StatusPending, StatusProcessing})))
		if err != nil {
			return eventbusport.DeliveryStats{}, fmt.Errorf("count pending outbox on store %q: %w", st.StoreID(), err)
		}
		delivered, err := col.Count(readCtx, datastoreport.And(st.producers, datastoreport.Eq("status", StatusDelivered)))
		if err != nil {
			return eventbusport.DeliveryStats{}, fmt.Errorf("count delivered outbox on store %q: %w", st.StoreID(), err)
		}
		deadLetter, err := col.Count(readCtx, datastoreport.And(st.producers, datastoreport.Eq("status", StatusDeadLetter)))
		if err != nil {
			return eventbusport.DeliveryStats{}, fmt.Errorf("count dead_letter outbox on store %q: %w", st.StoreID(), err)
		}

		unrouted, err := col.Count(readCtx, datastoreport.And(st.producers, datastoreport.Eq("status", StatusUnrouted)))
		if err != nil {
			return eventbusport.DeliveryStats{}, fmt.Errorf("count unrouted outbox on store %q: %w", st.StoreID(), err)
		}
		stats.UnroutedCount += unrouted
		stats.PendingCount += pending
		stats.DeliveredCount += delivered
		stats.DeadLetterCount += deadLetter
	}
	return stats, nil
}

type routedStore struct {
	datastoreport.Store
	producers datastoreport.Filter
}

// Old copies retained on a shared source after cutover are not active events.
func (r *Relay) uniqueActiveStores() []routedStore {
	if r.registry == nil {
		return nil
	}
	owners := map[string][]string{}
	var stores []routedStore
	key := func(st datastoreport.Store) string {
		if st.StoreID() == "" {
			return "owner:" + st.Owner()
		}
		return "store:" + st.StoreID()
	}
	for _, st := range r.registry.ActiveStores() {
		if st == nil {
			continue
		}
		id := key(st)
		if len(owners[id]) == 0 {
			stores = append(stores, routedStore{Store: st})
		}
		owners[id] = append(owners[id], st.Owner())
	}
	for i := range stores {
		stores[i].producers = datastoreport.In("producer", owners[key(stores[i])])
	}
	return stores
}

func (r *Relay) computeBackoff(attempt int) time.Duration {
	if attempt < 0 {
		attempt = 0
	}
	delay := min(r.baseBackoff, r.maxBackoff)
	for i := 0; i < attempt && delay < r.maxBackoff; i++ {
		if delay > r.maxBackoff/2 {
			return r.maxBackoff
		}
		delay *= 2
	}
	return delay
}

func invokeHandler(ctx context.Context, fn eventbusport.Handler, ev eventbusport.Event) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("eventbus handler panic (%T)", recovered)
		}
	}()
	return fn(ctx, ev)
}

func truncateError(msg string, limit int) string {
	if limit <= 0 || len(msg) <= limit {
		return msg
	}
	return msg[:limit]
}

func (r *Relay) logWarn(msg string, args ...any) {
	if r.logger != nil {
		r.logger.Warn(msg, args...)
	}
}

func (r *Relay) logDebug(msg string, args ...any) {
	if r.logger != nil {
		r.logger.Debug(msg, args...)
	}
}
