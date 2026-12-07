package pool_test

import (
	"context"
	"errors"
	"testing"

	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/extensions/system/docstore/internal/pool"
	"github.com/reina0721/dokidoki/backend/extensions/system/docstore/internal/session"
	"github.com/reina0721/dokidoki/backend/extensions/system/docstore/internal/setup"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestDocstoreRegistryRoutesDistinctGroupsAndExtensions(t *testing.T) {
	router := storageport.NewRouter(storageport.Topology{
		ClusterMode: storageport.ClusterSingleNode,
		Stores: map[string]storageport.Endpoint{
			"ctrl": {
				ID: "ctrl", Driver: "sqlite", Kind: storageport.KindRelational,
				Locality: storageport.LocalityEmbeddedLocal, Path: ":memory:",
			},
			"identity_doc": {
				ID: "identity_doc", Driver: "mongodb", Kind: storageport.KindDocument,
				Locality: storageport.LocalityNetworkShared, URI: "mongodb://127.0.0.1:27017", Database: "app_identity",
			},
			"video_doc": {
				ID: "video_doc", Driver: "mongodb", Kind: storageport.KindDocument,
				Locality: storageport.LocalityNetworkShared, URI: "mongodb://127.0.0.1:27017", Database: "app_video",
			},
			"analytics_doc": {
				ID: "analytics_doc", Driver: "mongodb", Kind: storageport.KindDocument,
				Locality: storageport.LocalityNetworkShared, URI: "mongodb://127.0.0.1:27018", Database: "app_analytics",
			},
			"billing_sql": {
				ID: "billing_sql", Driver: "postgresql", Kind: storageport.KindRelational,
				Locality: storageport.LocalityNetworkShared, URI: "postgresql://u:p@127.0.0.1:5432/billing",
			},
		},
		Bindings: storageport.Bindings{
			Config:  "ctrl",
			Default: "video_doc",
			Groups: map[string]string{
				"identity": "identity_doc",
				"billing":  "billing_sql",
			},
			Extensions: map[string]string{
				"domains.analytics": "analytics_doc",
			},
		},
	})

	reg := pool.NewRegistry(router, &setup.Collection{}, nil)

	cID, err := reg.BindConnection(spi.ConsumerScope{UnitID: "domains.accounts.store", ManifestID: "domains.accounts", Group: "identity"})
	if err != nil || docconn.StoreID(cID) != "identity_doc" || docconn.Owner(cID) != "domains.accounts" {
		t.Fatalf("expected identity_doc for accounts, got store=%q owner=%q err=%v", docconn.StoreID(cID), docconn.Owner(cID), err)
	}
	cAn, err := reg.BindConnection(spi.ConsumerScope{UnitID: "domains.analytics.store", ManifestID: "domains.analytics", Group: "site"})
	if err != nil || docconn.StoreID(cAn) != "analytics_doc" || docconn.Owner(cAn) != "domains.analytics" {
		t.Fatalf("expected analytics_doc override, got store=%q owner=%q err=%v", docconn.StoreID(cAn), docconn.Owner(cAn), err)
	}
	cVid, err := reg.BindConnection(spi.ConsumerScope{UnitID: "domains.videos.store", ManifestID: "domains.videos", Group: "video"})
	if err != nil || docconn.StoreID(cVid) != "video_doc" {
		t.Fatalf("expected video_doc default fallback, got store=%q err=%v", docconn.StoreID(cVid), err)
	}
	// Attempting to bind a document-only extension to a relational SQL group fails explicitly at preflight!
	if _, err := reg.BindConnection(spi.ConsumerScope{UnitID: "domains.billing.store", ManifestID: "domains.billing", Group: "billing"}); !errors.Is(err, storageport.ErrEngineIncompatible) {
		t.Fatalf("expected ErrEngineIncompatible when docstore binds relational slot, got %v", err)
	}
}

func TestSessionWithinScopedBlocksForeignOwnerTransaction(t *testing.T) {
	foreignCtx := transaction.WithOwner(t.Context(), "domains.accounts")
	err := session.WithinScoped(foreignCtx, "domains.videos", &mongo.Database{}, func(context.Context) error {
		t.Fatal("callback must not execute under foreign owner transaction")
		return nil
	})
	if !errors.Is(err, transaction.ErrCrossOwnerTransaction) {
		t.Fatalf("expected ErrCrossOwnerTransaction, got %v", err)
	}
}
