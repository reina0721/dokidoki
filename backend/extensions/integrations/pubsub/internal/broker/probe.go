package broker

import (
	"context"
	"strings"
	"time"

	"github.com/nats-io/nats.go"

	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

const defaultNATSProbeTimeout = 5 * time.Second

// Probers returns the NATS connectivity prober contributed by pubsub to storage.probers@1.
func Probers() []storage.EndpointProber {
	return []storage.EndpointProber{
		{
			ID:      DriverNATS,
			Drivers: []string{DriverNATS},
			Probe:   ProbeNATS,
		},
	}
}

// ProbeNATS executes a real NATS connect + flush connectivity probe with measured latency.
func ProbeNATS(ctx context.Context, ep storage.Endpoint) storage.ProbeResult {
	start := time.Now()
	res := storage.ProbeResult{
		StoreID: ep.ID,
		Driver:  DriverNATS,
		Kind:    storage.KindEphemeral,
	}
	if ctx == nil {
		ctx = context.Background()
	}
	timeout := defaultNATSProbeTimeout
	if ep.Timeout != "" {
		if d, err := time.ParseDuration(strings.TrimSpace(ep.Timeout)); err == nil && d > 0 {
			timeout = d
		}
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	addr := strings.TrimSpace(ep.URI)
	if addr == "" && ep.Options != nil {
		addr = strings.TrimSpace(ep.Options["addr"])
		if addr == "" {
			addr = strings.TrimSpace(ep.Options["url"])
		}
	}
	if addr == "" {
		res.Error = "pubsub: missing nats endpoint uri"
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}

	opts := []nats.Option{
		nats.NoReconnect(),
		nats.Timeout(timeout),
	}
	if ep.Username != "" && ep.Password != "" {
		opts = append(opts, nats.UserInfo(ep.Username, ep.Password))
	} else if ep.Password != "" {
		opts = append(opts, nats.Token(ep.Password))
	} else if ep.Options != nil && strings.TrimSpace(ep.Options["token"]) != "" {
		opts = append(opts, nats.Token(strings.TrimSpace(ep.Options["token"])))
	}

	nc, err := nats.Connect(addr, opts...)
	if err != nil {
		res.Error = err.Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	defer nc.Close()

	if err := nc.FlushWithContext(probeCtx); err != nil {
		res.Error = err.Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}

	res.Reachable = true
	res.LatencyMs = time.Since(start).Milliseconds()
	res.Details = map[string]string{
		"url":      nc.ConnectedUrl(),
		"serverId": nc.ConnectedServerId(),
	}
	return res
}
