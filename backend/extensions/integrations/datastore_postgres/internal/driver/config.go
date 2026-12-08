// Package driver implements a pure-Go PostgreSQL JSONB backend for contracts/infra/datastore.
package driver

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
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

	tlsCfg, err := buildClientTLS(ep.TLSCA, ep.TLSCert, ep.TLSKey, poolCfg.ConnConfig.Host)
	if err != nil {
		return nil, 0, err
	}
	if tlsCfg != nil {
		if serverName := strings.TrimSpace(ep.Options["tls_server_name"]); serverName != "" {
			tlsCfg.ServerName = serverName
		}
		poolCfg.ConnConfig.TLSConfig = tlsCfg
		// Prevent pgx from silently falling back to cleartext when explicit TLS material is configured.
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
		case "tls_server_name":
			// Handled after TLS configuration assembly.
		}
	}
	return nil
}

func buildClientTLS(ca, cert, key, host string) (*tls.Config, error) {
	ca = strings.TrimSpace(ca)
	cert = strings.TrimSpace(cert)
	key = strings.TrimSpace(key)
	if ca == "" && cert == "" && key == "" {
		return nil, nil
	}
	if (cert == "") != (key == "") {
		return nil, errors.New("postgresql tls requires both tlsCert and tlsKey for client authentication")
	}

	cfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: host,
	}

	if ca != "" {
		caPEM, err := decodePEMMaterial(ca)
		if err != nil {
			return nil, fmt.Errorf("invalid postgresql tlsCa: %w", err)
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(caPEM) {
			return nil, errors.New("invalid postgresql tlsCa: no valid PEM certificates found")
		}
		cfg.RootCAs = roots
	}

	if cert != "" && key != "" {
		certPEM, err := decodePEMMaterial(cert)
		if err != nil {
			return nil, fmt.Errorf("invalid postgresql tlsCert: %w", err)
		}
		keyPEM, err := decodePEMMaterial(key)
		if err != nil {
			return nil, fmt.Errorf("invalid postgresql tlsKey: %w", err)
		}
		pair, err := tls.X509KeyPair(certPEM, keyPEM)
		if err != nil {
			return nil, fmt.Errorf("invalid postgresql client tls keypair: %w", err)
		}
		cfg.Certificates = []tls.Certificate{pair}
	}

	return cfg, nil
}

func decodePEMMaterial(raw string) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("empty PEM material")
	}
	if strings.Contains(trimmed, "-----BEGIN ") {
		if block, _ := pem.Decode([]byte(trimmed)); block == nil {
			return nil, errors.New("malformed PEM block")
		}
		return []byte(trimmed), nil
	}
	decoded, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(trimmed)
		if err != nil {
			return nil, errors.New("value is neither PEM nor valid base64")
		}
	}
	if block, _ := pem.Decode(decoded); block == nil {
		return nil, errors.New("decoded base64 payload does not contain a PEM block")
	}
	return decoded, nil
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
	}

	poolCfg, timeout, err := BuildPoolConfig(ep)
	if err != nil {
		res.LatencyMs = time.Since(start).Milliseconds()
		res.Error = sanitizeError(err, ep.Password)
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
		return res
	}

	res.Reachable = true
	res.LatencyMs = time.Since(start).Milliseconds()
	res.Details = map[string]string{
		"database":      dbName,
		"serverVersion": serverVersion,
	}
	return res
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
