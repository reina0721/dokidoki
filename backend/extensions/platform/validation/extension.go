package validation

import "github.com/reina0721/dokidoki/backend/extensions/platform/validation/internal/binding"

type Validator interface {
	ValidDTO(any, ...string) bool
	ValidHexColor(string) bool
}
type Rules = binding.Rules

func NewRules() *Rules                     { return &Rules{} }
func Register(r *Rules) (Validator, error) { return binding.Bind(r) }
