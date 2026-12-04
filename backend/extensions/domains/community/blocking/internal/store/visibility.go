package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store/visibility"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type Visibility struct {
	Observer telemetry.Observer
	DB       dbconn.Connection
}

func (v Visibility) BlockRelations(ctx context.Context, viewer, target string, uid int64) (bool, bool, bool, error) {
	s, err := BlockRelations(ctx, dbconn.Database(v.DB), viewer, target, uid)
	return s.Blocked, s.ByOther, s.Hidden, err
}

func (v Visibility) ForAccount(ctx context.Context, accountID string) (api.RuleSet, error) {
	return visibility.FactsForAccount(ctx, dbconn.Database(v.DB), accountID, v.Observer)
}
