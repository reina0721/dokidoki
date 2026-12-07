package storage_test

import (
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

func TestTopologyHierarchicalResolutionAndCompatibility(t *testing.T) {
	top := storage.Topology{
		ClusterMode: storage.ClusterSingleNode,
		Stores: map[string]storage.Endpoint{
			"control": {
				ID:       "control",
				Driver:   "local_file",
				Kind:     storage.KindRelational,
				Locality: storage.LocalityEmbeddedLocal,
				Path:     "./data/control.db",
			},
			"main_doc": {
				ID:       "main_doc",
				Driver:   "doc_engine",
				Kind:     storage.KindDocument,
				Locality: storage.LocalityNetworkShared,
				URI:      "doc://user:secret@host1:27017/main?authSource=admin",
				Database: "app_main",
			},
			"identity_sql": {
				ID:       "identity_sql",
				Driver:   "sql_engine",
				Kind:     storage.KindRelational,
				Locality: storage.LocalityNetworkShared,
				URI:      "sql://user:secret@pg:5432/identity?sslmode=require",
				Database: "identity",
			},
			"video_doc": {
				ID:       "video_doc",
				Driver:   "doc_engine",
				Kind:     storage.KindDocument,
				Locality: storage.LocalityNetworkShared,
				Database: "app_video",
			},
		},
		Bindings: storage.Bindings{
			Config:  "control",
			Default: "main_doc",
			Groups: map[string]string{
				"identity": "identity_sql",
			},
			Extensions: map[string]string{
				"domains.videos": "video_doc",
			},
		},
	}

	if err := top.Validate(); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}

	// Extension override wins over group and default.
	ep, err := top.ResolveExtension("domains.videos", "video", storage.KindDocument)
	if err != nil || ep.ID != "video_doc" {
		t.Fatalf("expected video_doc, got %+v err=%v", ep, err)
	}

	// Group override wins over default.
	ep, err = top.ResolveExtension("domains.accounts", "identity", storage.KindRelational)
	if err != nil || ep.ID != "identity_sql" {
		t.Fatalf("expected identity_sql, got %+v err=%v", ep, err)
	}

	// Engine incompatibility is caught explicitly.
	_, err = top.ResolveExtension("domains.accounts", "identity", storage.KindDocument)
	if !errors.Is(err, storage.ErrEngineIncompatible) {
		t.Fatalf("expected ErrEngineIncompatible, got %v", err)
	}

	// Default fallback works for unbound groups.
	ep, err = top.ResolveExtension("domains.articles", "community", storage.KindDocument)
	if err != nil || ep.ID != "main_doc" {
		t.Fatalf("expected main_doc fallback, got %+v err=%v", ep, err)
	}

	// RedactedView strips credentials and query parameters from URIs.
	view := top.RedactedView()
	for _, s := range view.Stores {
		if s.ID == "main_doc" && s.Target != "doc://host1:27017/main" {
			t.Fatalf("expected redacted target without credentials/query, got %q", s.Target)
		}
		if s.ID == "identity_sql" && s.Target != "sql://pg:5432/identity" {
			t.Fatalf("expected redacted sql target, got %q", s.Target)
		}
	}
}

func TestTopologyRejectsEmbeddedConfigStoreInStatelessClusterMode(t *testing.T) {
	top := storage.Topology{
		ClusterMode: storage.ClusterStatelessHA,
		Stores: map[string]storage.Endpoint{
			"local_ctrl": {
				ID:       "local_ctrl",
				Driver:   "local_file",
				Kind:     storage.KindRelational,
				Locality: storage.LocalityEmbeddedLocal,
				Path:     "./data/control.db",
			},
		},
		Bindings: storage.Bindings{
			Config: "local_ctrl",
		},
	}
	err := top.Validate()
	if !errors.Is(err, storage.ErrClusterLocalStore) {
		t.Fatalf("expected ErrClusterLocalStore in stateless_ha mode, got %v", err)
	}
}
