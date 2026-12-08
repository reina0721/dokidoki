package httpapi_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

type blockedManager struct{ storageport.Manager }

func (blockedManager) StartMigration(context.Context, storageport.MigrationRequest, string) (storageport.MigrationStatus, error) {
	return storageport.MigrationStatus{}, storageport.ErrMigrationClusterUnsafe
}

func TestMigrationClusterConflictAndTopologyBypass(t *testing.T) {
	mux, aud := newInfraTestServer(t, blockedManager{newFakeStorageManager(storageport.ClusterStatelessHA)}, nil, nil)
	for _, tc := range []struct{ method, path, body, code string }{
		{"POST", "migrations", `{"scopeKind":"role","target":"default","targetStoreId":"pg_target"}`, "runtimeconfig.migration_cluster_unsafe"},
		{"PUT", "system.topology", `{"values":{"bindings_json":"{}"}}`, "runtimeconfig.topology_managed"},
		{"POST", "system.topology/rollback", `{"targetVersion":1}`, "runtimeconfig.topology_managed"},
	} {
		n := len(aud.events)
		res := doInfraReq(mux, tc.method, "/api/v1/admin/runtime-config/"+tc.path, tc.body)
		ev, _ := aud.last()
		if res.Code != http.StatusConflict || !strings.Contains(res.Body.String(), tc.code) || len(aud.events) != n+1 || ev.Outcome != audit.Denied {
			t.Errorf("%s %s = %d %s audit=%+v", tc.method, tc.path, res.Code, res.Body.String(), ev)
		}
	}
}
