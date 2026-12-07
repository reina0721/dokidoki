package source

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestApplyBootstrapFileTOMLWithEnvOverride(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	content := `
[cluster]
mode = "stateless_ha"

[config]
master_key = "toml-master-key"
local_keys = ["security.headers.hsts", "domains.feed.*"]

[store."ctrl_pg"]
type = "postgresql"
uri = "postgresql://user:pass@pg:5432/ctrl"

[store."video_doc"]
type = "mongodb"
uri = "mongodb://127.0.0.1:27017"
database = "video_db"

[storage]
config = "ctrl_pg"
default = "video_doc"

[storage.groups]
video = "video_doc"

[env]
SERVER_PORT = "31000"
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := applyBootstrapFile(map[string]string{
		"CONFIG_FILE": cfgPath,
		"SERVER_PORT": "32000", // env must win over bootstrap [env]
	})
	if err != nil {
		t.Fatalf("applyBootstrapFile failed: %v", err)
	}
	if out["SERVER_PORT"] != "32000" {
		t.Fatalf("expected env override 32000, got %q", out["SERVER_PORT"])
	}
	if out["CLUSTER_MODE"] != "stateless_ha" {
		t.Fatalf("expected stateless_ha, got %q", out["CLUSTER_MODE"])
	}
	if out["CONFIG_MASTER_KEY"] != "toml-master-key" {
		t.Fatalf("expected master key from toml, got %q", out["CONFIG_MASTER_KEY"])
	}
	if out["CONFIG_LOCAL_KEYS"] != "security.headers.hsts,domains.feed.*" {
		t.Fatalf("unexpected local keys: %q", out["CONFIG_LOCAL_KEYS"])
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(out["STORAGE_TOPOLOGY_JSON"]), &parsed); err != nil {
		t.Fatalf("expected valid STORAGE_TOPOLOGY_JSON, got %v", err)
	}
}
