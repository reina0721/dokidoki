// Package metrics exposes bounded signals from one assembled instance.
package metrics

import (
	"context"
	"errors"
	"net/http"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
)

type Registry struct {
	dependenciesV1, signalsV1 map[string]previousName
	labelsMu                  sync.RWMutex
	operations                map[string]bool
	sources                   map[string]bool
	v2Events                  *prometheus.CounterVec
	v2Latency                 *prometheus.HistogramVec
	v2Inflight                *prometheus.GaugeVec
	events                    *prometheus.CounterVec
	retired                   *prometheus.CounterVec
	latency                   *prometheus.HistogramVec
	inflight                  *prometheus.GaugeVec
	spans                     *prometheus.CounterVec
	handler                   http.Handler
}

// New creates no sockets or workers. Metric children appear only for observed combinations.
func New() *Registry {
	local := prometheus.NewRegistry()
	m := &Registry{dependenciesV1: v1DependencyLabels(), signalsV1: v1SignalLabels(), operations: make(map[string]bool), sources: make(map[string]bool),
		v2Events: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "dokidoki_observations_v2_total", Help: "Completed observations by signal, operation and outcome.",
		}, []string{"signal", "operation", "outcome"}),
		v2Latency: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "dokidoki_operation_duration_v2_seconds", Help: "Elapsed time of completed operations.",
			Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 20, 30},
		}, []string{"signal", "operation"}),
		v2Inflight: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "dokidoki_operations_in_flight_v2", Help: "Operations currently in progress.",
		}, []string{"signal"}),
		events: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "dokidoki_observations_total", Help: "Completed observations by signal, operation and outcome.",
		}, []string{"signal", "operation", "outcome"}),
		retired: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "dokidoki_read_cache_evicted_bytes_total", Help: "Backing bytes discarded from a bounded read cache.",
		}, []string{"read_model"}),
		latency: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "dokidoki_operation_duration_seconds", Help: "Elapsed time of completed operations.",
			Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 20, 30},
		}, []string{"signal", "operation"}),
		inflight: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "dokidoki_operations_in_flight", Help: "Operations currently in progress.",
		}, []string{"signal"}),
		spans: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "dokidoki_trace_export_spans_total", Help: "Spans by final export outcome.",
		}, []string{"outcome"}),
	}
	local.MustRegister(m.events, m.retired, m.latency, m.inflight, m.spans, m.v2Events, m.v2Latency, m.v2Inflight)
	m.handler = promhttp.HandlerFor(local, promhttp.HandlerOpts{DisableCompression: true, MaxRequestsInFlight: 2})
	return m
}

func (m *Registry) Handler() http.Handler { return m.handler }

func (m *Registry) Record(_ context.Context, s telemetry.Sample) {
	if s.Duration < 0 || !allowed(s) {
		return
	}
	if s.Signal == "dependency.gate" {
		m.labelsMu.RLock()
		known := m.operations[s.Operation]
		m.labelsMu.RUnlock()
		if !known {
			return
		}
	}
	m.v2Events.WithLabelValues(s.Signal, s.Operation, s.Outcome).Inc()
	m.v2Latency.WithLabelValues(s.Signal, s.Operation).Observe(s.Duration.Seconds())
	s, ok := m.previousSample(s)
	if !ok {
		return
	}
	m.events.WithLabelValues(s.Signal, s.Operation, s.Outcome).Inc()
	m.latency.WithLabelValues(s.Signal, s.Operation).Observe(s.Duration.Seconds())
}

// Add implements the optional language-level counter facet. Only the declared
// measurement may create a series; no caller-controlled label is exported.
func (m *Registry) Add(_ context.Context, n int64, attrs ...telemetry.Attr) {
	if n <= 0 || len(attrs) != 1 || attrs[0] != (telemetry.Attr{Name: "counter", Value: "video.detail.evicted_bytes"}) {
		return
	}
	m.retired.WithLabelValues("video.detail").Add(float64(n))
}

func (m *Registry) Active(_ context.Context, signal string, delta int64) {
	if delta != -1 && delta != 1 {
		return
	}
	switch signal {
	case "http.server", "http.client", "storage.pool.acquire", "credential.password", "storage.confirm":
		m.v2Inflight.WithLabelValues(signal).Add(float64(delta))
		if exported, ok := m.previousActive(signal); ok {
			m.inflight.WithLabelValues(exported).Add(float64(delta))
		}
	}
}

// AddExport counts spans, independently of the batch observation and its duration.
func (m *Registry) AddExport(outcome string, count int64) {
	if count > 0 && exportOutcome(outcome) {
		m.spans.WithLabelValues(outcome).Add(float64(count))
	}
}

func (m *Registry) RegisterOperation(purpose string) error {
	if !dependency.ValidName(purpose) {
		return errors.New("invalid dependency operation")
	}
	m.labelsMu.Lock()
	defer m.labelsMu.Unlock()
	if m.operations[purpose] || len(m.operations) >= dependency.MaxOperations {
		return errors.New("duplicate dependency operation or capacity exceeded")
	}
	m.operations[purpose] = true
	return nil
}
