package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
)

type stubClock struct{ now time.Time }

func (c stubClock) Now() time.Time { return c.now }

type stubRuntimeCfg struct{ raw []byte }

func (r stubRuntimeCfg) GetRaw(_ context.Context, _ string) ([]byte, int64, bool, error) {
	if len(r.raw) == 0 {
		return nil, 0, false, nil
	}
	return r.raw, 1, true, nil
}

type stubStore struct {
	api.Store
	pingLatency int64
	pingErr     error
	latestAt    int64
	recorded    []api.HealthSample
}

func (s *stubStore) PingDatabase(_ context.Context) (int64, error) {
	return s.pingLatency, s.pingErr
}

func (s *stubStore) LatestSampleTimestamp(_ context.Context, _ string) (int64, error) {
	return s.latestAt, nil
}

func (s *stubStore) RecordHealthSamples(_ context.Context, samples []api.HealthSample) error {
	s.recorded = append(s.recorded, samples...)
	for _, sample := range samples {
		if sample.Component == api.ComponentOverall && sample.SampledAt > s.latestAt {
			s.latestAt = sample.SampledAt
		}
	}
	return nil
}

type stubSearch struct {
	enabled bool
	err     error
}

func (s stubSearch) Enabled() bool                                                   { return s.enabled }
func (s stubSearch) EnsureSchema(context.Context, []string) error                    { return nil }
func (s stubSearch) Upsert(context.Context, search.Document) error                   { return nil }
func (s stubSearch) Delete(context.Context, string, string) error                    { return nil }
func (s stubSearch) Search(context.Context, search.Query) (search.SearchResult, error) {
	return search.SearchResult{}, nil
}
func (s stubSearch) Suggest(context.Context, string, int) ([]string, error) { return nil, s.err }

func TestHealthSamplerSpecsAndProbes(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	st := &stubStore{pingLatency: 45}
	sampler := &HealthSampler{
		Store:      st,
		RuntimeCfg: stubRuntimeCfg{raw: []byte(`{"healthSampleIntervalSeconds":300,"statusDegradedLatencyMs":100}`)},
		Clock:      stubClock{now: now},
	}

	hSpec := sampler.HandlerSpec()
	if hSpec.ID != api.JobKindHealthSample || hSpec.Queue != jobs.QueueGeneral || hSpec.Handle == nil {
		t.Fatalf("unexpected handler spec: %+v", hSpec)
	}
	sSpec := sampler.ScheduleSpec()
	if sSpec.ID != api.JobIDHealthSampleSched || sSpec.Kind != api.JobKindHealthSample || sSpec.Interval != 5*time.Minute {
		t.Fatalf("unexpected schedule spec: %+v", sSpec)
	}

	// First scheduled run records all 6 components (5 subsystems + overall).
	if err := hSpec.Handle(t.Context(), jobs.JobContext{}); err != nil {
		t.Fatalf("scheduled handle failed: %v", err)
	}
	if len(st.recorded) != 6 {
		t.Fatalf("expected 6 recorded samples, got %d", len(st.recorded))
	}
	overall := st.recorded[len(st.recorded)-1]
	if overall.Component != api.ComponentOverall || overall.Status != api.HealthOperational {
		t.Fatalf("expected operational overall sample, got %+v", overall)
	}

	// Second non-forced run within interval is skipped cleanly.
	samples, err := sampler.RunSample(t.Context(), false)
	if err != nil || len(samples) != 0 {
		t.Fatalf("expected interval-throttled skip, got len=%d err=%v", len(samples), err)
	}

	// Forced run with high DB latency marks database & overall as degraded.
	st.pingLatency = 250
	samples, err = sampler.RunSample(t.Context(), true)
	if err != nil || len(samples) != 6 {
		t.Fatalf("forced degraded run failed: len=%d err=%v", len(samples), err)
	}
	if samples[0].Status != api.HealthDegraded || samples[5].Status != api.HealthDegraded {
		t.Fatalf("expected degraded status on high latency, got db=%+v overall=%+v", samples[0], samples[5])
	}

	// Outage on search escalates overall to outage even when DB is operational.
	st.pingLatency = 20
	sampler.SearchIndex = stubSearch{enabled: true, err: errors.New("search cluster unreachable")}
	samples, err = sampler.RunSample(t.Context(), true)
	if err != nil || len(samples) != 6 {
		t.Fatalf("forced outage run failed: len=%d err=%v", len(samples), err)
	}
	if samples[2].Component != api.ComponentSearch || samples[2].Status != api.HealthOutage {
		t.Fatalf("expected search outage, got %+v", samples[2])
	}
	if samples[5].Status != api.HealthOutage {
		t.Fatalf("expected overall outage, got %+v", samples[5])
	}
}
