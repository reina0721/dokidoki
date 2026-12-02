package favorites

import "github.com/reina0721/dokidoki/backend/tests/compat/testdata/composition/state"

func FixtureSetups(out SetupSink, indexes Indexes) error {
	if state.Mode == "without-favorites-setup" {
		return nil
	}
	return RegisterSetups(out, indexes)
}
