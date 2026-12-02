package history

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/composition/state"
)

func FixtureHTTP(out transport.Routes, database Database, docs Documents, accounts Accounts, profiles Profiles, videos Videos, validator Validator, cookies Cookies, codec JSON) error {
	if state.Mode == "without-history" {
		return nil
	}
	return RegisterHTTP(out, database, docs, accounts, profiles, videos, validator, cookies, codec)
}
