package config

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/system/config/internal/section"
	"github.com/reina0721/dokidoki/backend/extensions/system/config/internal/source"
)

// Source samples the environment once and returns only the selected owners' keys.
func Source(ctx context.Context, keys []string) (map[string]string, error) {
	values, err := source.Read(ctx)
	if err != nil {
		return nil, err
	}
	return section.Select(values, keys), nil
}

func Register() error { return nil }
