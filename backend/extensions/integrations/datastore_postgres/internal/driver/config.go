// Package driver implements a pure-Go PostgreSQL JSONB backend for contracts/infra/datastore.
package driver

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

const (
	defaultConnectTimeout = 8 * time.Second
	defaultAppName        = "DokiDoki"
	canonicalDriverName   = "postgresql"
)

// BuildPoolConfig parses a storage.Endpoint into a validated pgxpool.Config and timeout.
func BuildPoolConfig(ep storage.Endpoint) (*pgxpool.Config, time.Duration, error) {
	drv := strings.ToLower(strings.TrimSpace(ep.Driver))
	if drv != "" && drv != "postgresql" && drv != "postgres" && drv != "pg" {
		return nil, 0, fmt.Errorf("unsupported postgresql driver %q", ep.Driver)
	}

	rawURI := strings.TrimSpace(ep.URI)
	if rawURI == "" {
		return nil, 0, errors.New("postgresql endpoint requires uri")
	}

	timeout := defaultConnectTimeout
	if rawTimeout := strings.TrimSpace(ep.Timeout); rawTimeout != "" {
		d, err := time.ParseDuration(rawTimeout)
		if err != nil || d <= 0 {
			return nil, 0, fmt.Errorf("invalid postgresql timeout %q", ep.Timeout)
		}
		timeout = d
	}

	poolCfg, err := pgxpool.ParseConfig(rawURI)
	if err != nil {
		return nil, 0, fmt.Errorf("parse postgresql uri: %w", err)
	}

	if user := strings.TrimSpace(ep.Username); user != "" {
		poolCfg.ConnConfig.User = user
	}
	if ep.Password != "" {
		poolCfg.ConnConfig.Password = ep.Password
	}
	if db := strings.TrimSpace(ep.Database); db != "" {
		poolCfg.ConnConfig.Database = db
	}
	poolCfg.ConnConfig.ConnectTimeout = timeout

	if ep.MaxPoolSize > 0 {
		if ep.MaxPoolSize > math.MaxInt32 {
			return nil, 0, fmt.Errorf("maxPoolSize %d exceeds maximum pool capacity", ep.MaxPoolSize)
		}
		poolCfg.MaxConns = int32(ep.MaxPoolSize)
	}

	if poolCfg.ConnConfig.RuntimeParams == nil {
		poolCfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	if err := applyEndpointOptions(poolCfg, ep.Options); err != nil {
		return nil, 0, err
	}
	if poolCfg.ConnConfig.RuntimeParams["application_name"] == "" {
		poolCfg.ConnConfig.RuntimeParams["application_name"] = defaultAppName
	}

	mode := storage.ResolveTLSMode(ep)
	hasCustomTLS := strings.TrimSpace(ep.TLSCA) != "" || strings.TrimSpace(ep.TLSCert) != "" || strings.TrimSpace(ep.TLSKey) != ""
	if mode == storage.TLSModeDisable && !hasCustomTLS {
		poolCfg.ConnConfig.TLSConfig = nil
		poolCfg.ConnConfig.Fallbacks = nil
	} else if mode == storage.TLSModeInsecure || mode == storage.TLSModeVerifyFull || hasCustomTLS {
		tlsCfg, _, err := storage.BuildClientTLSConfig(ep, poolCfg.ConnConfig.Host, true)
		if err != nil {
			return nil, 0, err
		}
		poolCfg.ConnConfig.TLSConfig = tlsCfg
		// Prevent pgx from silently falling back to cleartext when explicit TLS mode/material is configured.
		poolCfg.ConnConfig.Fallbacks = nil
	}

	return poolCfg, timeout, nil
}

func applyEndpointOptions(poolCfg *pgxpool.Config, opts map[string]string) error {
	for rawKey, rawVal := range opts {
		key := strings.ToLower(strings.TrimSpace(rawKey))
		val := strings.TrimSpace(rawVal)
		if key == "" || val == "" {
			continue
		}
		switch key {
		case "application_name", "search_path", "statement_timeout", "lock_timeout":
			poolCfg.ConnConfig.RuntimeParams[key] = val
		case "pool_min_conns":
			n, err := strconv.ParseInt(val, 10, 32)
			if err != nil || n < 0 {
				return fmt.Errorf("invalid option pool_min_conns %q", rawVal)
			}
			poolCfg.MinConns = int32(n)
		case "pool_max_conn_lifetime":
			d, err := time.ParseDuration(val)
			if err != nil || d <= 0 {
				return fmt.Errorf("invalid option pool_max_conn_lifetime %q", rawVal)
			}
			poolCfg.MaxConnLifetime = d
		case "pool_max_conn_idle_time":
			d, err := time.ParseDuration(val)
			if err != nil || d <= 0 {
				return fmt.Errorf("invalid option pool_max_conn_idle_time %q", rawVal)
			}
			poolCfg.MaxConnIdleTime = d
		case "pool_health_check_period":
			d, err := time.ParseDuration(val)
			if err != nil || d <= 0 {
				return fmt.Errorf("invalid option pool_health_check_period %q", rawVal)
			}
			poolCfg.HealthCheckPeriod = d
		case "tls_server_name", "tlsservername", "tlsmode", "tls_mode", "sslmode", "tlalowselfsigned", "tlsinsecureskipverify":
			// Handled by storage.BuildClientTLSConfig.
		}
	}
	return nil
}

// Probe tests live connectivity, authentication, and server readiness for a PostgreSQL endpoint.
func Probe(ctx context.Context, ep storage.Endpoint) storage.ProbeResult {
	start := time.Now()
	kind := ep.Kind
	if kind == "" {
		kind = storage.KindRelational
	}
	res := storage.ProbeResult{
		StoreID: ep.ID,
		Driver:  canonicalDriverName,
		Kind:    kind,
		EffectiveOptions: map[string]string{
			"tlsMode": string(storage.ResolveTLSMode(ep)),
		},
	}

	poolCfg, timeout, err := BuildPoolConfig(ep)
	if err != nil {
		res.LatencyMs = time.Since(start).Milliseconds()
		res.Error = sanitizeError(err, ep.Password)
		res.Stage = storage.ProbeStageAddress
		res.HintCode = "postgres_invalid_config"
		res.Hint = "PostgreSQL 连接地址、连接池参数或 TLS 证书格式无效，请检查 URI 与 PEM 证书内容。"
		return res
	}

	if ctx == nil {
		ctx = context.Background()
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	conn, err := pgx.ConnectConfig(probeCtx, poolCfg.ConnConfig)
	if err != nil {
		res.LatencyMs = time.Since(start).Milliseconds()
		res.Error = sanitizeError(err, ep.Password)
		classifyPostgresProbeError(err, &res)
		return res
	}
	defer func() {
		closeCtx, closeCancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer closeCancel()
		_ = conn.Close(closeCtx) // best-effort close of ephemeral probe connection after probe result is captured
	}()

	var dbName, serverVersion string
	if err := conn.QueryRow(probeCtx, `SELECT current_database(), current_setting('server_version')`).Scan(&dbName, &serverVersion); err != nil {
		res.LatencyMs = time.Since(start).Milliseconds()
		res.Error = sanitizeError(err, ep.Password)
		classifyPostgresProbeError(err, &res)
		return res
	}

	res.Reachable = true
	res.Stage = storage.ProbeStageReady
	res.LatencyMs = time.Since(start).Milliseconds()
	res.Details = map[string]string{
		"database":      dbName,
		"serverVersion": serverVersion,
	}
	return res
}

func classifyPostgresProbeError(err error, res *storage.ProbeResult) {
	if err == nil || res == nil {
		return
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "28P01", "28000":
			res.Stage = storage.ProbeStageAuth
			res.HintCode = "postgres_auth_failed"
			res.Hint = "PostgreSQL 账号或密码认证失败（" + pgErr.Code + "），请核对用户名密码及服务端 pg_hba.conf 远端放行规则。"
			return
		case "3D000":
			res.Stage = storage.ProbeStageTarget
			res.HintCode = "postgres_database_not_found"
			res.Hint = "目标数据库不存在（3D000），请先在 PostgreSQL 中创建该 Database 或核对数据库名称。"
			return
		}
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "ssl is not enabled on the server") || strings.Contains(lower, "server does not support ssl") {
		res.Stage = storage.ProbeStageTLS
		res.HintCode = "tls_not_supported_by_server"
		res.Hint = "目标 PostgreSQL 未开启 SSL/TLS，请将 SSL/TLS 模式切换为「自动协商 (auto)」或「明文直连 (disable)」。"
		return
	}
	if strings.Contains(lower, "no pg_hba.conf entry") {
		res.Stage = storage.ProbeStageAuth
		res.HintCode = "postgres_hba_rejected"
		res.Hint = "服务端 pg_hba.conf 拒绝了当前来源 IP 或 SSL 连接方式，请放行该客户端网段或切换匹配的 SSL/TLS 模式。"
		return
	}
	res.Stage, res.HintCode, res.Hint = storage.ClassifyProbeTransportError(err)
}

func sanitizeError(err error, secret string) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if secret != "" {
		msg = strings.ReplaceAll(msg, secret, "********")
	}
	return msg
}
