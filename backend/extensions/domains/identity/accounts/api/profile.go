package api

import (
	"context"
	"encoding/json"
)

// ProfileSource exports only fields needed by profile reads. Values retain
// numeric precision, explicit null, and omission across the storage boundary.
type ProfileSource interface {
	SelfProfileFacts(context.Context, string, string) ([]map[string]json.RawMessage, error)
	BootstrapProfileFacts(context.Context, int64, string) ([]map[string]json.RawMessage, error)
	PublicProfileFacts(context.Context, int64) (map[string]json.RawMessage, bool, error)
	ReviewProfileSourceV1() string
}
type RoleMembershipSource interface{ RoleMembershipSourceV1() string }
