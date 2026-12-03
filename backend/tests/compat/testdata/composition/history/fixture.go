package history

import "github.com/reina0721/dokidoki/backend/tests/compat/testdata/composition/state"

func FixtureHTTP(in MergeInputs) error {
	if state.Mode == "without-history" {
		return nil
	}
	return RegisterMerge(in)
}
