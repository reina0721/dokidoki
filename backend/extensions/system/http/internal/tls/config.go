package tls

import (
	"context"
	"crypto/tls"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

const (
	DefaultProdPreStopDelay = 2 * time.Second
	DefaultDrainTimeout     = 15 * time.Second
)

type Settings struct {
	Address, TLSMode string
	Certificate      *tls.Certificate
	PreStopDelay     time.Duration
	DrainTimeout     time.Duration
}

func Load(ctx context.Context, section config.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	value := func(key, fallback string) string {
		if v, ok := section.Lookup(key); ok && v != "" {
			return v
		}
		return fallback
	}
	environment := value("SERVER_ENV", "dev")
	mode := value("SERVER_TLS_MODE", "direct")
	port, err := strconv.ParseInt(value("SERVER_PORT", "30000"), 10, 32)
	if err != nil || port < 1 || port > 65535 {
		return Settings{}, &config.FieldError{Field: "SERVER_PORT"}
	}
	var preStopDelay time.Duration
	switch strings.ToLower(strings.TrimSpace(environment)) {
	case "", "dev", "development", "test", "testing":
		preStopDelay = 0
	default:
		preStopDelay = DefaultProdPreStopDelay
	}
	settings := Settings{
		Address:      net.JoinHostPort(value("SERVER_HOST", ""), strconv.FormatInt(port, 10)),
		TLSMode:      mode,
		PreStopDelay: preStopDelay,
		DrainTimeout: DefaultDrainTimeout,
	}
	if mode != "direct" && mode != "proxy" {
		return Settings{}, &config.FieldError{Field: "SERVER_TLS_MODE"}
	}
	cert, key := value("SSL_CERT", ""), value("SSL_KEY", "")
	if cert != "" || key != "" {
		pair, err := tls.X509KeyPair([]byte(cert), []byte(key))
		if err != nil {
			return Settings{}, &config.FieldError{Field: "SSL_CERT"}
		}
		settings.Certificate = &pair
	}
	if mode == "direct" && environment != "dev" && settings.Certificate == nil {
		return Settings{}, &config.FieldError{Field: "SSL_CERT"}
	}
	return settings, nil
}
