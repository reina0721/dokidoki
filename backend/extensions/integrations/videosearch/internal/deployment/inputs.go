package deployment

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

func Read(s config.Section) (config.Values, map[string]string, error) {
	values := config.Values{}
	fields := map[string]string{}
	for _, k := range []string{"VIDEO_INDEX_DEPENDENCY_POLICY"} {
		if v, ok := s.Lookup(k); ok {
			values[k] = v
		}
	}
	if v, ok := s.Lookup("PREVIOUS_VIDEO_INDEX_DEPENDENCY_POLICY"); ok {
		values["DEPENDENCY_ELASTICVIDEO_POLICY"] = v
	}
	fields["DEPENDENCY_ELASTICVIDEO_POLICY"] = "PREVIOUS_VIDEO_INDEX_DEPENDENCY_POLICY"
	entries := []struct {
		key, native string
		equal       func(string, string) bool
	}{{"VIDEO_SEARCH_ENDPOINTS", "ELASTICSEARCH_CLUSTER_HOST", nil}, {"VIDEO_SEARCH_SHARED_USER", "ELASTICSEARCH_ADMIN_USERNAME", nil}, {"VIDEO_SEARCH_SHARED_PASSWORD", "ELASTICSEARCH_ADMIN_PASSWORD", nil}, {"VIDEO_SEARCH_TARGET", "ELASTICSEARCH_VIDEO_INDEX", nil}, {"VIDEO_SEARCH_READ_USER", "ELASTICSEARCH_READ_USERNAME", nil}, {"VIDEO_SEARCH_READ_PASSWORD", "ELASTICSEARCH_READ_PASSWORD", nil}, {"VIDEO_SEARCH_WRITE_USER", "ELASTICSEARCH_WRITE_USERNAME", nil}, {"VIDEO_SEARCH_WRITE_PASSWORD", "ELASTICSEARCH_WRITE_PASSWORD", nil}}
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
