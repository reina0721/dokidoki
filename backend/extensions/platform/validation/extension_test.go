package validation

import (
	"reflect"
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/platform/validation/api"
)

func TestLoadZeroConfig(t *testing.T) {
	cfg, err := Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	if cfg.ObserveBudget != 0 {
		t.Fatalf("ObserveBudget = %v, want 0", cfg.ObserveBudget)
	}
	v, err := Bind(ValidationInputs{Settings: cfg, Rules: NewRules()})
	if err != nil || v == nil {
		t.Fatalf("Bind zero-config = (%v, %v)", v, err)
	}
}

func TestRuleAndDTOInstancesAreIndependent(t *testing.T) {
	type input struct {
		Value    string `validate:"example"`
		Required string `validate:"required"`
	}
	for _, allow := range []bool{true, false} {
		r := NewRules()
		rule := api.Rule{ID: "example", Valid: func(reflect.Value) bool { return allow }}
		if r.RuleID(rule) != "example" {
			t.Fatal("identity")
		}
		if err := r.AddRule(rule); err != nil {
			t.Fatal(err)
		}
		v, err := Register(r)
		if err != nil {
			t.Fatal(err)
		}
		if v.ValidDTO(input{}) || v.ValidDTO(input{}, "Value") != allow {
			t.Fatal("wrong whole/partial validation")
		}
	}
}
