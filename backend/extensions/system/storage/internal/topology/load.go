package topology

import (
	"context"
	"encoding/json"
	"maps"
	"strconv"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

const (
	DefaultControlStoreID   = "control_local"
	DefaultControlStorePath = "./data/control.db"
	DefaultDocStoreID       = "default_doc"
	DefaultAuditStoreID     = "audit_doc"
)

// Settings holds the parsed Tier 0 storage topology and local-key lock policy.
type Settings struct {
	Topology    storageport.Topology
	LocalPolicy configport.LocalKeyPolicy
}

type rawTopologyDoc struct {
	ClusterMode string `json:"clusterMode"`
	Stores      map[string]struct {
		Type        string            `json:"type"`
		Driver      string            `json:"driver"`
		URI         string            `json:"uri"`
		Path        string            `json:"path"`
		Database    string            `json:"database"`
		Username    string            `json:"username"`
		Password    string            `json:"password"`
		TLSCA       string            `json:"tlsCa"`
		TLSCert     string            `json:"tlsCert"`
		TLSKey      string            `json:"tlsKey"`
		MaxPoolSize uint64            `json:"maxPoolSize"`
		Timeout     string            `json:"timeout"`
		Options     map[string]string `json:"options"`
	} `json:"stores"`
	Bindings struct {
		Config     string            `json:"config"`
		Audit      string            `json:"audit"`
		Jobs       string            `json:"jobs"`
		Blob       string            `json:"blob"`
		Cache      string            `json:"cache"`
		PubSub     string            `json:"pubsub"`
		Default    string            `json:"default"`
		Groups     map[string]string `json:"groups"`
		Extensions map[string]string `json:"extensions"`
	} `json:"bindings"`
}

// Parse resolves the Tier 0 storage topology from STORAGE_TOPOLOGY_JSON (populated
// from CONFIG_FILE or directly in tests/deployments) layered with explicit env vars.
func Parse(ctx context.Context, section configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	lookup := func(key string) string {
		if section == nil {
			return ""
		}
		v, _ := section.Lookup(key)
		return strings.TrimSpace(v)
	}

	top := storageport.Topology{
		ClusterMode: storageport.ClusterSingleNode,
		Stores:      map[string]storageport.Endpoint{},
		Bindings: storageport.Bindings{
			Groups:     map[string]string{},
			Extensions: map[string]string{},
		},
	}

	if rawJSON := lookup("STORAGE_TOPOLOGY_JSON"); rawJSON != "" {
		var doc rawTopologyDoc
		if err := json.Unmarshal([]byte(rawJSON), &doc); err != nil {
			return Settings{}, &configport.FieldError{Field: "STORAGE_TOPOLOGY_JSON"}
		}
		if mode := strings.TrimSpace(doc.ClusterMode); mode != "" {
			top.ClusterMode = storageport.ClusterMode(mode)
		}
		for id, st := range doc.Stores {
			driver := strings.ToLower(strings.TrimSpace(st.Driver))
			if driver == "" {
				driver = strings.ToLower(strings.TrimSpace(st.Type))
			}
			kind, locality, canonicalDriver, ok := classifyDriver(driver)
			if !ok {
				return Settings{}, &configport.FieldError{Field: "STORAGE_TOPOLOGY_JSON"}
			}
			ep := storageport.Endpoint{
				ID:          id,
				Driver:      canonicalDriver,
				Kind:        kind,
				Locality:    locality,
				URI:         strings.TrimSpace(st.URI),
				Path:        strings.TrimSpace(st.Path),
				Database:    strings.TrimSpace(st.Database),
				Username:    strings.TrimSpace(st.Username),
				Password:    st.Password,
				TLSCA:       strings.TrimSpace(st.TLSCA),
				TLSCert:     strings.TrimSpace(st.TLSCert),
				TLSKey:      strings.TrimSpace(st.TLSKey),
				MaxPoolSize: st.MaxPoolSize,
				Timeout:     strings.TrimSpace(st.Timeout),
				Options:     maps.Clone(st.Options),
			}
			top.Stores[id] = ep
		}
		top.Bindings.Config = strings.TrimSpace(doc.Bindings.Config)
		top.Bindings.Audit = strings.TrimSpace(doc.Bindings.Audit)
		top.Bindings.Jobs = strings.TrimSpace(doc.Bindings.Jobs)
		top.Bindings.Blob = strings.TrimSpace(doc.Bindings.Blob)
		top.Bindings.Cache = strings.TrimSpace(doc.Bindings.Cache)
		top.Bindings.PubSub = strings.TrimSpace(doc.Bindings.PubSub)
		top.Bindings.Default = strings.TrimSpace(doc.Bindings.Default)
		if doc.Bindings.Groups != nil {
			maps.Copy(top.Bindings.Groups, doc.Bindings.Groups)
		}
		if doc.Bindings.Extensions != nil {
			maps.Copy(top.Bindings.Extensions, doc.Bindings.Extensions)
		}
	}

	if mode := lookup("CLUSTER_MODE"); mode != "" {
		top.ClusterMode = storageport.ClusterMode(mode)
	}

	// Explicit CONTROL_STORE_* overrides or synthesizes storage.config.
	if ctrlDriver := strings.ToLower(lookup("CONTROL_STORE_DRIVER")); ctrlDriver != "" || lookup("CONTROL_STORE_PATH") != "" || lookup("CONTROL_STORE_URI") != "" {
		if ctrlDriver == "" {
			if lookup("CONTROL_STORE_URI") != "" {
				ctrlDriver = inferDriverFromURI(lookup("CONTROL_STORE_URI"))
			} else {
				ctrlDriver = "sqlite"
			}
		}
		kind, locality, canonicalDriver, ok := classifyDriver(ctrlDriver)
		if !ok {
			return Settings{}, &configport.FieldError{Field: "CONTROL_STORE_DRIVER"}
		}
		storeID := "control_env"
		path := lookup("CONTROL_STORE_PATH")
		if canonicalDriver == "sqlite" && path == "" {
			path = DefaultControlStorePath
		}
		top.Stores[storeID] = storageport.Endpoint{
			ID:       storeID,
			Driver:   canonicalDriver,
			Kind:     kind,
			Locality: locality,
			URI:      lookup("CONTROL_STORE_URI"),
			Path:     path,
			Database: lookup("CONTROL_STORE_DATABASE"),
			Username: lookup("CONTROL_STORE_USERNAME"),
			Password: lookup("CONTROL_STORE_PASSWORD"),
			Timeout:  lookup("CONTROL_STORE_TIMEOUT"),
		}
		top.Bindings.Config = storeID
	}

	// Zero-dependency Stalwart-style default: storage.config always isolates onto embedded SQLite if unbound.
	if top.Bindings.Config == "" {
		top.Stores[DefaultControlStoreID] = storageport.Endpoint{
			ID:       DefaultControlStoreID,
			Driver:   "sqlite",
			Kind:     storageport.KindRelational,
			Locality: storageport.LocalityEmbeddedLocal,
			Path:     DefaultControlStorePath,
		}
		top.Bindings.Config = DefaultControlStoreID
	}

	// Backward-compatible legacy bridge: synthesize default document store from DATABASE_URI/DATABASE_NAME when no default is bound.
	if top.Bindings.Default == "" {
		dbURI := lookup("DATABASE_URI")
		dbName := lookup("DATABASE_NAME")
		if dbURI != "" || dbName != "" {
			var maxPool uint64
			if rawMax := lookup("DATABASE_MAX_POOL_SIZE"); rawMax != "" {
				parsed, err := strconv.ParseUint(rawMax, 10, 64)
				if err != nil {
					return Settings{}, &configport.FieldError{Field: "DATABASE_MAX_POOL_SIZE"}
				}
				maxPool = parsed
			}
			driver := inferDriverFromURI(dbURI)
			if driver == "" {
				driver = "mongodb"
			}
			kind, locality, canonicalDriver, ok := classifyDriver(driver)
			if !ok {
				return Settings{}, &configport.FieldError{Field: "DATABASE_URI"}
			}
			top.Stores[DefaultDocStoreID] = storageport.Endpoint{
				ID:          DefaultDocStoreID,
				Driver:      canonicalDriver,
				Kind:        kind,
				Locality:    locality,
				URI:         dbURI,
				Database:    dbName,
				Username:    lookup("DATABASE_USERNAME"),
				Password:    lookup("DATABASE_PASSWORD"),
				TLSCA:       lookup("DATABASE_TLS_CA_BASE64"),
				TLSCert:     lookup("DATABASE_TLS_CERT_BASE64"),
				TLSKey:      lookup("DATABASE_TLS_KEY_BASE64"),
				MaxPoolSize: maxPool,
				Timeout:     lookup("DATABASE_TIMEOUT"),
			}
			top.Bindings.Default = DefaultDocStoreID
		}
	}

	// Legacy AUDIT_DATABASE bridge: bind dedicated audit store if not explicitly bound in topology.
	if top.Bindings.Audit == "" {
		if auditDB := lookup("AUDIT_DATABASE"); auditDB != "" {
			if defEP, ok := top.ResolveRole(storageport.RoleDefault); ok {
				auditEP := defEP.Clone()
				auditEP.ID = DefaultAuditStoreID
				auditEP.Database = auditDB
				top.Stores[DefaultAuditStoreID] = auditEP
				top.Bindings.Audit = DefaultAuditStoreID
			}
		}
	}

	if err := top.Validate(); err != nil {
		return Settings{}, &configport.FieldError{Field: "STORAGE_TOPOLOGY_JSON"}
	}

	var extraLocal []string
	if rawLocks := lookup("CONFIG_LOCAL_KEYS"); rawLocks != "" {
		for _, item := range strings.Split(rawLocks, ",") {
			if trimmed := strings.TrimSpace(item); trimmed != "" {
				extraLocal = append(extraLocal, trimmed)
			}
		}
	}

	return Settings{
		Topology:    top,
		LocalPolicy: configport.NewLocalKeyPolicy(extraLocal),
	}, nil
}

func classifyDriver(raw string) (storageport.EngineKind, storageport.Locality, string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "sqlite", "sqlite3":
		return storageport.KindRelational, storageport.LocalityEmbeddedLocal, "sqlite", true
	case "postgres", "postgresql", "pg":
		return storageport.KindRelational, storageport.LocalityNetworkShared, "postgresql", true
	case "mongo", "mongodb":
		return storageport.KindDocument, storageport.LocalityNetworkShared, "mongodb", true
	case "local", "fs", "filesystem":
		return storageport.KindBlob, storageport.LocalityEmbeddedLocal, "local", true
	case "s3", "r2", "minio":
		return storageport.KindBlob, storageport.LocalityNetworkShared, "s3", true
	case "memory", "inmemory":
		return storageport.KindEphemeral, storageport.LocalityEmbeddedLocal, "memory", true
	case "redis", "valkey":
		return storageport.KindEphemeral, storageport.LocalityNetworkShared, "redis", true
	case "nats":
		return storageport.KindEphemeral, storageport.LocalityNetworkShared, "nats", true
	default:
		return "", "", "", false
	}
}

