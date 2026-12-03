package spi

import (
	"fmt"
	"go/token"
	"strings"
)

// ValidateBindings checks the manifest's registration endpoints. The catalog
// scanner separately checks their existence and types in the selected Go build.
func (d Declaration) ValidateBindings(format int) error {
	if err := d.validateBindings(format); err != nil {
		return fmt.Errorf("unit %q: %w", d.ID, err)
	}
	return nil
}

func (d Declaration) validateBindings(format int) error {
	switch format {
	case Format:
		if d.LoadMode != "" {
			return fmt.Errorf("loadMode %q requires manifest format 2", d.LoadMode)
		}
	case NamedFormat:
		switch {
		case d.Load == "" && (d.Settings != "" || d.LoadMode != ""):
			return fmt.Errorf("settings %q and loadMode %q require a load symbol", d.Settings, d.LoadMode)
		case d.Load != "" && d.Settings == "":
			return fmt.Errorf("load %q requires a settings selector", d.Load)
		case d.Load != "" && d.LoadMode != "context" && d.LoadMode != "section":
			return fmt.Errorf("load %q requires loadMode context or section, got %q", d.Load, d.LoadMode)
		}
	default:
		return fmt.Errorf("unsupported manifest format %d", format)
	}

	inputs := bindingEndpoints{format: format}
	outputs := bindingEndpoints{format: format}
	if d.UnitSink != "" {
		if err := inputs.add("unitSink", "", 0, d.UnitSink); err != nil {
			return err
		}
	}
	if d.Settings != "" {
		if err := inputs.add("settings", "", 0, d.Settings); err != nil {
			return err
		}
	}
	for _, cap := range d.Provides {
		if err := outputs.add("provides.from", cap.Name, cap.Version.Major, cap.From); err != nil {
			return err
		}
	}
	for _, need := range d.Requires {
		if err := inputs.add("requires.to", need.Name, need.Range.Major, need.To); err != nil {
			return err
		}
	}
	for _, slot := range d.Contributes {
		if err := inputs.add("contributes.to", slot.Slot, slot.Major, slot.To); err != nil {
			return err
		}
	}
	for _, slot := range d.Accepts {
		if err := inputs.add("accepts.to", slot.Slot, slot.Major, slot.To); err != nil {
			return err
		}
	}
	return nil
}

// One side of Register uses either one whole value or fields of one record.
type bindingEndpoints struct {
	format    int
	root      string
	roles     map[string]string // protocol role to selector
	selectors map[string]string // selector to protocol role
}

func (b *bindingEndpoints) add(role, key string, major uint16, selector string) error {
	if b.format == Format && selector == "" {
		return nil
	}
	if key != "" {
		role = fmt.Sprintf("%s %s@%d", role, key, major)
	}
	if b.format == Format {
		return fmt.Errorf("%s selector %q requires manifest format 2", role, selector)
	}
	if selector == "" {
		return fmt.Errorf("%s requires a selector", role)
	}
	root, field, record := strings.Cut(selector, ".")
	if !token.IsIdentifier(root) || root == "_" || record && (!token.IsIdentifier(field) || !token.IsExported(field)) {
		return fmt.Errorf("%s invalid selector %q, want an identifier or identifier.ExportedField", role, selector)
	}
	if b.root == "" {
		b.root = root
		b.roles = make(map[string]string)
		b.selectors = make(map[string]string)
	}
	if prior, ok := b.roles[role]; ok {
		return fmt.Errorf("%s bound more than once, to %q and %q", role, prior, selector)
	}
	if prior, ok := b.selectors[selector]; ok {
		return fmt.Errorf("%s selector %q already bound by %s", role, selector, prior)
	}
	if root != b.root {
		return fmt.Errorf("%s selector %q uses root %q, expected %q", role, selector, root, b.root)
	}
	if _, whole := b.selectors[root]; (whole || !record) && len(b.selectors) != 0 {
		return fmt.Errorf("%s selector %q mixes a whole value and fields of %q", role, selector, root)
	}
	b.roles[role] = selector
	b.selectors[selector] = role
	return nil
}
