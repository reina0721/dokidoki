package mmdb

import (
	"context"
	"path/filepath"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const Namespace = "integrations.geoip"

type Settings struct {
	MMDBPath string `json:"mmdb_path"`
}

func SchemaSpec() runtimecfg.SchemaSpec {
	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     Namespace,
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "mmdb_path",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "geoip",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.geoip.mmdb_path",
			},
		},
	}
}

func normalizePath(raw string) string {
	path := strings.TrimSpace(raw)
	if path == "" || strings.ContainsRune(path, '\x00') {
		return ""
	}
	return filepath.Clean(path)
}

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	if s == nil {
		return Settings{}, nil
	}
	raw, _ := s.Lookup("GEOIP_MMDB_PATH")
	path := strings.TrimSpace(raw)
	if path != "" {
		if strings.ContainsRune(path, '\x00') {
			return Settings{}, configport.InvalidField(s, "GEOIP_MMDB_PATH")
		}
		path = filepath.Clean(path)
	}
	return Settings{MMDBPath: path}, ctx.Err()
}
