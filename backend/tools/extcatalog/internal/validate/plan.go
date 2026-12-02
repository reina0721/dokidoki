package validate

import (
	"fmt"
	"maps"
	"path"
	"reflect"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/internal/scan"
)

type Unit struct {
	Declaration      spi.Declaration
	Import           string
	Register         scan.Function
	Sink             bool
	ScopedConfig     bool
	DependencyFields []scan.Field
}

type Plan struct {
	Profile    spi.Profile
	Manifests  []spi.Manifest
	Units      map[string]Unit
	Resolution assemble.Resolution
	Diagnostic string
}

// PlanFor evaluates only metadata and signatures; leaf code never runs in the tool.
func PlanFor(input scan.Inputs, region scan.Region) (Plan, error) {
	p := Plan{Profile: input.Profile, Units: map[string]Unit{}}
	selected := map[string]bool{}
	for _, id := range input.Profile.Selected {
		selected[id] = true
	}
	var available []spi.Manifest
	var sourceOwner string
	for _, leaf := range input.Leaves {
		if !region.Active[leaf.Build] {
			continue
		}
		symbols := map[string]scan.Function{}
		files := map[string]string{}
		records := map[string][]scan.Field{}
		for _, src := range leaf.Sources {
			if !region.Active[src.When] {
				continue
			}
			dir := path.Dir(src.File)
			for _, name := range src.Names {
				key := dir + "/" + name
				if old, ok := files[key]; ok {
					return p, fmt.Errorf("duplicate active symbol %s in %s and %s", name, old, src.File)
				}
				files[key] = src.File
			}
			maps.Copy(records, src.Records)
			if dir == leaf.Path {
				maps.Copy(symbols, src.Functions)
			}
		}
		m := leaf.Manifest
		available = append(available, m)
		m.Units = nil
		for _, d := range leaf.Manifest.Units {
			if !selected[d.ID] {
				continue
			}
			m.Units = append(m.Units, d)
			register, ok := symbols[d.Register]
			mismatch := func(detail string) {
				if p.Diagnostic == "" {
					p.Diagnostic = fmt.Sprintf("unit %s: %s", d.ID, detail)
				}
			}
			if !ok {
				mismatch("missing registration symbol " + d.Register)
				continue
			}
			expected := len(d.Requires) + len(d.Contributes) + len(d.Accepts)
			if d.ConfigSource != "" {
				source, ok := symbols[d.ConfigSource]
				if sourceOwner != "" {
					mismatch("configuration source is also selected from " + sourceOwner)
				}
				sourceOwner = d.ID
				if !ok || len(source.Params) != 2 || len(source.Results) != 2 || source.Params[0].Code != scan.Alias("context")+".Context" || source.Params[1].Code != "[]string" || source.Results[0].Code != "map[string]string" || source.Results[1].Code != "error" {
					mismatch("invalid shared configuration source " + d.ConfigSource)
				}
			}
			for _, slot := range d.Accepts {
				factory, ok := symbols[slot.Factory]
				if !ok || slot.Method == "" || slot.Identity == "" || len(factory.Params) != 0 || len(factory.Results) != 1 {
					mismatch("missing or invalid typed receiver factory for " + slot.Slot)
				}
			}
			scoped := false
			if d.Load != "" {
				expected++
				loader, ok := symbols[d.Load]
				section := reflect.TypeFor[configport.Section]()
				scoped = len(loader.Params) == 2 && loader.Params[1].Code == scan.Alias(section.PkgPath())+"."+section.Name()
				if !ok || len(loader.Params) == 0 || loader.Params[0].Code != scan.Alias("context")+".Context" || (len(loader.Params) != 1 && !scoped) || len(loader.Results) != 2 || loader.Results[1].Code != "error" {
					mismatch("missing or invalid configuration loader " + d.Load)
				}
			}
			var fields []scan.Field
			if len(d.Requires) > 1 && len(register.Params) > 0 {
				last := register.Params[len(register.Params)-1]
				candidate := records[strings.TrimPrefix(last.Code, "*")]
				grouped := expected - len(d.Requires) + 1
				sinkType := reflect.TypeFor[spi.UnitSink]()
				hasUnitSink := register.Params[0].Code == scan.Alias(sinkType.PkgPath())+"."+sinkType.Name()
				if len(candidate) == len(d.Requires) && (len(register.Params) == grouped || len(register.Params) == grouped+1 && (len(register.Params) != expected || hasUnitSink)) {
					fields = candidate
					expected = grouped
				}
			}
			sink := len(register.Params) == expected+1
			if !sink && len(register.Params) != expected {
				mismatch("register parameters do not match declared inputs")
			}
			if len(register.Results) != len(d.Provides)+1 || register.Results[len(register.Results)-1].Code != "error" {
				mismatch("register results do not match declared capabilities and final error")
			}
			p.Units[d.ID] = Unit{Declaration: d, Import: leaf.Import, Register: register, Sink: sink, ScopedConfig: scoped, DependencyFields: fields}
		}
		if len(m.Units) > 0 {
			p.Manifests = append(p.Manifests, m)
		}
	}
	if _, e := assemble.Resolve(spi.Profile{ID: input.Profile.ID, Format: input.Profile.Format}, available); e != nil {
		return p, e
	}
	resolved, e := assemble.Resolve(input.Profile, available)
	if e != nil {
		p.Diagnostic = strings.TrimPrefix(e.Error(), fmt.Sprintf("profile %q: ", input.Profile.ID))
	}
	p.Resolution = resolved
	return p, nil
}
