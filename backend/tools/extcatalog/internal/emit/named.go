package emit

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/internal/scan"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/internal/validate"
)

// A receiver can have no selected contributors. Keep its full method contract
// type-checked even then, without obtaining a receiver during discovery or Build.
func (w *writer) receiverSignatures() {
	started := false
	for _, key := range slices.Sorted(maps.Keys(w.collections)) {
		c := w.collections[key]
		if c.namedFactory == "" {
			continue
		}
		if !started {
			w.line("func checkReceiver[T any](_ func(T) error, _ func(T) string, _ ...func(string,T) error) {}")
			w.line("func checkReceiverSignatures() {")
			started = true
		}
		// Use the factory expression itself. An addressable local would make
		// pointer-receiver methods appear available on a value result.
		receiver := c.namedFactory + "()."
		methods := []string{receiver + c.slot.Method, receiver + c.slot.Identity}
		if c.slot.OwnedMethod != "" {
			methods = append(methods, receiver+c.slot.OwnedMethod)
		}
		w.line("checkReceiver(%s)", strings.Join(methods, ","))
	}
	if started {
		w.line("}")
	}
}

func outputType(unit validate.Unit, index int) scan.Type {
	if unit.Named == nil {
		return unit.Register.Results[index]
	}
	return unit.Named.Outputs[unit.Declaration.Provides[index].From].Type
}

func (w *writer) contributionView(slot spi.Contribution, owner string) string {
	c := w.collections[fmt.Sprintf("%s@%d", slot.Slot, slot.Major)]
	if c.slot.OwnedMethod != "" {
		return fmt.Sprintf("%sView(s,%q,%s().%s,%s().%s)", c.local, owner, c.local, c.slot.OwnedMethod, c.local, c.slot.Identity)
	}
	return fmt.Sprintf("%sView(s,%s().%s,%s().%s)", c.local, c.local, c.slot.Method, c.local, c.slot.Identity)
}

// Only v1 providers have positional results. A v2 consumer reads each value
// through its capability key and assigns it to its validated Go endpoint.
func (w *writer) namedCall(plan validate.Plan, unit validate.Unit, leaf string) error {
	d, named := unit.Declaration, unit.Named
	receiver := "args"
	if named.Input.Code != "" {
		typ := w.ref(named.Input)
		w.line("var args %s", typ)
		if strings.HasPrefix(typ, "*") {
			for _, target := range named.Inputs {
				if target.Field != "" {
					w.line("args = new(%s)", strings.TrimPrefix(typ, "*"))
					break
				}
			}
		}
	} else {
		receiver = ""
	}
	target := func(selector string) string {
		field := named.Inputs[selector].Field
		if field != "" {
			return receiver + "." + field
		}
		return receiver
	}
	if d.UnitSink != "" {
		w.line("%s = s", target(d.UnitSink))
	}
	if d.Settings != "" {
		w.line("%s = cfg", target(d.Settings))
	}
	for _, slot := range d.Contributes {
		w.line("%s = %s", target(slot.To), w.contributionView(slot, d.ID))
	}
	for _, slot := range d.Accepts {
		c := w.collections[fmt.Sprintf("%s@%d", slot.Slot, slot.Major)]
		w.line("%s = %s()", target(slot.To), c.local)
	}
	declaredErr := false
	for _, need := range d.Requires {
		key := fmt.Sprintf("%s@%d", need.Name, need.Range.Major)
		owner := plan.Resolution.Providers[d.ID][key]
		if owner == "" {
			continue // Optional unselected inputs retain their field's typed zero.
		}
		provider := plan.Units[owner]
		index := slices.IndexFunc(provider.Declaration.Provides, func(cap spi.Capability) bool {
			return cap.Name == need.Name && cap.Version.Major == need.Range.Major
		})
		if index < 0 {
			return fmt.Errorf("unit %s: %s has no provider output for %s", d.ID, need.To, key)
		}
		if !declaredErr {
			w.line("var err error")
			declaredErr = true
		}
		w.line("%s, err = assemble.Require[%s](s,%q,%d)", target(need.To), w.ref(outputType(provider, index)), need.Name, need.Range.Major)
		w.line("if err != nil { return err }")
	}
	call := fmt.Sprintf("%s.%s(%s)", leaf, d.Register, receiver)
	if len(d.Provides) == 0 {
		w.line("return %s", call)
		return nil
	}
	w.line("result, err := %s", call)
	w.line("if err != nil { return err }")
	for _, cap := range d.Provides {
		value := "result"
		if field := named.Outputs[cap.From].Field; field != "" {
			value += "." + field
		}
		w.line("if err := assemble.Provide(s,%q,%d,%s); err != nil { return err }", cap.Name, cap.Version.Major, value)
	}
	w.line("return nil")
	return nil
}
