package store

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store/visibility"
)

type Visibility struct {
	Observer telemetry.Observer
	DB       Database
	Accounts visibility.AccountReader
}

func (v Visibility) BlockRelations(ctx context.Context, viewer, target string, uid int64) (bool, bool, bool, error) {
	s, err := BlockRelations(ctx, v.DB.Database(), viewer, target, uid)
	return s.Blocked, s.ByOther, s.Hidden, err
}
func (v Visibility) ForHint(ctx context.Context, uid int64, hint string) (api.RuleSet, error) {
	return visibility.Facts(ctx, v.DB.Database(), v.Accounts, visibility.BlockHomepage, visibility.BlockViewer{UID: uid, BootstrapHint: hint}, v.Observer)
}
func (v Visibility) ForSession(ctx context.Context, uuid, token string) (api.RuleSet, error) {
	return visibility.Facts(ctx, v.DB.Database(), v.Accounts, visibility.BlockComments, visibility.BlockViewer{UUID: uuid, Token: token}, v.Observer)
}
