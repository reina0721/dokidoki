package favorites

import "github.com/reina0721/dokidoki/backend/tests/compat/testdata/composition/state"

func FixtureSetups(in SetupInputs) error {
	if state.Mode == "without-favorites-setup" {
		return nil
	}
	return RegisterSetups(in)
}
