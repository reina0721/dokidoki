// Package sqlite binds role management and authorization to the selected SQL host.
package sqlite

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store/sqlite"
)

type Setup = struct {
	ID         string
	Version    int
	Statements []string
}
type SetupSink interface{ AddSetup(Setup) error }

func RegisterSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "rbac", Version: 1, Statements: store.Schema()})
}

type PermissionInputs struct {
	Database store.Database
	Accounts store.Accounts
}

func OpenPath(in PermissionInputs) (result rbac.EffectivePaths, err error) {
	return store.Store{Database: in.Database, Accounts: in.Accounts}, nil
}

type RepositoryInputs struct {
	Database     store.Database
	Transactions transaction.Transactor
	Boundary     store.Joined
	Accounts     store.Accounts
	Profiles     store.Profiles
	RoleWriter   store.RoleWriter
	Observer     telemetry.Observer
}

func BindRepository(in RepositoryInputs) (result rbac.Repository, err error) {
	return store.Store{Database: in.Database, Transactions: in.Transactions, Boundary: in.Boundary, Accounts: in.Accounts, Profiles: in.Profiles, Grants: in.RoleWriter, Observer: in.Observer}, nil
}

type InspectionInputs struct {
	Reader store.Database
	Out    maintenance.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(maintenance.Inspection{ID: "rbac", Version: 1, Inspect: func(ctx context.Context) ([]maintenance.Finding, error) {
		db, err := in.Reader.Runner(ctx)
		if err != nil {
			return nil, err
		}
		var findings []maintenance.Finding
		for _, rule := range []struct{ id, table, field string }{
			{"rbac.api-path", "rbac_paths", "path"}, {"rbac.api-id", "rbac_paths", "uuid"},
			{"rbac.role-name", "rbac_roles", "name"}, {"rbac.role-id", "rbac_roles", "uuid"},
		} {
			var n int64
			err = db.QueryRowContext(ctx, `SELECT count(*) FROM pragma_index_list(?) idx WHERE idx."unique"=1 AND idx.partial=0
 AND (SELECT count(*) FROM pragma_index_info(idx.name))=1 AND (SELECT name FROM pragma_index_info(idx.name) LIMIT 1)=?`, rule.table, rule.field).Scan(&n)
			if err != nil {
				return nil, err
			}
			findings = append(findings, maintenance.Finding{ID: rule.id, Class: "sqlite.unique-index", Dimension: rule.field, Count: n})
		}
		return findings, nil
	}})
}
