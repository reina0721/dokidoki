package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type Roles struct {
	DB       Database
	Accounts AccountDirectory
}

func (p Roles) LookupPermission(ctx context.Context, principal access.Principal, permission string) (bool, error) {
	if p.Accounts == nil || p.DB == nil || principal.AccountID == "" || permission == "" {
		return false, nil
	}
	summary, found, err := p.Accounts.ByAccountID(ctx, principal.AccountID)
	if err != nil || !found || len(summary.Roles) == 0 {
		return false, err
	}
	return p.rolesHavePermission(ctx, summary.Roles, permission)
}

func (p Roles) rolesHavePermission(ctx context.Context, roleNames []string, permission string) (bool, error) {
	col := dbconn.Database(p.DB).Collection(rbacRoles, options.Collection().SetReadPreference(readpref.Primary()))
	n, err := col.CountDocuments(ctx, bson.M{
		"roleName":           bson.M{"$in": roleNames},
		"apiPathPermissions": permission,
	}, options.Count().SetLimit(1))
	return err == nil && n > 0, err
}
