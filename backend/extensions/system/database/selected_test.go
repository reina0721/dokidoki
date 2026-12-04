package database

import (
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

type section struct {
	values map[string]string
	keys   []string
}

func (s *section) Lookup(k string) (string, bool) {
	s.keys = append(s.keys, k)
	v, ok := s.values[k]
	return v, ok
}

func TestLoadUsesOnlyDeclaredFieldsAndPreservesConfig(t *testing.T) {
	var manifest spi.Manifest
	if err := manifestfile.Read("extension.json", &manifest); err != nil {
		t.Fatal(err)
	}
	pool := slices.IndexFunc(manifest.Units, func(unit spi.Declaration) bool {
		return unit.ID == "system.database.pool"
	})
	if pool < 0 {
		t.Fatal("missing system.database.pool in extension manifest")
	}
	fields := slices.Clone(manifest.Units[pool].Config)
	supplied := &section{values: map[string]string{"DATABASE_NAME": "media", "DATABASE_USERNAME": "reader", "DATABASE_PASSWORD": "fixture-secret", "PREVIOUS_CONNECTION_HOST": "first.invalid:27017,second.invalid:27017"}}
	settings, err := LoadSelected(t.Context(), supplied)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(fields)
	slices.Sort(supplied.keys)
	supplied.keys = slices.Compact(supplied.keys)
	if !slices.Equal(fields, supplied.keys) {
		t.Fatal("configuration declarations differ from reads", supplied.keys)
	}
	cfg := settings.parameters
	if cfg.URI != "mongodb://first.invalid:27017,second.invalid:27017/" || cfg.Password != "fixture-secret" || cfg.Name != "media" || cfg.Timeout != 8*time.Second || cfg.MaxPoolSize != 100 || cfg.AppName != "DokiDoki" {
		t.Fatal("cluster defaults changed")
	}
	for _, tt := range []struct{ field, value string }{
		{"DATABASE_NAME", ""}, {"PREVIOUS_CONNECTION_PROTOCOL", "unknown"}, {"PREVIOUS_CONNECTION_HOST", "unsafe@host"}, {"DATABASE_MAX_POOL_SIZE", "4294967296"}, {"DATABASE_TIMEOUT", "0s"}, {"DATABASE_TLS_KEY_BASE64", "bad"}, {"DATABASE_TIMEOUT", "fixture-secret"},
	} {
		values := maps.Clone(supplied.values)
		values[tt.field] = tt.value
		if _, err = LoadSelected(t.Context(), &section{values: values}); err == nil || strings.Contains(err.Error(), "fixture-secret") {
			t.Fatal("unrejected or unsafe configuration", tt.field, err)
		}
	}
	supplied.values["DATABASE_URI"] = "mongodb://127.0.0.1/"
	direct, err := LoadSelected(t.Context(), supplied)
	if err != nil || direct.parameters.URI != "mongodb://127.0.0.1/" || direct.parameters.Username != "" || direct.parameters.Password != "" {
		t.Fatal("explicit URI credential precedence", err)
	}
}

func TestSelectedSettingsKeepDeploymentFieldsPrivate(t *testing.T) {
	for _, field := range reflect.VisibleFields(reflect.TypeFor[Settings]()) {
		if field.IsExported() || field.Tag.Get("env") != "" {
			t.Errorf("database settings expose field %s", field.Name)
		}
	}
	for _, field := range reflect.VisibleFields(reflect.TypeOf(Settings{}.parameters)) {
		if field.Tag.Get("env") != "" {
			t.Errorf("deployment key leaked through pool parameter %s", field.Name)
		}
	}
}
