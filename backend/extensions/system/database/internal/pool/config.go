package pool

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"math"
	"reflect"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"go.mongodb.org/mongo-driver/v2/x/mongo/driver/connstring"
)

type Config struct {
	URI, Name, Username, Password, AppName string
	TLS                                    *tls.Config
	MaxPoolSize                            uint64
	Timeout                                time.Duration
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
		URI         string        `env:"MONGODB_URI"`
		Name        string        `env:"MONGODB_NAME,notEmpty"`
		Username    string        `env:"MONGODB_USERNAME"`
		Password    string        `env:"MONGODB_PASSWORD"`
		MaxPoolSize uint64        `env:"MONGODB_MAX_POOL_SIZE" envDefault:"100"`
		Timeout     time.Duration `env:"MONGODB_TIMEOUT" envDefault:"8s"`
		Protocol    string        `env:"MONGODB_PROTOCOL" envDefault:"mongodb"`
	}
	input, err := env.ParseAsWithOptions[settings](env.Options{Environment: values})
	if err != nil {
		if missing, ok := errors.AsType[env.EmptyVarError](err); ok {
			return Config{}, &configport.FieldError{Field: missing.Key}
		}
		if field, ok := errors.AsType[env.ParseError](err); ok {
			if definition, found := reflect.TypeFor[settings]().FieldByName(field.Name); found {
				if key, _, _ := strings.Cut(definition.Tag.Get("env"), ","); key != "" && key != "-" {
					return Config{}, &configport.FieldError{Field: key}
				}
			}
		}
		return Config{}, errors.New("invalid environment configuration")
	}
	c := Config{
		URI: input.URI, Name: input.Name,
		Username: input.Username, Password: input.Password,
		MaxPoolSize: input.MaxPoolSize, Timeout: input.Timeout, AppName: "DokiDoki",
	}
	if c.URI != "" {
		c.Username, c.Password = "", ""
	} else {
		if input.Protocol != "mongodb" && input.Protocol != "mongodb+srv" {
			return Config{}, &configport.FieldError{Field: "MONGODB_PROTOCOL"}
		}
		host := values["MONGODB_CLUSTER_HOST"]
		if host == "" || strings.ContainsAny(host, "@/?#") {
			return Config{}, &configport.FieldError{Field: "MONGODB_CLUSTER_HOST"}
		}
		if c.Username == "" {
			return Config{}, &configport.FieldError{Field: "MONGODB_USERNAME"}
		}
		if c.Password == "" {
			return Config{}, &configport.FieldError{Field: "MONGODB_PASSWORD"}
		}
		c.URI = input.Protocol + "://" + host + "/"
	}
	// SRV parsing resolves DNS. Keep that driver work in resource initialization.
	if !strings.HasPrefix(c.URI, connstring.SchemeMongoDBSRV+"://") {
		if _, err := connstring.ParseAndValidate(c.URI); err != nil {
			return Config{}, c.endpointError()
		}
	}
	if c.MaxPoolSize == 0 || c.MaxPoolSize > math.MaxUint32 {
		return Config{}, &configport.FieldError{Field: "MONGODB_MAX_POOL_SIZE"}
	}
	if _, err := c.initBudget(); err != nil {
		return Config{}, err
	}
	c.TLS, err = clientTLS(values["MONGODB_TLS_CA_BASE64"], values["MONGODB_TLS_CERT_BASE64"], values["MONGODB_TLS_KEY_BASE64"])
	if err != nil {
		return Config{}, err
	}
	return c, nil
}

func (c Config) initBudget() (time.Duration, error) {
	const multiplier = 3
	if c.Timeout <= 0 || c.Timeout > math.MaxInt64/multiplier {
		return 0, &configport.FieldError{Field: "MONGODB_TIMEOUT"}
	}
	return multiplier * c.Timeout, nil
}

func (c Config) endpointError() error {
	if c.Username != "" {
		return &configport.FieldError{Field: "MONGODB_CLUSTER_HOST"}
	}
	return &configport.FieldError{Field: "MONGODB_URI"}
}

func clientTLS(ca, crt, key string) (*tls.Config, error) {
	if ca == "" && crt == "" && key == "" {
		return nil, nil
	}
	decode := func(field, value string) ([]byte, error) {
		if value != "" {
			if decoded, err := base64.StdEncoding.DecodeString(value); err == nil {
				return decoded, nil
			}
		}
		return nil, &configport.FieldError{Field: field}
	}
	caPEM, err := decode("MONGODB_TLS_CA_BASE64", ca)
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		return nil, &configport.FieldError{Field: "MONGODB_TLS_CA_BASE64"}
	}
	certPEM, err := decode("MONGODB_TLS_CERT_BASE64", crt)
	if err != nil {
		return nil, err
	}
	keyPEM, err := decode("MONGODB_TLS_KEY_BASE64", key)
	if err != nil {
		return nil, err
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		// X509KeyPair matches the first certificate in the chain to the private key.
		for block, rest := pem.Decode(certPEM); block != nil; block, rest = pem.Decode(rest) {
			if block.Type == "CERTIFICATE" {
				if _, parseErr := x509.ParseCertificate(block.Bytes); parseErr == nil {
					return nil, &configport.FieldError{Field: "MONGODB_TLS_KEY_BASE64"}
				}
				break
			}
		}
		return nil, &configport.FieldError{Field: "MONGODB_TLS_CERT_BASE64"}
	}
	return &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, Certificates: []tls.Certificate{pair}}, nil
}
