package deployment

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"strconv"
	"time"
)

func Read(s config.Section) (config.Values, map[string]string, error) {
	values := config.Values{}
	fields := map[string]string{}
	if v, ok := s.Lookup("PREVIOUS_CONNECTION_HOST"); ok {
		values["MONGODB_CLUSTER_HOST"] = v
	}
	fields["MONGODB_CLUSTER_HOST"] = "PREVIOUS_CONNECTION_HOST"
	if v, ok := s.Lookup("PREVIOUS_CONNECTION_PROTOCOL"); ok {
		values["MONGODB_PROTOCOL"] = v
	}
	fields["MONGODB_PROTOCOL"] = "PREVIOUS_CONNECTION_PROTOCOL"
	entries := []struct {
		key, native string
		equal       func(string, string) bool
	}{{"DATABASE_MAX_POOL_SIZE", "MONGODB_MAX_POOL_SIZE", samePoolSize}, {"DATABASE_NAME", "MONGODB_NAME", nil}, {"DATABASE_PASSWORD", "MONGODB_PASSWORD", nil}, {"DATABASE_TIMEOUT", "MONGODB_TIMEOUT", sameTimeout}, {"DATABASE_TLS_CA_BASE64", "MONGODB_TLS_CA_BASE64", nil}, {"DATABASE_TLS_CERT_BASE64", "MONGODB_TLS_CERT_BASE64", nil}, {"DATABASE_TLS_KEY_BASE64", "MONGODB_TLS_KEY_BASE64", nil}, {"DATABASE_URI", "MONGODB_URI", nil}, {"DATABASE_USERNAME", "MONGODB_USERNAME", nil}}
	modern := false
	for _, entry := range entries {
		if _, ok := s.Lookup(entry.key); ok {
			modern = true
			break
		}
	}
	for _, entry := range entries {
		previous := "PREVIOUS_" + entry.key
		v, source, ok, err := config.Alias(s, entry.key, previous, entry.equal)
		if err != nil {
			return nil, nil, err
		}
		if ok {
			values[entry.native] = v
		} else if !modern {
			source = previous
		}
		fields[entry.native] = source
	}
	return values, fields, nil
}

func samePoolSize(a, b string) bool {
	if a == "" {
		a = "100"
	}
	if b == "" {
		b = "100"
	}
	x, e := strconv.ParseUint(a, 10, 64)
	y, f := strconv.ParseUint(b, 10, 64)
	return e == nil && f == nil && x == y
}
func sameTimeout(a, b string) bool {
	if a == "" {
		a = "8s"
	}
	if b == "" {
		b = "8s"
	}
	x, e := time.ParseDuration(a)
	y, f := time.ParseDuration(b)
	return e == nil && f == nil && x == y
}
