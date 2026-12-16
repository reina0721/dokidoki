package storage_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

func TestResolvePoolPromotesStandbyWhenPrimaryCordoned(t *testing.T) {
	t.Parallel()

	top := storage.Topology{
		ClusterMode: storage.ClusterSingleNode,
		Stores: map[string]storage.Endpoint{
			"db-primary": {ID: "db-primary", Driver: "sqlite", Kind: storage.KindRelational, Locality: storage.LocalityEmbeddedLocal},
			"db-rep-1":   {ID: "db-rep-1", Driver: "sqlite", Kind: storage.KindRelational, Locality: storage.LocalityEmbeddedLocal},
			"db-standby": {ID: "db-standby", Driver: "sqlite", Kind: storage.KindRelational, Locality: storage.LocalityEmbeddedLocal},
		},
		Pools: map[string]storage.StoragePool{
			"pool-main": {
				ID:           "pool-main",
				Kind:         storage.KindRelational,
				Primary:      "db-primary",
				ReadReplicas: []string{"db-rep-1"},
				Standbys:     []string{"db-standby"},
			},
		},
		CordonedStores: []string{"db-primary", "db-rep-1"},
		Bindings:       storage.Bindings{Config: "db-standby", Default: "pool-main"},
	}

	resolved, ok := top.ResolvePool("pool-main")
	if !ok {
		t.Fatal("expected pool-main to resolve")
	}
	if resolved.Primary.ID != "db-standby" {
		t.Fatalf("expected cordoned primary to promote standby db-standby, got %q", resolved.Primary.ID)
	}
	if len(resolved.ReadReplicas) != 0 {
		t.Fatalf("expected cordoned replica db-rep-1 to be excluded, got %+v", resolved.ReadReplicas)
	}
	if len(resolved.Standbys) != 0 {
		t.Fatalf("expected promoted standby to be removed from remaining standbys, got %+v", resolved.Standbys)
	}
}
