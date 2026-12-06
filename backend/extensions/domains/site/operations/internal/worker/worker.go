// Package worker implements the periodic subsystem health sampler job
// (domains.operations.worker) contributing jobs.handlers@1 ("operations.health-sample")
// and jobs.schedules@1 ("operations.health-sample-schedule").
package worker

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/internal/domain"
)

const (
	probeTimeout    = 3 * time.Second
	scheduleGraceMs = 5000
)

// HealthSampler probes database and optional platform/integration subsystems and
// persists timestamped samples into status-health-samples.
type HealthSampler struct {
	Store          api.Store
	RuntimeCfg     runtimecfg.Reader
	WriteReadiness func(context.Context) error
	Objects        objectstore.Store
	SearchIndex    search.IndexClient
	Jobs           jobs.Enqueuer
	Realtime       realtime.Broker
	Clock          clock.Source
}

// HandlerSpec returns the jobs.handlers@1 specification for "operations.health-sample".
func (s *HealthSampler) HandlerSpec() jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    api.JobKindHealthSample,
		Queue: jobs.QueueGeneral,
		Kind:  api.JobKindHealthSample,
		Lease: time.Minute,
		Handle: func(ctx context.Context, _ jobs.JobContext) error {
			_, err := s.RunSample(ctx, false)
			return err
		},
	}
}

// ScheduleSpec returns the default 5-minute jobs.schedules@1 specification for "operations.health-sample-schedule".
func (s *HealthSampler) ScheduleSpec() jobs.ScheduleSpec {
	return jobs.ScheduleSpec{
		ID:       api.JobIDHealthSampleSched,
		Queue:    jobs.QueueGeneral,
		Kind:     api.JobKindHealthSample,
		Interval: time.Duration(config.DefaultHealthSampleIntervalSeconds) * time.Second,
	}
}

