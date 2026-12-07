package source

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"
)

// bootstrapDocument mirrors the Stalwart-inspired structured Tier 0 bootstrap file.
type bootstrapDocument struct {
	Cluster struct {
		Mode string `toml:"mode" yaml:"mode" json:"mode"`
	} `toml:"cluster" yaml:"cluster" json:"cluster"`
	Config struct {
		MasterKey string   `toml:"master_key" yaml:"master_key" json:"master_key"`
		LocalKeys []string `toml:"local_keys" yaml:"local_keys" json:"local_keys"`
	} `toml:"config" yaml:"config" json:"config"`
	Store map[string]struct {
		Type        string            `toml:"type" yaml:"type" json:"type"`
		Driver      string            `toml:"driver" yaml:"driver" json:"driver"`
		URI         string            `toml:"uri" yaml:"uri" json:"uri"`
		Path        string            `toml:"path" yaml:"path" json:"path"`
		Database    string            `toml:"database" yaml:"database" json:"database"`
		Username    string            `toml:"username" yaml:"username" json:"username"`
		Password    string            `toml:"password" yaml:"password" json:"password"`
		TLSCA       string            `toml:"tls_ca_base64" yaml:"tls_ca_base64" json:"tlsCa"`
		TLSCert     string            `toml:"tls_cert_base64" yaml:"tls_cert_base64" json:"tlsCert"`
		TLSKey      string            `toml:"tls_key_base64" yaml:"tls_key_base64" json:"tlsKey"`
		MaxPoolSize uint64            `toml:"max_pool_size" yaml:"max_pool_size" json:"maxPoolSize"`
		Timeout     string            `toml:"timeout" yaml:"timeout" json:"timeout"`
		Options     map[string]string `toml:"options" yaml:"options" json:"options"`
	} `toml:"store" yaml:"store" json:"store"`
	Storage struct {
		Config     string            `toml:"config" yaml:"config" json:"config"`
		Audit      string            `toml:"audit" yaml:"audit" json:"audit"`
		Jobs       string            `toml:"jobs" yaml:"jobs" json:"jobs"`
		Blob       string            `toml:"blob" yaml:"blob" json:"blob"`
		Cache      string            `toml:"cache" yaml:"cache" json:"cache"`
		PubSub     string            `toml:"pubsub" yaml:"pubsub" json:"pubsub"`
		Default    string            `toml:"default" yaml:"default" json:"default"`
		Groups     map[string]string `toml:"groups" yaml:"groups" json:"groups"`
		Extensions map[string]string `toml:"extensions" yaml:"extensions" json:"extensions"`
	} `toml:"storage" yaml:"storage" json:"storage"`
	Env map[string]string `toml:"env" yaml:"env" json:"env"`
}

// applyBootstrapFile merges an optional structured bootstrap file (TOML/YAML/JSON)
// underneath .env and process environment variables so explicit env vars always win.
func applyBootstrapFile(values map[string]string) (map[string]string, error) {
	path := strings.TrimSpace(values["CONFIG_FILE"])
	if path == "" {
		return values, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("unable to read bootstrap config file")
	}
	var doc bootstrapDocument
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".toml":
		if err := toml.Unmarshal(raw, &doc); err != nil {
			return nil, errors.New("invalid TOML bootstrap config file")
		}
	case ".yaml", ".yml":
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			return nil, errors.New("invalid YAML bootstrap config file")
		}
	case ".json":
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, errors.New("invalid JSON bootstrap config file")
		}
	default:
		if err := toml.Unmarshal(raw, &doc); err != nil {
			return nil, errors.New("unsupported bootstrap config format")
		}
	}

	out := make(map[string]string, len(values)+len(doc.Env)+4)
	for k, v := range doc.Env {
		out[k] = v
	}
	if strings.TrimSpace(doc.Cluster.Mode) != "" {
		out["CLUSTER_MODE"] = strings.TrimSpace(doc.Cluster.Mode)
	}
	if strings.TrimSpace(doc.Config.MasterKey) != "" {
		out["CONFIG_MASTER_KEY"] = strings.TrimSpace(doc.Config.MasterKey)
	}
	if len(doc.Config.LocalKeys) > 0 {
		out["CONFIG_LOCAL_KEYS"] = strings.Join(doc.Config.LocalKeys, ",")
	}
	if len(doc.Store) > 0 || doc.Storage.Config != "" || doc.Storage.Default != "" ||
		doc.Storage.Jobs != "" || doc.Storage.Audit != "" ||
		len(doc.Storage.Groups) > 0 || len(doc.Storage.Extensions) > 0 {
		payload := map[string]any{
			"clusterMode": strings.TrimSpace(doc.Cluster.Mode),
			"stores":      doc.Store,
			"bindings":    doc.Storage,
		}
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, errors.New("failed to encode bootstrap storage topology")
		}
		out["STORAGE_TOPOLOGY_JSON"] = string(encoded)
	}
	// Process environment and .env override bootstrap file values.
	maps.Copy(out, values)
	return out, nil
}
