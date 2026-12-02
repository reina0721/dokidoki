// Package metrics exposes bounded signals from one assembled instance.
package metrics

import (
	"context"
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
)

type Registry struct {
	events   *prometheus.CounterVec
	latency  *prometheus.HistogramVec
	inflight *prometheus.GaugeVec
	spans    *prometheus.CounterVec
	handler  http.Handler
}

// New creates no sockets or workers. Metric children appear only for observed combinations.
func New() *Registry {
	local := prometheus.NewRegistry()
	m := &Registry{
		events: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "dokidoki_observations_total", Help: "Completed observations by signal, operation and outcome.",
		}, []string{"signal", "operation", "outcome"}),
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
	local.MustRegister(m.events, m.latency, m.inflight, m.spans)
	m.handler = promhttp.HandlerFor(local, promhttp.HandlerOpts{DisableCompression: true, MaxRequestsInFlight: 2})
	return m
}

func (m *Registry) Handler() http.Handler { return m.handler }

func (m *Registry) Record(_ context.Context, s telemetry.Sample) {
	if s.Duration < 0 || !allowed(s) {
		return
	}
	m.events.WithLabelValues(s.Signal, s.Operation, s.Outcome).Inc()
	m.latency.WithLabelValues(s.Signal, s.Operation).Observe(s.Duration.Seconds())
}

func (m *Registry) Active(_ context.Context, signal string, delta int64) {
	if delta != -1 && delta != 1 {
		return
	}
	switch signal {
	case "http.server", "http.client", "mongo.checkout", "bcrypt.work":
		m.inflight.WithLabelValues(signal).Add(float64(delta))
	}
}

// AddExport counts spans, independently of the batch observation and its duration.
func (m *Registry) AddExport(outcome string, count int64) {
	if count > 0 && exportOutcome(outcome) {
		m.spans.WithLabelValues(outcome).Add(float64(count))
	}
}
