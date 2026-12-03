package read

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
)

// This logical resource is part of the staging reader's public provider contract.
const stagingBackend secrets.Resource = "console.staging-backend"

// Staging returns a configured object or a classified failure. Provider
// errors, credentials and object contents stay out of failures.
func (s *Secrets) Staging(ctx context.Context) (map[string]json.RawMessage, error) {
	if err := s.Availability(); err != nil {
		return nil, err
	}
	text, err := s.client.ReadResource(ctx, stagingBackend)
	if err != nil {
		return nil, upstreamFailure(err)
	}
	if text.State == secrets.Unbound {
		return nil, MissingName
	}
	var values map[string]json.RawMessage
	if text.State != secrets.Present || json.Unmarshal([]byte(text.Value), &values) != nil || values == nil {
		return nil, InvalidJSON
	}
	return values, nil
}
