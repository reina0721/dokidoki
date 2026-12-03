package read

import (
	"context"
	"encoding/json"
)

// Staging returns a configured object or a classified failure. Provider
// errors, credentials and object contents stay out of failures.
func (s *Secrets) Staging(ctx context.Context) (map[string]json.RawMessage, error) {
	if err := s.Availability(); err != nil {
		return nil, err
	}
	if s.name == "" {
		return nil, MissingName
	}
	raw, present, err := s.client.GetString(ctx, s.name)
	if err != nil {
		return nil, upstreamFailure(err)
	}
	var values map[string]json.RawMessage
	if !present || json.Unmarshal([]byte(raw), &values) != nil || values == nil {
		return nil, InvalidJSON
	}
	return values, nil
}
