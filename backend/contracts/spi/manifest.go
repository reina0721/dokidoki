// Package spi defines versioned, transport-independent extension declarations.
package spi

const Format = 1

type Manifest struct {
	Format  int           `json:"format"`
	ID      string        `json:"id"`
	Version Version       `json:"version"`
	SPI     Span          `json:"spi"`
	Units   []Declaration `json:"units"`
}

type Profile struct {
	Format    int               `json:"format"`
	ID        string            `json:"id"`
	Selected  []string          `json:"selected"`
	Providers map[string]string `json:"providers,omitempty"`
}

type Declaration struct {
	ID              string         `json:"id"`
	Register        string         `json:"register"`
	Load            string         `json:"load,omitempty"`
	ConfigSource    string         `json:"configSource,omitempty"`
	Provides        []Capability   `json:"provides,omitempty"`
	Requires        []Need         `json:"requires,omitempty"`
	Contributes     []Contribution `json:"contributes,omitempty"`
	Accepts         []Contribution `json:"accepts,omitempty"`
	After           []string       `json:"after,omitempty"`
	AfterIfSelected []string       `json:"afterIfSelected,omitempty"`
	Config          []string       `json:"config,omitempty"`
}

type Capability struct {
	Name    string  `json:"name"`
	Version Version `json:"version"`
}

type Need struct {
	Name     string `json:"name"`
	Range    Span   `json:"range"`
	Optional bool   `json:"optional,omitempty"`
	Fallback string `json:"fallback,omitempty"`
}

// Contribution names a versioned collection slot. IDs, when declared, are
// the exact local item IDs expected from this contributor.
type Contribution struct {
	Slot  string   `json:"slot"`
	Major uint16   `json:"major"`
	IDs   []string `json:"ids,omitempty"`
	// AfterContributors on the accepting unit delays its lifecycle until all
	// selected contributors are ready. Passive preparations leave it false.
	AfterContributors bool `json:"afterContributors,omitempty"`
	// Factory constructs the receiver at binding time. Method accepts its
	// typed items and Identity extracts an item's stable submission ID.
	Factory  string `json:"factory,omitempty"`
	Method   string `json:"method,omitempty"`
	Identity string `json:"identity,omitempty"`
	// OwnedMethod optionally receives the submitting unit ID before the item.
	// Method remains the operation exposed to the contributor.
	OwnedMethod string `json:"ownedMethod,omitempty"`
}
