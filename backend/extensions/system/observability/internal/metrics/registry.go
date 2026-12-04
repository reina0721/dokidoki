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
	labelsMu         sync.RWMutex
	dependencyLabels map[string]string
	events           *prometheus.CounterVec
	retired          *prometheus.CounterVec
	latency          *prometheus.HistogramVec
	inflight         *prometheus.GaugeVec
	spans            *prometheus.CounterVec
	handler          http.Handler
}

// New creates no sockets or workers. Metric children appear only for observed combinations.
func New() *Registry {
	local := prometheus.NewRegistry()
	m := &Registry{dependencyLabels: make(map[string]string),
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
	local.MustRegister(m.events, m.retired, m.latency, m.inflight, m.spans)
	m.handler = promhttp.HandlerFor(local, promhttp.HandlerOpts{DisableCompression: true, MaxRequestsInFlight: 2})
	return m
}

func (m *Registry) Handler() http.Handler { return m.handler }

func (m *Registry) Record(_ context.Context, s telemetry.Sample) {
	s.Signal = exportSignal(s.Signal)
	if s.Duration < 0 || !allowed(s) {
		return
	}
	// v1 dashboards and alerts use the historical operation in both metric families.
	if s.Signal == "input.work" && s.Operation == "query_pattern" {
		s.Operation = "mongo_regex"
	}
	if s.Signal == "dependency.gate" {
		m.labelsMu.RLock()
		label, known := m.dependencyLabels[s.Operation]
		m.labelsMu.RUnlock()
		if !known {
			return
		}
		s.Operation = label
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
	signal = exportSignal(signal)
	switch signal {
	case "http.server", "http.client", "mongo.checkout", "bcrypt.work", "storage.confirm":
		m.inflight.WithLabelValues(signal).Add(float64(delta))
	}
}

// AddExport counts spans, independently of the batch observation and its duration.
func (m *Registry) AddExport(outcome string, count int64) {
	if count > 0 && exportOutcome(outcome) {
		m.spans.WithLabelValues(outcome).Add(float64(count))
	}
}

// dependencyExportName preserves deployed metric labels at the scrape boundary.
func dependencyExportName(purpose string) string {
	switch purpose {
	case "mail.deliver":
		return "smtp"
	case "secret.read":
		return "awssecrets"
	case "video.index":
		return "elasticvideo"
	case "video.upload":
		return "cfstream"
	case "image.sign":
		return "cfimages"
	default:
		return purpose
	}
}

func (m *Registry) RegisterDependency(purpose string) error {
	if !dependency.ValidName(purpose) {
		return errors.New("invalid dependency metric selector")
	}
	legacy := dependencyExportName(purpose)
	m.labelsMu.Lock()
	defer m.labelsMu.Unlock()
	if _, exists := m.dependencyLabels[purpose]; exists || len(m.dependencyLabels) >= dependency.MaxOperations {
		return errors.New("duplicate dependency metric selector or capacity exceeded")
	}
	for _, label := range m.dependencyLabels {
		if label == legacy {
			return errors.New("duplicate dependency metric export label")
		}
	}
	m.dependencyLabels[purpose] = legacy
	return nil
}

// Exported metrics retain the names already used in scrapers and alert rules.
func exportSignal(name string) string {
	switch name {
	case "database.command":
		return "mongo.command"
	case "database.pool":
		return "mongo.pool"
	case "database.checkout":
		return "mongo.checkout"
	case "mail.delivery":
		return "smtp.send"
	default:
		return name
	}
}
