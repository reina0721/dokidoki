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
		EffectiveOptions: map[string]string{
			"tlsMode": string(storage.ResolveTLSMode(ep)),
		},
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
		res.Stage = storage.ProbeStageAddress
		res.HintCode = "nats_missing_uri"
		res.Hint = "请填写 NATS 连接地址（例如 nats://host:4222 或 tls://host:4222）。"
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

	mode := storage.ResolveTLSMode(ep)
	if mode != storage.TLSModeDisable {
		lowerAddr := strings.ToLower(addr)
		forceTLS := strings.HasPrefix(lowerAddr, "tls://") || strings.HasPrefix(lowerAddr, "nats+tls://") || mode == storage.TLSModeInsecure || mode == storage.TLSModeVerifyFull
		serverHost := extractNATSHost(addr)
		tlsCfg, _, tlsErr := storage.BuildClientTLSConfig(ep, serverHost, forceTLS)
		if tlsErr != nil {
			res.Error = tlsErr.Error()
			res.Stage = storage.ProbeStageTLS
			res.HintCode = "nats_invalid_tls"
			res.Hint = "NATS TLS 证书格式无效，请检查 CA 证书与客户端密钥对 PEM 内容。"
			res.LatencyMs = time.Since(start).Milliseconds()
			return res
		}
		if tlsCfg != nil {
			opts = append(opts, nats.Secure(tlsCfg))
		}
	}

	nc, err := nats.Connect(addr, opts...)
	if err != nil {
		res.Error = err.Error()
		classifyNATSProbeError(err, &res)
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	defer nc.Close()

	if err := nc.FlushWithContext(probeCtx); err != nil {
		res.Error = err.Error()
		classifyNATSProbeError(err, &res)
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}

	res.Reachable = true
	res.Stage = storage.ProbeStageReady
	res.LatencyMs = time.Since(start).Milliseconds()
	res.Details = map[string]string{
		"url":      nc.ConnectedUrl(),
		"serverId": nc.ConnectedServerId(),
	}
	return res
}

func extractNATSHost(raw string) string {
	first := strings.TrimSpace(strings.Split(raw, ",")[0])
	if idx := strings.Index(first, "://"); idx >= 0 {
		first = first[idx+3:]
	}
	if at := strings.LastIndex(first, "@"); at >= 0 {
		first = first[at+1:]
	}
	if slash := strings.Index(first, "/"); slash >= 0 {
		first = first[:slash]
	}
	return storage.CleanTLSServerName(first)
}

func classifyNATSProbeError(err error, res *storage.ProbeResult) {
	if err == nil || res == nil {
		return
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "authorization violation") || strings.Contains(lower, "authentication") {
		res.Stage = storage.ProbeStageAuth
		res.HintCode = "nats_auth_failed"
		res.Hint = "NATS 认证未通过：请核对 Token 或用户名/密码是否与服务端配置一致。"
		return
	}
	if strings.Contains(lower, "tls required") || strings.Contains(lower, "non-tls connection") {
		res.Stage = storage.ProbeStageTLS
		res.HintCode = "nats_tls_required"
		res.Hint = "目标 NATS 要求加密连接，请改用 tls:// 地址或开启 SSL/TLS 模式。"
		return
	}
	res.Stage, res.HintCode, res.Hint = storage.ClassifyProbeTransportError(err)
}
