package pool

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

type Config struct {
	URI         string `env:"MONGODB_URI"`
	Name        string `env:"MONGODB_NAME,notEmpty"`
	Username    string `env:"MONGODB_USERNAME"`
	Password    string `env:"MONGODB_PASSWORD"`
	AppName     string `env:"-"`
	TLS         *tls.Config
	MaxPoolSize uint64        `env:"MONGODB_MAX_POOL_SIZE" envDefault:"100"`
	Timeout     time.Duration `env:"MONGODB_TIMEOUT" envDefault:"8s"`
}

func Parse(ctx context.Context, section configport.Section) (Config, error) {
	if err := ctx.Err(); err != nil {
		return Config{}, err
	}
	values := make(map[string]string)
	for _, name := range []string{"MONGODB_URI", "MONGODB_NAME", "MONGODB_USERNAME", "MONGODB_PASSWORD", "MONGODB_MAX_POOL_SIZE", "MONGODB_TIMEOUT", "MONGODB_PROTOCOL", "MONGODB_CLUSTER_HOST", "MONGODB_TLS_CA_BASE64", "MONGODB_TLS_CERT_BASE64", "MONGODB_TLS_KEY_BASE64"} {
		if v, ok := section.Lookup(name); ok {
			values[name] = v
		}
	}
	type settings struct {
		Config
		Protocol string `env:"MONGODB_PROTOCOL" envDefault:"mongodb"`
	}
	input, err := env.ParseAsWithOptions[settings](env.Options{Environment: values})
	if err != nil {
		if missing, ok := errors.AsType[env.EmptyVarError](err); ok {
			return Config{}, errors.New(missing.Key + " is required")
		}
		if field, ok := errors.AsType[env.ParseError](err); ok {
			return Config{}, &configport.FieldError{Field: field.Name}
		}
		return Config{}, errors.New("invalid environment configuration")
	}
	c := input.Config
	c.AppName = "DokiDoki"
	if c.URI != "" {
		c.Username, c.Password = "", ""
	} else {
		if input.Protocol != "mongodb" && input.Protocol != "mongodb+srv" {
			return Config{}, errors.New("invalid MONGODB_PROTOCOL")
		}
		host := values["MONGODB_CLUSTER_HOST"]
		if host == "" || c.Username == "" || c.Password == "" {
			return Config{}, errors.New("MongoDB cluster host, username and password are required")
		}
		if strings.ContainsAny(host, "@/?#") {
			return Config{}, errors.New("invalid MONGODB_CLUSTER_HOST")
		}
		c.URI = input.Protocol + "://" + host + "/"
	}
	if c.MaxPoolSize == 0 || c.MaxPoolSize > math.MaxUint32 {
		return Config{}, errors.New("invalid MONGODB_MAX_POOL_SIZE")
	}
	if c.Timeout <= 0 {
		return Config{}, errors.New("invalid MONGODB_TIMEOUT")
	}
	c.TLS, err = clientTLS(values["MONGODB_TLS_CA_BASE64"], values["MONGODB_TLS_CERT_BASE64"], values["MONGODB_TLS_KEY_BASE64"])
	if err != nil {
		return Config{}, err
	}
	return c, nil
}

func clientTLS(ca, crt, key string) (*tls.Config, error) {
	if ca == "" && crt == "" && key == "" {
		return nil, nil
	}
	if ca == "" || crt == "" || key == "" {
		return nil, errors.New("MongoDB TLS requires CA, certificate and private key")
	}
	decode := base64.StdEncoding.DecodeString
	caPEM, e1 := decode(ca)
	certPEM, e2 := decode(crt)
	keyPEM, e3 := decode(key)
	if e1 != nil || e2 != nil || e3 != nil {
		return nil, errors.New("invalid MongoDB TLS base64")
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("invalid MongoDB TLS certificate material")
	}
	return &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, Certificates: []tls.Certificate{pair}}, nil
}
