package history

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/composition/state"
)

func FixtureHTTP(out transport.Routes, database Database, docs Documents, accounts Accounts, profiles Profiles, videos Videos, validator Validator, cookies Cookies, codec JSON, observer telemetry.Observer, policy admission.Policy, keys StableKeys, source clock.Source) error {
	if state.Mode == "without-history" {
		return nil
	}
	return BindSourcesHTTP(out, database, docs, accounts, profiles, videos, validator, cookies, codec, observer, policy, keys, source)
}
