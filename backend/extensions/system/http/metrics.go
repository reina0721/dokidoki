package http

import (
	"context"
	"log/slog"
	"net/http"
	"net/netip"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

func LoadMetricsAddress(ctx context.Context, s config.Section) (string, error) {
	address, _ := s.Lookup("TELEMETRY_METRICS_LISTEN")
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return metricsAddress(address)
}

func metricsAddress(address string) (string, error) {
	if address == "" {
		return "", nil
	}
	target, err := netip.ParseAddrPort(address)
	if err != nil || !target.Addr().IsLoopback() || target.Addr().Zone() != "" {
		return "", &config.FieldError{Field: "TELEMETRY_METRICS_LISTEN"}
	}
	return target.String(), nil
}

// RegisterMetrics starts an explicitly selected control-plane listener. It
// has no access to business handlers and never observes its own scrapes.
func RegisterMetrics(units spi.UnitSink, address string, log *slog.Logger, handler http.Handler) error {
	const owner = "system.http.metrics"
	if address == "" {
		return units.Add(host.Unit{ID: owner})
	}
	if _, err := metricsAddress(address); err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", handler)
	return registerListener(units, Settings{Address: address, TLSMode: "proxy"}, mux, log, owner, nil)
}
