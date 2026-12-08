# system.eventbus

Engine-agnostic transactional outbox publisher, leased multi-replica relay worker, and consumer-side idempotent inbox built over `contracts/infra/datastore`.

## Capabilities

| Direction | Name / Slot | Version / Major | Binding |
|---|---|---|---|
| Requires | `datastore.registry` | `1.0` | `in.Registry` |
| Requires (optional) | `time.clock` | `1.0` | `in.Clock` |
| Requires (optional) | `telemetry.logger` | `1.0` | `in.Logger` |
| Accepts | `eventbus.subscribers` | `1` | `NewSubscribers` / `AddSubscription` / `AddScopedSubscription` / `SubscriptionID` |
| Accepts (`0..1`) | `eventbus.wakeup-broker` | `1` | `NewWakeupBrokers` / `AddWakeupBroker` / `WakeupBrokerID` |
| Provides (scoped) | `eventbus.publisher` | `1.0.0` | `result.BindPublisher` |
| Provides | `eventbus.stats` | `1.0.0` | `result.Stats` |

## Storage

`system.eventbus.schema` contributes both collections through `datastore.schemas@1`. Cold start and pool warmup prepare three outbox indexes and the unique consumer/event receipt index on each data endpoint. Relays claim records for producers currently bound to that endpoint.

## Runtime Model

- **Transactional outbox (`_outbox_events`)**: `Publish(ctx, ev)` writes the outbox record into the producer scope's own `datastore.Store` using the caller's exact `ctx`. Calling `Publish` inside `store.WithinTx` commits or rolls back atomically with the producer's domain mutation.
- **Multi-replica leased relay**: The supervised `host.Unit` worker deduplicates `Registry.ActiveStores()` by `StoreID()` and claims due events (`status == "pending"` and `nextAttemptAt <= nowMs`, plus expired `"processing"` leases) via atomic `FindOneAndUpdate` with a lease expiration and fencing token.
- **Wakeup acceleration**: Successful inserts trigger a non-blocking local relay nudge and an optional cross-replica broadcast on `"eventbus:nudge"` when a wakeup broker is contributed.
- **Dispatch and receipts**. Exact and trailing `.*` patterns select handlers. Unmatched records finish as `unrouted` and increment `UnroutedCount` without a delivery timestamp. Deduplicated handlers require a consumer store. The receipt and local handler writes commit together in that store after detaching the producer transaction. External effects need their own idempotency keys.
- **Retry backoff and dead-letter**: Handler failures reschedule the outbox record to `"pending"` with capped exponential backoff (`base * 2^attempt`). Once `attempts >= maxRetries` (default `5`), the record transitions to `"dead_letter"` with `lastError` retained and surfaced through `eventbus.stats`.
- **Quiescent shutdown**: `Quiesce` closes new `Publish` admission, unsubscribes from wakeup notifications, stops new outbox claims, and waits for any in-flight delivery to settle before returning.

## Verification

```bash
cd backend && ./tools/go --fast vet ./extensions/system/eventbus/... && ./tools/go --fast test -count=1 ./extensions/system/eventbus/...
```
