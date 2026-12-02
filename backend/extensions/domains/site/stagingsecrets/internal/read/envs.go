package read

import (
	"context"
	"encoding/json"
)

// Staging reads the configured JSON object. Returned errors are suitable for the
// console and never contain SDK errors, credentials, or contents of the secret.
func (s *Secrets) Staging(ctx context.Context) (map[string]json.RawMessage, error) {
	if err := s.Availability(); err != nil {
		return nil, err
	}
	if s.name == "" {
		return nil, missingName
	}
	raw, present, err := s.client.GetString(ctx, s.name)
	if err != nil {
		return nil, upstreamFailure(err)
	}
	var values map[string]json.RawMessage
	if !present || json.Unmarshal([]byte(raw), &values) != nil || values == nil {
		return nil, invalidJSON
	}
	return values, nil
}
