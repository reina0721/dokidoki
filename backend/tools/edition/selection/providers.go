// Package selection loads the reviewed, single-provider changes to a release.
package selection

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
)

type Replacement struct {
	Original    string `json:"original"`
	Replacement string `json:"replacement"`
}

func Load(root string) (map[string]Replacement, error) {
	var manifest struct {
		Format       int                    `json:"format"`
		Replacements map[string]Replacement `json:"replacements"`
	}
	f, err := os.Open(filepath.Join(root, "extensions", "catalog", "serverfull", "provider-replacements.json"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	if err = d.Decode(&manifest); err != nil {
		return nil, err
	}
	if err = d.Decode(new(any)); err != io.EOF {
		return nil, errors.New("trailing provider replacement input")
	}
	if manifest.Format != 1 || len(manifest.Replacements) == 0 {
		return nil, errors.New("invalid provider replacements manifest")
	}
	seen := map[string]bool{}
	for name, pair := range manifest.Replacements {
		if name == "" || pair.Original == "" || pair.Replacement == "" || pair.Original == pair.Replacement || seen[pair.Original] || seen[pair.Replacement] {
			return nil, fmt.Errorf("invalid provider replacement %q", name)
		}
		seen[pair.Original], seen[pair.Replacement] = true, true
	}
	return manifest.Replacements, nil
}

// Apply changes only profiles that select the original provider.
func (r Replacement) Apply(p *spi.Profile) (bool, error) {
	i := slices.Index(p.Selected, r.Original)
	if slices.Contains(p.Selected, r.Replacement) {
		return false, fmt.Errorf("%s already selects %s", p.ID, r.Replacement)
	}
	if i < 0 {
		return false, nil
	}
	if slices.Contains(p.Selected[i+1:], r.Original) {
		return false, fmt.Errorf("%s selects duplicate %s", p.ID, r.Original)
	}
	p.Selected[i] = r.Replacement
	slices.Sort(p.Selected)
	for key, id := range p.Providers {
		if id == r.Original {
			p.Providers[key] = r.Replacement
		}
	}
	return true, nil
}