// RunSample executes probes across all monitored components and persists the batch.
// When force is false (scheduled execution), it honors the dynamic runtimecfg
// healthSampleIntervalSeconds threshold to avoid redundant sampling.
func (s *HealthSampler) RunSample(ctx context.Context, force bool) ([]api.HealthSample, error) {
	if s == nil || s.Store == nil {
		return nil, api.ErrStorageUnavailable
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	cfg := config.Load(ctx, s.RuntimeCfg)
	now := clock.Now(s.Clock).UnixMilli()

	if !force && cfg.HealthSampleIntervalSeconds > 0 {
		lastAt, err := s.Store.LatestSampleTimestamp(ctx, api.ComponentOverall)
		if err != nil {
			return nil, err
		}
		intervalMs := int64(cfg.HealthSampleIntervalSeconds) * 1000
		if lastAt > 0 && now-lastAt < intervalMs-scheduleGraceMs {
			return nil, nil
		}
	}

	threshold := cfg.StatusDegradedLatencyMs
	samples := make([]api.HealthSample, 0, 6)
	statuses := make([]string, 0, 5)
	var maxLatency int64

	// 1. Database primary ping + optional write-readiness probe.
	dbSample := s.probeDatabase(ctx, now, threshold)
	samples = append(samples, dbSample)
	statuses = append(statuses, dbSample.Status)
	if dbSample.LatencyMs > maxLatency {
		maxLatency = dbSample.LatencyMs
	}

	// 2. Object storage read-only prefix probe.
	objSample := s.probeObjectStorage(ctx, now, threshold)
	samples = append(samples, objSample)
	statuses = append(statuses, objSample.Status)
	if objSample.LatencyMs > maxLatency {
		maxLatency = objSample.LatencyMs
	}

	// 3. Federated search index probe.
	searchSample := s.probeSearch(ctx, now, threshold)
	samples = append(samples, searchSample)
	statuses = append(statuses, searchSample.Status)
	if searchSample.LatencyMs > maxLatency {
		maxLatency = searchSample.LatencyMs
	}

	// 4. Durable jobs queue probe.
	jobsSample := s.probeJobs(ctx, now, threshold)
	samples = append(samples, jobsSample)
	statuses = append(statuses, jobsSample.Status)
	if jobsSample.LatencyMs > maxLatency {
		maxLatency = jobsSample.LatencyMs
	}

	// 5. Realtime pub/sub broker probe.
	rtSample := s.probeRealtime(ctx, now, threshold)
	samples = append(samples, rtSample)
	statuses = append(statuses, rtSample.Status)
	if rtSample.LatencyMs > maxLatency {
		maxLatency = rtSample.LatencyMs
	}

	// 6. Aggregated overall status sample.
	overallStatus := domain.AggregateHealthStatus(statuses)
	samples = append(samples, api.HealthSample{
		Component: api.ComponentOverall,
		Status:    overallStatus,
		LatencyMs: maxLatency,
		ProbeCode: statusProbeCode(overallStatus),
		SampledAt: now,
	})

	if err := s.Store.RecordHealthSamples(ctx, samples); err != nil {
		return nil, err
	}
	return samples, nil
}

func (s *HealthSampler) probeDatabase(ctx context.Context, now, threshold int64) api.HealthSample {
	pCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	start := time.Now()
	latencyMs, err := s.Store.PingDatabase(pCtx)
	if err == nil && s.WriteReadiness != nil {
		err = s.WriteReadiness(pCtx)
	}
	elapsed := time.Since(start).Milliseconds()
	if latencyMs <= 0 && elapsed > 0 {
		latencyMs = elapsed
	}
	status := domain.ClassifyHealthStatus(err, latencyMs, threshold)
	return api.HealthSample{
		Component: api.ComponentDatabase,
		Status:    status,
		LatencyMs: latencyMs,
		ProbeCode: statusProbeCode(status),
		SampledAt: now,
	}
}

func (s *HealthSampler) probeObjectStorage(ctx context.Context, now, threshold int64) api.HealthSample {
	if s.Objects == nil {
		return api.HealthSample{
			Component: api.ComponentObjectStorage,
			Status:    api.HealthOperational,
			LatencyMs: 0,
			ProbeCode: "not_configured",
			SampledAt: now,
		}
	}
	pCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	start := time.Now()
	_, err := s.Objects.ListPrefix(pCtx, "__status_probe__/", 1, "")
	latencyMs := time.Since(start).Milliseconds()
	status := domain.ClassifyHealthStatus(err, latencyMs, threshold)
	return api.HealthSample{
		Component: api.ComponentObjectStorage,
		Status:    status,
		LatencyMs: latencyMs,
		ProbeCode: statusProbeCode(status),
		SampledAt: now,
	}
}

func (s *HealthSampler) probeSearch(ctx context.Context, now, threshold int64) api.HealthSample {
	if s.SearchIndex == nil || !s.SearchIndex.Enabled() {
		return api.HealthSample{
			Component: api.ComponentSearch,
			Status:    api.HealthOperational,
			LatencyMs: 0,
			ProbeCode: "not_configured",
			SampledAt: now,
		}
	}
	pCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	start := time.Now()
	_, err := s.SearchIndex.Suggest(pCtx, "a", 1)
	latencyMs := time.Since(start).Milliseconds()
	status := domain.ClassifyHealthStatus(err, latencyMs, threshold)
	return api.HealthSample{
		Component: api.ComponentSearch,
		Status:    status,
		LatencyMs: latencyMs,
		ProbeCode: statusProbeCode(status),
		SampledAt: now,
	}
}

func (s *HealthSampler) probeJobs(ctx context.Context, now, threshold int64) api.HealthSample {
	if s.Jobs == nil {
		return api.HealthSample{
			Component: api.ComponentJobs,
			Status:    api.HealthOperational,
			LatencyMs: 0,
			ProbeCode: "not_configured",
			SampledAt: now,
		}
	}
	pCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	start := time.Now()
	_, _, err := s.Jobs.GetStatus(pCtx, "__status_probe__")
	latencyMs := time.Since(start).Milliseconds()
	status := domain.ClassifyHealthStatus(err, latencyMs, threshold)
	return api.HealthSample{
		Component: api.ComponentJobs,
		Status:    status,
		LatencyMs: latencyMs,
		ProbeCode: statusProbeCode(status),
		SampledAt: now,
	}
}

func (s *HealthSampler) probeRealtime(ctx context.Context, now, threshold int64) api.HealthSample {
	if s.Realtime == nil {
		return api.HealthSample{
			Component: api.ComponentRealtime,
			Status:    api.HealthOperational,
			LatencyMs: 0,
			ProbeCode: "not_configured",
			SampledAt: now,
		}
	}
	pCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	start := time.Now()
	err := s.Realtime.Publish(pCtx, "operations.health.probe", []byte("{}"))
	latencyMs := time.Since(start).Milliseconds()
	status := domain.ClassifyHealthStatus(err, latencyMs, threshold)
	return api.HealthSample{
		Component: api.ComponentRealtime,
		Status:    status,
		LatencyMs: latencyMs,
		ProbeCode: statusProbeCode(status),
		SampledAt: now,
	}
}

func statusProbeCode(status string) string {
	switch status {
	case api.HealthOutage:
		return "unreachable"
	case api.HealthDegraded:
		return "high_latency"
	default:
		return "ok"
	}
}
