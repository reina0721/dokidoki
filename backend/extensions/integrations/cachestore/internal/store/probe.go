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
	storeID      string
	driver       string
	isMemory     bool
	redisOpts    *redis.Options
	keyPrefix    string
	addrLabel    string
	tlsDigest    string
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
		opts, tlsDigest, err := buildRedisOptions(ep, base)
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
			tlsDigest: tlsDigest,
		}, nil
	default:
		return resolvedTarget{}, fmt.Errorf("cachestore: unsupported driver %q", ep.Driver)
	}
}

func buildRedisOptions(ep storage.Endpoint, base Settings) (*redis.Options, string, error) {
	rawURI := strings.TrimSpace(ep.URI)
	if rawURI == "" && ep.Options != nil {
		rawURI = strings.TrimSpace(ep.Options["addr"])
	}
	if rawURI == "" {
		rawURI = strings.TrimSpace(base.Addr)
	}
	if rawURI == "" {
		return nil, "", fmt.Errorf("cachestore: missing redis/valkey endpoint address")
	}

	var (
		opts      *redis.Options
		isTLSURI  bool
	)
	if strings.Contains(rawURI, "://") {
		normalized := rawURI
		lower := strings.ToLower(normalized)
		switch {
		case strings.HasPrefix(lower, "valkey://"):
			normalized = "redis://" + normalized[len("valkey://"):]
		case strings.HasPrefix(lower, "valkeys://"):
			normalized = "rediss://" + normalized[len("valkeys://"):]
		}
		isTLSURI = strings.HasPrefix(strings.ToLower(normalized), "rediss://")
		parsed, err := redis.ParseURL(normalized)
		if err != nil {
			// Fallback to url.Parse host extraction if custom scheme params appear.
			u, uErr := url.Parse(normalized)
			if uErr != nil || u.Host == "" {
				return nil, "", fmt.Errorf("cachestore: invalid redis uri: %w", err)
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
			return nil, "", fmt.Errorf("cachestore: invalid redis db %q", dbRaw)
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
	mode := storage.ResolveTLSMode(ep)
	if mode == storage.TLSModeDisable {
		opts.TLSConfig = nil
	} else {
		forceTLS := isTLSURI || mode == storage.TLSModeInsecure || mode == storage.TLSModeVerifyFull
		tlsCfg, _, err := storage.BuildClientTLSConfig(ep, opts.Addr, forceTLS)
		if err != nil {
			return nil, "", fmt.Errorf("cachestore: tls config: %w", err)
		}
		if tlsCfg != nil {
			opts.TLSConfig = tlsCfg
		}
	}
	tlsDigest := string(mode) + "|" + ep.TLSCA + "|" + ep.TLSCert + "|" + strconv.FormatBool(opts.TLSConfig != nil)
	return opts, tlsDigest, nil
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
	res.Stage = storage.ProbeStageReady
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
		EffectiveOptions: map[string]string{
			"tlsMode": string(storage.ResolveTLSMode(ep)),
		},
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

	opts, _, err := buildRedisOptions(ep, Settings{})
	if err != nil {
		res.Error = err.Error()
		res.Stage = storage.ProbeStageAddress
		res.HintCode = "redis_invalid_config"
		res.Hint = "Redis/Valkey 地址或 TLS 证书配置无效，请检查 redis:// 或 rediss:// 地址与 PEM 内容。"
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	client := redis.NewClient(opts)
	defer func() { _ = client.Close() }() // Probe client is closed immediately after PING completes.

	pong, err := client.Ping(probeCtx).Result()
	res.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		res.Error = err.Error()
		lower := strings.ToLower(err.Error())
		switch {
		case strings.Contains(lower, "wrongpass") || strings.Contains(lower, "noauth") || strings.Contains(lower, "invalid username-password") || strings.Contains(lower, "auth"):
			res.Stage = storage.ProbeStageAuth
			res.HintCode = "redis_auth_failed"
			res.Hint = "Redis/Valkey 认证失败：请检查 ACL 用户名（默认 default 或留空）与密码是否正确。"
		default:
			res.Stage, res.HintCode, res.Hint = storage.ClassifyProbeTransportError(err)
		}
		return res
	}
	res.Reachable = true
	res.Stage = storage.ProbeStageReady
	res.Details = map[string]string{
		"addr": opts.Addr,
		"pong": pong,
	}
	return res
}