func inferDriverFromURI(uri string) string {
	lower := strings.ToLower(strings.TrimSpace(uri))
	switch {
	case strings.HasPrefix(lower, "postgres://"), strings.HasPrefix(lower, "postgresql://"):
		return "postgresql"
	case strings.HasPrefix(lower, "mongodb://"), strings.HasPrefix(lower, "mongodb+srv://"):
		return "mongodb"
	case strings.HasPrefix(lower, "file:"), strings.HasPrefix(lower, "sqlite:"):
		return "sqlite"
	default:
		return ""
	}
}

// Router wraps a validated immutable Topology implementing storage.Router.
type Router struct {
	topology storageport.Topology
}

func NewRouter(t storageport.Topology) *Router {
	return &Router{topology: t}
}

func (r *Router) ClusterMode() storageport.ClusterMode {
	if r == nil || r.topology.ClusterMode == "" {
		return storageport.ClusterSingleNode
	}
	return r.topology.ClusterMode
}

func (r *Router) ResolveRole(role string) (storageport.Endpoint, bool) {
	if r == nil {
		return storageport.Endpoint{}, false
	}
	return r.topology.ResolveRole(role)
}

func (r *Router) ResolveExtension(manifestID, group string, supported ...storageport.EngineKind) (storageport.Endpoint, error) {
	if r == nil {
		return storageport.Endpoint{}, storageport.ErrSlotUnbound
	}
	return r.topology.ResolveExtension(manifestID, group, supported...)
}

func (r *Router) StoresByKind(kind storageport.EngineKind) []storageport.Endpoint {
	if r == nil {
		return nil
	}
	return r.topology.StoresByKind(kind)
}

func (r *Router) RedactedView() storageport.TopologyView {
	if r == nil {
		return storageport.TopologyView{}
	}
	return r.topology.RedactedView()
}
