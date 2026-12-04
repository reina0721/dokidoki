package serverfull

import (
	"context"
	"encoding/json"
	"maps"
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/internal/deployment"
)

// Configuration supplies the historical single-resource deployment only when
// the original reader and console route are selected together. New readers
// receive their own declared configuration. The source is sampled exactly once.
func Configuration(c assemble.Catalog, source assemble.LoadConfig) assemble.LoadConfig {
	if source == nil {
		source = c.Source
		if source == nil && c.NewBindings != nil {
			c.NewBindings(&c)
			source = c.Source
		}
		if source == nil {
			return nil
		}
	}
	site := slices.Contains(c.Profile.Selected, "domains.stagingsecrets.http") &&
		slices.Contains(c.Profile.Selected, "integrations.secretreader.read")
	return func(ctx context.Context, keys []string) (map[string]string, error) {
		values, err := source(ctx, keys)
		if err != nil {
			return nil, err
		}
		values = maps.Clone(values)
		for _, slot := range []string{"PREVIOUS_RESOURCE_BINDINGS", "PREVIOUS_RESOURCE_BINDINGS_FALLBACK"} {
			raw, found := values[slot]
			if !found {
				continue
			}
			if !site {
				delete(values, slot)
				continue
			}
			data, err := json.Marshal(map[string]string{"console.staging-backend": raw})
			if err != nil {
				return nil, err
			}
			values[slot] = string(data)
		}
		return values, nil
	}
}

// Select projects a supplied physical environment for the complete site.
func Select(c assemble.Catalog, values map[string]string) assemble.LoadConfig {
	return Configuration(c, func(_ context.Context, keys []string) (map[string]string, error) {
		return deployment.Select(values, keys), nil
	})
}
