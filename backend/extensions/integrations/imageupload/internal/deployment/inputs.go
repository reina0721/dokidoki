package deployment

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

func Read(s config.Section) (config.Values, map[string]string, error) {
	values := config.Values{}
	fields := map[string]string{}
	for _, k := range []string{"IMAGE_SIGNING_DEPENDENCY_POLICY"} {
		if v, ok := s.Lookup(k); ok {
			values[k] = v
		}
	}
	if v, ok := s.Lookup("PREVIOUS_IMAGE_SIGNING_DEPENDENCY_POLICY"); ok {
		values["DEPENDENCY_CFIMAGES_POLICY"] = v
	}
	fields["DEPENDENCY_CFIMAGES_POLICY"] = "PREVIOUS_IMAGE_SIGNING_DEPENDENCY_POLICY"
	entries := []struct {
		key, native string
		equal       func(string, string) bool
	}{{"IMAGE_UPLOAD_ENDPOINT", "CF_IMAGES_ENDPOINT_URL", nil}, {"IMAGE_UPLOAD_BEARER_TOKEN", "CF_IMAGES_TOKEN", nil}}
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
