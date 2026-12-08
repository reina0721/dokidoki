# system.datastore

Engine-agnostic dynamic DataStore coordinator, reference-counted `EpochPool` hot-swap manager, scoped proxy store, and live cross-engine `DataMigrator`.

## Capabilities

| Direction | Name / Slot | Version / Major | Binding |
|---|---|---|---|
| Requires | `storage.topology` | `1.0.0..1.x` | `in.Topology` |
| Requires (optional) | `time.clock` | `1.0.0..1.x` | `in.Clock` |
| Requires (optional) | `telemetry.logger` | `1.0.0..1.x` | `in.Logger` |
| Accepts | `datastore.drivers` | `1` | `NewDrivers` / `AddDriver` / `DriverID` |
| Accepts | `datastore.schemas` | `1` | `NewSchemas` / `AddSchema` / `AddScopedSchema` / `SchemaID` |
| Provides (scoped) | `datastore.store` | `1.0.0` | `result.BindStore` |
| Provides | `datastore.migrator` | `1.0.0` | `result.Migrator` |
| Provides | `datastore.registry` | `1.0.0` | `result.Registry` |
| Contributes | `storage.probes` | `1` | `datastore` |
| Contributes | `storage.slot-reporters` | `1` | `datastore` |

## Runtime Model

- **Physical pool deduplication**: scopes resolving to the same `Endpoint.ID` share one opened `datastore.Backend` while preserving per-owner transaction isolation (`transaction.ErrCrossOwnerTransaction`).
- **Scope routing**: `system.jobs` resolves `RoleJobs`, `system.auditstore` resolves `RoleAudit`, `system.eventbus` resolves `RoleJobs` with fallback to `RoleDefault`, and extensions resolve through `Topology.ResolveExtension(manifestID, group, KindRelational, KindDocument)`.
- **Zero-downtime hot-swap**: topology updates pre-warm target generations (`Open`, `Ping`, and idempotent `EnsureCollection`) before atomically swapping active generation pointers; failed warmups retain the previous generation and record `LastSwapError` and `LastSwapAt` in `SlotStatus`.
- **Transaction pinning**: `WithinTx` acquires the active `poolGeneration` once for the full transaction lifetime so in-flight transactions complete on their starting generation while new operations route to the swapped generation.
- **Migration**. Only one migration may run per coordinator. HA deployments reject migration. A copy-only run upserts a single pass and restores sequence floors without freezing, pruning or switching. A cutover drains source writers, repeats the scan, prunes stale keys in bounded batches, verifies content and expiry, restores declared sequences and checks activation. Shared event tables are partitioned by owner. Other writers must be stopped before migration.

## Verification

```bash
cd backend && ./tools/go --fast test -count=1 ./extensions/system/datastore/...
```
