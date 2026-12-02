package maintenance

import (
	"context"
	"regexp"
)

// Source names the persisted fields whose exact nonnegative integer bounds belong to the domain.
type Source struct{ Collection, Value, Group string }

type Repair struct {
	ID        string
	Version   int
	Sources   []Source
	Namespace string
	Maximum   int64
	SeedEmpty bool
	Counter   func(context.Context, int64) string
}

var repairID = regexp.MustCompile("^[a-z][a-z0-9]*([.][a-z][a-z0-9]*)+$")
var mongoName = regexp.MustCompile("^[A-Za-z][A-Za-z0-9_-]*$")

func (r Repair) Valid() bool {
	if !repairID.MatchString(r.ID) || r.Version < 1 || len(r.Sources) == 0 || r.Maximum < 1 || !mongoName.MatchString(r.Namespace) || r.Counter == nil {
		return false
	}
	grouped := r.Sources[0].Group != ""
	seen := make(map[string]bool, len(r.Sources))
	for _, s := range r.Sources {
		if !mongoName.MatchString(s.Collection) || !mongoName.MatchString(s.Value) || seen[s.Collection] || grouped != (s.Group != "") || grouped && !mongoName.MatchString(s.Group) {
			return false
		}
		seen[s.Collection] = true
	}
	return true
}

type RepairResult struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
	State   string `json:"state"`
	Checked int64  `json:"checked"`
	Pending int64  `json:"pending"`
	Changed int64  `json:"changed"`
	Invalid int64  `json:"invalid"`
}
