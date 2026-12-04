package deployment

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

func Read(s config.Section) (config.Values, map[string]string, error) {
	values := config.Values{}
	fields := map[string]string{}
	for _, key := range []string{"MAINTENANCE_MODE", "MAINTENANCE_REPORT", "MAINTENANCE_REPAIR"} {
		v, field, ok, err := config.Alias(s, key, "PREVIOUS_"+key, nil)
		if err != nil {
			return nil, nil, err
		}
		if ok {
			values[key] = v
			fields[key] = field
		}
	}
	return values, fields, nil
}
