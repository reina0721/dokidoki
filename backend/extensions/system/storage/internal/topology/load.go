package topology

import (
	"context"
	"encoding/json"
	"maps"
	"path/filepath"
	"strconv"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

const (
	DefaultDataDir          = "./data"
	DefaultControlStoreID   = "control_local"
	DefaultControlStorePath = "./data/control.db"
	DefaultDataStoreID      = "data_local"
	DefaultJobsStoreID      = "jobs_local"
	DefaultAuditLocalID     = "audit_local"
	DefaultBlobStoreID      = "blob_local"
	DefaultCacheStoreID     = "cache_local"
	DefaultPubSubStoreID    = "pubsub_local"
	DefaultSearchStoreID    = "search_local"
	DefaultDocStoreID       = "default_doc"
	DefaultAuditStoreID     = "audit_doc"
)

// Settings holds the parsed Tier 0 storage topology and local-key lock policy.
type Settings struct {
	DataDir     string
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
	Pools          map[string]storageport.StoragePool `json:"pools"`
	CordonedStores []string                           `json:"cordonedStores"`
	Bindings       struct {
		Config       string            `json:"config"`
		Audit        string            `json:"audit"`
		Jobs         string            `json:"jobs"`
		Blob         string            `json:"blob"`
		Cache        string            `json:"cache"`
		RateLimit    string            `json:"ratelimit"`
		PubSub       string            `json:"pubsub"`
		Search       string            `json:"search"`
		Default      string            `json:"default"`
		Groups       map[string]string `json:"groups"`
		Extensions   map[string]string `json:"extensions"`
		DomainBlobs  map[string]string `json:"domainBlobs"`
		DomainSearch map[string]string `json:"domainSearch"`
	} `json:"bindings"`
}

// Parse resolves the Tier 0 storage topology from STORAGE_TOPOLOGY_JSON (populated
// from CONFIG_FILE or directly in tests/deployments) layered with explicit env vars,
// synthesizing isolated single-node zero-config defaults under DATA_DIR when omitted.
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

	dataDir := lookup("DATA_DIR")
	if dataDir == "" {
		dataDir = DefaultDataDir
	}

	top := storageport.Topology{
		ClusterMode: storageport.ClusterSingleNode,
		Stores:      map[string]storageport.Endpoint{},
		Bindings: storageport.Bindings{
			Groups:       map[string]string{},
			Extensions:   map[string]string{},
			DomainBlobs:  map[string]string{},
			DomainSearch: map[string]string{},
		},
	}

	rawJSON := lookup("STORAGE_TOPOLOGY_JSON")
	hasTopologyJSON := rawJSON != ""
	if hasTopologyJSON {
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
			kind, locality, canonicalDriver, ok := ClassifyDriver(driver)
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
		if len(doc.Pools) > 0 {
			top.Pools = make(map[string]storageport.StoragePool, len(doc.Pools))
			for pid, p := range doc.Pools {
				cp := p.Clone()
				if strings.TrimSpace(cp.ID) == "" {
					cp.ID = pid
				}
				top.Pools[pid] = cp
			}
		}
		top.Bindings.Config = strings.TrimSpace(doc.Bindings.Config)
		top.Bindings.Audit = strings.TrimSpace(doc.Bindings.Audit)
		top.Bindings.Jobs = strings.TrimSpace(doc.Bindings.Jobs)
		top.Bindings.Blob = strings.TrimSpace(doc.Bindings.Blob)
		top.Bindings.Cache = strings.TrimSpace(doc.Bindings.Cache)
		top.Bindings.RateLimit = strings.TrimSpace(doc.Bindings.RateLimit)
		top.Bindings.PubSub = strings.TrimSpace(doc.Bindings.PubSub)
		top.Bindings.Search = strings.TrimSpace(doc.Bindings.Search)
		top.Bindings.Default = strings.TrimSpace(doc.Bindings.Default)
		if doc.Bindings.Groups != nil {
			maps.Copy(top.Bindings.Groups, doc.Bindings.Groups)
		}
		if doc.Bindings.Extensions != nil {
			maps.Copy(top.Bindings.Extensions, doc.Bindings.Extensions)
		}
		if doc.Bindings.DomainBlobs != nil {
			maps.Copy(top.Bindings.DomainBlobs, doc.Bindings.DomainBlobs)
		}
		if doc.Bindings.DomainSearch != nil {
			maps.Copy(top.Bindings.DomainSearch, doc.Bindings.DomainSearch)
		}
		top.Bindings = normalizeBindings(top.Bindings)
		top.CordonedStores = normalizeCordonedStores(doc.CordonedStores, top.Stores)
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
		kind, locality, canonicalDriver, ok := ClassifyDriver(ctrlDriver)
		if !ok {
			return Settings{}, &configport.FieldError{Field: "CONTROL_STORE_DRIVER"}
		}
		storeID := "control_env"
		path := lookup("CONTROL_STORE_PATH")
		if canonicalDriver == "sqlite" && path == "" {
			path = filepath.Join(dataDir, "control.db")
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

	// Consult cross-process <DATA_DIR>/bootstrap.json beacon when no explicit env/JSON override bound storage.config.
	if top.Bindings.Config == "" {
		if beacon, ok, bErr := ReadBeacon(dataDir); bErr == nil && ok {
			ep := beacon.ControlEndpoint.Clone()
			if kind, loc, canonical, valid := ClassifyDriver(ep.Driver); valid {
				ep.Driver = canonical
				ep.Kind = kind
				ep.Locality = loc
				if ep.ID == "" {
					ep.ID = "control_beacon"
				}
				if canonical == "sqlite" && ep.Path == "" {
					ep.Path = filepath.Join(dataDir, "control.db")
				}
				top.Stores[ep.ID] = ep
				top.Bindings.Config = ep.ID
				if lookup("CLUSTER_MODE") == "" && !hasTopologyJSON && beacon.ClusterMode != "" {
					top.ClusterMode = beacon.ClusterMode
				}
			}
		}
	}

	// Zero-dependency default: storage.config always isolates onto embedded SQLite if unbound.
	if top.Bindings.Config == "" {
		top.Stores[DefaultControlStoreID] = storageport.Endpoint{
			ID:       DefaultControlStoreID,
			Driver:   "sqlite",
			Kind:     storageport.KindRelational,
			Locality: storageport.LocalityEmbeddedLocal,
			Path:     filepath.Join(dataDir, "control.db"),
			Options:  map[string]string{"busy_timeout": "10000"},
		}
		top.Bindings.Config = DefaultControlStoreID
	}

	// Backward-compatible legacy bridge: synthesize default store from DATABASE_URI/DATABASE_NAME when no default is bound.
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
			kind, locality, canonicalDriver, ok := ClassifyDriver(driver)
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

	// Zero-config isolated single-node defaults when STORAGE_TOPOLOGY_JSON is not explicitly supplied.
	if !hasTopologyJSON && top.ClusterMode == storageport.ClusterSingleNode {
		if top.Bindings.Default == "" {
			top.Stores[DefaultDataStoreID] = storageport.Endpoint{
				ID:       DefaultDataStoreID,
				Driver:   "sqlite",
				Kind:     storageport.KindRelational,
				Locality: storageport.LocalityEmbeddedLocal,
				Path:     filepath.Join(dataDir, "data.db"),
				Options:  map[string]string{"busy_timeout": "10000"},
			}
			top.Bindings.Default = DefaultDataStoreID
		}
		if top.Bindings.Jobs == "" {
			top.Stores[DefaultJobsStoreID] = storageport.Endpoint{
				ID:       DefaultJobsStoreID,
				Driver:   "sqlite",
				Kind:     storageport.KindRelational,
				Locality: storageport.LocalityEmbeddedLocal,
				Path:     filepath.Join(dataDir, "jobs.db"),
				Options:  map[string]string{"busy_timeout": "10000"},
			}
			top.Bindings.Jobs = DefaultJobsStoreID
		}
		if top.Bindings.Audit == "" {
			top.Stores[DefaultAuditLocalID] = storageport.Endpoint{
				ID:       DefaultAuditLocalID,
				Driver:   "sqlite",
				Kind:     storageport.KindRelational,
				Locality: storageport.LocalityEmbeddedLocal,
				Path:     filepath.Join(dataDir, "audit.db"),
				Options:  map[string]string{"busy_timeout": "10000"},
			}
			top.Bindings.Audit = DefaultAuditLocalID
		}
		if top.Bindings.Blob == "" {
			top.Stores[DefaultBlobStoreID] = storageport.Endpoint{
				ID:       DefaultBlobStoreID,
				Driver:   "local",
				Kind:     storageport.KindBlob,
				Locality: storageport.LocalityEmbeddedLocal,
				Path:     filepath.Join(dataDir, "blobs"),
			}
			top.Bindings.Blob = DefaultBlobStoreID
		}
		if top.Bindings.Cache == "" {
			top.Stores[DefaultCacheStoreID] = storageport.Endpoint{
				ID:       DefaultCacheStoreID,
				Driver:   "memory",
				Kind:     storageport.KindEphemeral,
				Locality: storageport.LocalityEmbeddedLocal,
			}
			top.Bindings.Cache = DefaultCacheStoreID
		}
		if top.Bindings.RateLimit == "" {
			top.Bindings.RateLimit = top.Bindings.Cache
		}
		if top.Bindings.PubSub == "" {
			top.Stores[DefaultPubSubStoreID] = storageport.Endpoint{
				ID:       DefaultPubSubStoreID,
				Driver:   "memory",
				Kind:     storageport.KindEphemeral,
				Locality: storageport.LocalityEmbeddedLocal,
			}
			top.Bindings.PubSub = DefaultPubSubStoreID
		}
		if top.Bindings.Search == "" {
			top.Stores[DefaultSearchStoreID] = storageport.Endpoint{
				ID:       DefaultSearchStoreID,
				Driver:   "embedded",
				Kind:     storageport.KindSearch,
				Locality: storageport.LocalityEmbeddedLocal,
				Path:     filepath.Join(dataDir, "search"),
			}
			top.Bindings.Search = DefaultSearchStoreID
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
		DataDir:     dataDir,
		Topology:    top,
		LocalPolicy: configport.NewLocalKeyPolicy(extraLocal),
	}, nil
}

// ClassifyDriver maps driver aliases to canonical EngineKind, Locality, and driver name.
func ClassifyDriver(raw string) (storageport.EngineKind, storageport.Locality, string, bool) {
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
	case "embedded":
		return storageport.KindSearch, storageport.LocalityEmbeddedLocal, "embedded", true
	case "meilisearch":
		return storageport.KindSearch, storageport.LocalityNetworkShared, "meilisearch", true
	case "elasticsearch":
		return storageport.KindSearch, storageport.LocalityNetworkShared, "elasticsearch", true
	case "opensearch":
		return storageport.KindSearch, storageport.LocalityNetworkShared, "opensearch", true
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
