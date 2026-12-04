package deployment

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

func Read(s config.Section) (config.Values, map[string]string, error) {
	values := config.Values{}
	fields := map[string]string{}
	for _, k := range []string{"VIDEO_UPLOAD_DEPENDENCY_POLICY"} {
		if v, ok := s.Lookup(k); ok {
			values[k] = v
		}
	}
	if v, ok := s.Lookup("PREVIOUS_VIDEO_UPLOAD_DEPENDENCY_POLICY"); ok {
		values["DEPENDENCY_CFSTREAM_POLICY"] = v
	}
	fields["DEPENDENCY_CFSTREAM_POLICY"] = "PREVIOUS_VIDEO_UPLOAD_DEPENDENCY_POLICY"
	entries := []struct {
		key, native string
		equal       func(string, string) bool
	}{{"VIDEO_UPLOAD_ENDPOINT", "CF_STREAM_TUS_ENDPOINT_URL", nil}, {"VIDEO_UPLOAD_BEARER_TOKEN", "CF_STREAM_TOKEN", nil}}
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
