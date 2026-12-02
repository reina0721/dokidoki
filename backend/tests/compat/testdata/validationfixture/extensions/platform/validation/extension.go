package validation

import (
	native "github.com/reina0721/dokidoki/backend/extensions/platform/validation"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/validationfixture/extensions/system/testports"
)

func NewRules() *native.Rules                               { return native.NewRules() }
func Register(r *native.Rules) (testports.Validator, error) { return native.Register(r) }
