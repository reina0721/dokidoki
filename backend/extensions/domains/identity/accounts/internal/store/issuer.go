package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

// LockIssuer verifies the issuer account and session token in accounts' own routed store
// without sharing a database transaction with domains.invitations.
func (s *Store) LockIssuer(ctx context.Context, uid int64, token string) (string, int64, func() error, error) {
	opCtx := s.store.DetachTx(ctx)
	conds := []datastore.Filter{datastore.Eq("uid", uid)}
	if token != "" {
		conds = append(conds, datastore.Eq("token", token))
	}
	var issuer struct {
		UUID    string `store:"UUID"`
		Created int64  `store:"userCreateDateTime"`
	}
	err := s.accounts().FindOne(
		opCtx,
		datastore.And(conds...),
		datastore.FindOneOptions{Projection: []string{"UUID", "userCreateDateTime"}},
		&issuer,
	)
	if err != nil {
		return "", 0, nil, normalizeMissing(err)
	}
	return issuer.UUID, issuer.Created, func() error { return nil }, nil
}
