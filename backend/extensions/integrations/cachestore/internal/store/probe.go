package store

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

const (
	DriverMemory        = "memory"
	DriverRedis         = "redis"
	DriverValkey        = "valkey"
	defaultProbeTimeout = 5 * time.Second
)

type resolvedTarget struct {
	storeID   string
	driver    string
	isMemory  bool
	redisOpts *redis.Options
	keyPrefix string
	addrLabel string
}

func resolveEndpointTarget(ep storage.Endpoint, base Settings) (resolvedTarget, error) {
	driver := strings.ToLower(strings.TrimSpace(ep.Driver))
	if driver == "" {
		driver = DriverMemory
	}
	storeID := strings.TrimSpace(ep.ID)
	if storeID == "" {
		storeID = driver
	}
	prefix := base.KeyPrefix
	if ep.Options != nil {
		if v := strings.TrimSpace(ep.Options["keyPrefix"]); v != "" {
			prefix = v
		} else if v := strings.TrimSpace(ep.Options["prefix"]); v != "" {
			prefix = v
		}
	}

	switch driver {
	case DriverMemory, "inmemory":
		return resolvedTarget{
			storeID:   storeID,
			driver:    DriverMemory,
			isMemory:  true,
			keyPrefix: prefix,
		}, nil
	case DriverRedis, DriverValkey:
		opts, err := buildRedisOptions(ep, base)
		if err != nil {
			return resolvedTarget{}, err
		}
		return resolvedTarget{
			storeID:   storeID,
			driver:    driver,
			isMemory:  false,
			redisOpts: opts,
			keyPrefix: prefix,
			addrLabel: opts.Addr,
		}, nil
	default:
		return resolvedTarget{}, fmt.Errorf("cachestore: unsupported driver %q", ep.Driver)
	}
}

func buildRedisOptions(ep storage.Endpoint, base Settings) (*redis.Options, error) {
	rawURI := strings.TrimSpace(ep.URI)
	if rawURI == "" && ep.Options != nil {
		rawURI = strings.TrimSpace(ep.Options["addr"])
	}
	if rawURI == "" {
		rawURI = strings.TrimSpace(base.Addr)
	}
	if rawURI == "" {
		return nil, fmt.Errorf("cachestore: missing redis/valkey endpoint address")
	}

	var opts *redis.Options
	if strings.Contains(rawURI, "://") {
		normalized := rawURI
		lower := strings.ToLower(normalized)
		switch {
		case strings.HasPrefix(lower, "valkey://"):
			normalized = "redis://" + normalized[len("valkey://"):]
		case strings.HasPrefix(lower, "valkeys://"):
			normalized = "rediss://" + normalized[len("valkeys://"):]
		}
		parsed, err := redis.ParseURL(normalized)
		if err != nil {
			// Fallback to url.Parse host extraction if custom scheme params appear.
			u, uErr := url.Parse(normalized)
			if uErr != nil || u.Host == "" {
				return nil, fmt.Errorf("cachestore: invalid redis uri: %w", err)
			}
			parsed = &redis.Options{Addr: u.Host}
		}
		opts = parsed
	} else {
		opts = &redis.Options{
			Addr:     rawURI,
			Password: base.Password,
			DB:       base.DB,
		}
	}

	if ep.Username != "" {
		opts.Username = ep.Username
	}
	if ep.Password != "" {
		opts.Password = ep.Password
	}
	dbRaw := strings.TrimSpace(ep.Database)
	if dbRaw == "" && ep.Options != nil {
		dbRaw = strings.TrimSpace(ep.Options["db"])
	}
	if dbRaw != "" {
		dbNum, err := strconv.Atoi(dbRaw)
		if err != nil || dbNum < 0 {
			return nil, fmt.Errorf("cachestore: invalid redis db %q", dbRaw)
		}
		opts.DB = dbNum
	}
	if ep.MaxPoolSize > 0 {
		opts.PoolSize = int(ep.MaxPoolSize)
	}
	if ep.Timeout != "" {
		if d, err := time.ParseDuration(strings.TrimSpace(ep.Timeout)); err == nil && d > 0 {
			opts.DialTimeout = d
			opts.ReadTimeout = d
			opts.WriteTimeout = d
		}
	}
	return opts, nil
}

// Probers returns the connectivity probers contributed by cachestore to storage.probers@1.
func Probers() []storage.EndpointProber {
	return []storage.EndpointProber{
		{
			ID:      DriverMemory,
			Drivers: []string{DriverMemory, "inmemory"},
			Probe:   ProbeMemory,
		},
		{
			ID:      DriverRedis,
			Drivers: []string{DriverRedis},
			Probe:   ProbeRedis,
		},
		{
			ID:      DriverValkey,
			Drivers: []string{DriverValkey},
			Probe:   ProbeRedis,
		},
	}
}

// ProbeMemory reports healthy reachability for in-process ephemeral memory stores.
func ProbeMemory(ctx context.Context, ep storage.Endpoint) storage.ProbeResult {
	start := time.Now()
	res := storage.ProbeResult{
		StoreID: ep.ID,
		Driver:  DriverMemory,
		Kind:    storage.KindEphemeral,
	}
	if ctx != nil && ctx.Err() != nil {
		res.Error = ctx.Err().Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	res.Reachable = true
	res.LatencyMs = time.Since(start).Milliseconds()
	res.Details = map[string]string{"mode": "in_process"}
	return res
}

// ProbeRedis executes a real Redis/Valkey PING probe and reports measured latency.
func ProbeRedis(ctx context.Context, ep storage.Endpoint) storage.ProbeResult {
	start := time.Now()
	driver := strings.ToLower(strings.TrimSpace(ep.Driver))
	if driver == "" {
		driver = DriverRedis
	}
	res := storage.ProbeResult{
		StoreID: ep.ID,
		Driver:  driver,
		Kind:    storage.KindEphemeral,
	}
	if ctx == nil {
		ctx = context.Background()
	}
	timeout := defaultProbeTimeout
	if ep.Timeout != "" {
		if d, err := time.ParseDuration(strings.TrimSpace(ep.Timeout)); err == nil && d > 0 {
			timeout = d
		}
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	opts, err := buildRedisOptions(ep, Settings{})
	if err != nil {
		res.Error = err.Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	client := redis.NewClient(opts)
	defer func() { _ = client.Close() }() // Probe client is closed immediately after PING completes.

	pong, err := client.Ping(probeCtx).Result()
	res.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.Reachable = true
	res.Details = map[string]string{
		"addr": opts.Addr,
		"pong": pong,
	}
	return res
}
