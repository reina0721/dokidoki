package nativeidentity_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
)

var _ func(transport.Routes, profiles.Database, profiles.Documents, profiles.Accounts, profiles.Bootstrap, profiles.Blocking, profiles.Following, profiles.AccountProjection, profiles.InvitationProjection, profiles.Decisions, profiles.Cookies, profiles.JSON, api.Names) error = profiles.RegisterHTTP

func TestProfileEmbedding(t *testing.T) {
	capture := profileRoutes{}
	if err := profiles.RegisterHTTP(capture, nil, nil, nil, nil, nil, nil, nil, nil, nativeGuard{}, nil, nil, nil); err != nil || len(capture) != 14 {
		t.Fatalf("profile route registration: %v, %v", capture, err)
	}
}

type profileRoutes map[string]bool

func (p profileRoutes) AddRoute(r transport.Route) error {
	p[r.ID] = true
	return nil
}
