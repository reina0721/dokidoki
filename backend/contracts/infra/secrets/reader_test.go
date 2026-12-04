package secrets_test

import (
	"encoding/json"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
)

func TestResourceReadStatesNeverSerializeTheirText(t *testing.T) {
	for state, want := range map[secrets.State]string{secrets.Unbound: `{"State":0}`, secrets.Absent: `{"State":1}`, secrets.Present: `{"State":2}`} {
		raw, err := json.Marshal(secrets.Text{State: state, Value: "sensitive test value"})
		if err != nil || string(raw) != want {
			t.Fatalf("state %d: %q, %v", state, raw, err)
		}
	}
}

type bindingInputs map[string]string

func (m bindingInputs) Lookup(k string) (string, bool) { v, ok := m[k]; return v, ok }
func TestResourceBindingsRejectAmbiguousValuesWithoutDisclosingThem(t *testing.T) {
	const field = "SECRET_RESOURCE_BINDINGS"
	for _, bad := range []string{"", "null", "[]", `{"x":"first","x":"private-value"}`, `{"x":5}`, `{"x":null}`, `{"x":{}}`, `{"":"x"}`, `{}{}`} {
		if _, e := secrets.LoadBindings(bindingInputs{field: bad}); e == nil || e.Error() != "invalid configuration field "+field {
			t.Fatal("invalid map accepted or disclosed data", e)
		}
	}
	m, e := secrets.LoadBindings(bindingInputs{field: `{"empty":"","x":" second "}`})
	if e != nil || m["x"] != " second " {
		t.Fatal(e)
	}
	if _, ok := m["empty"]; !ok {
		t.Fatal("explicit empty selector lost")
	}
	if _, ok := m["missing"]; ok {
		t.Fatal("invented missing selector")
	}
	copy := m.Clone()
	m["x"] = "changed"
	if copy["x"] != " second " {
		t.Fatal("mutable resource map")
	}
}
