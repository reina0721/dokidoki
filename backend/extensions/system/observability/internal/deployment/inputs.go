package deployment

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

func Read(s config.Section) (config.Values, map[string]string, error) {
	values := config.Values{}
	fields := map[string]string{}
	for _, k := range []string{"TELEMETRY_TRACE_SAMPLE_RATIO", "TELEMETRY_TRUSTED_PEERS", "TELEMETRY_TRACE_ORIGINS"} {
		if v, ok := s.Lookup(k); ok {
			values[k] = v
		}
	}
	entries := []struct {
		key, native string
		equal       func(string, string) bool
	}{{"TELEMETRY_TRACE_ENDPOINT", "TELEMETRY_ZIPKIN_URL", nil}}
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
