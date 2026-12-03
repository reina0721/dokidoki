package accounts

import (
	"reflect"
	"testing"
)

type capturedRule struct{ r Rule }

func (c *capturedRule) AddRule(r Rule) error { c.r = r; return nil }
func TestIdentifierRegistration(t *testing.T) {
	var c capturedRule
	err := RegisterIdentifier(&c)
	if err != nil || c.r.ID != "uid" || !c.r.Valid(reflect.ValueOf(1.0)) || c.r.Valid(reflect.ValueOf(0.0)) {
		t.Fatal("incorrect account DTO rule", err)
	}
}

// The original embedding signature remains available to callers with default sources.
var _ func(RegistrationDependencies) (Registration, error) = RegisterRegistration
