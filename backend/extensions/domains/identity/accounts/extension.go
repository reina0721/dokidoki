package accounts

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
	"reflect"
)

type Rule = struct {
	ID    string
	Valid func(reflect.Value) bool
}
type Rules interface{ AddRule(Rule) error }

func RegisterIdentifier(out Rules) error { return out.AddRule(Rule{ID: "uid", Valid: identifier.UID}) }
