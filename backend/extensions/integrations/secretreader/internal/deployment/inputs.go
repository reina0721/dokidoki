package deployment

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

func Read(s config.Section) (config.Values, map[string]string, error) {
	values := config.Values{}
	fields := map[string]string{}
	for _, k := range []string{"SERVER_ENV", "SECRET_READ_DEPENDENCY_POLICY"} {
		if v, ok := s.Lookup(k); ok {
			values[k] = v
		}
	}
	if v, ok := s.Lookup("PREVIOUS_SECRET_READ_DEPENDENCY_POLICY"); ok {
		values["DEPENDENCY_AWSSECRETS_POLICY"] = v
	}
	fields["DEPENDENCY_AWSSECRETS_POLICY"] = "PREVIOUS_SECRET_READ_DEPENDENCY_POLICY"
	entries := []struct {
		key, native string
		equal       func(string, string) bool
	}{{"SECRET_LOCATION", "AWS_SECRET_REGION", nil}, {"SECRET_ACCESS_ID", "AWS_SECRET_ACCESS_KEY", nil}, {"SECRET_ACCESS_KEY", "AWS_SECRET_ACCESS_SECRET", nil}}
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
