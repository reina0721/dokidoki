package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/pats/api"
)

type patDoc struct {
	TokenID     string   `store:"tokenId"`
	AccountID   string   `store:"accountId"`
	UID         int64    `store:"uid"`
	Name        string   `store:"name"`
	TokenPrefix string   `store:"tokenPrefix"`
	TokenHash   string   `store:"tokenHash"`
	Scopes      []string `store:"scopes"`
	ExpiresAt   int64    `store:"expiresAt"`
	LastUsedAt  *int64   `store:"lastUsedAt,omitempty"`
	CreatedAt   int64    `store:"createdAt"`
	RevokedAt   *int64   `store:"revokedAt,omitempty"`
}

func (d patDoc) toAPI() api.TokenRecord {
	var lastUsed, revoked *int64
	if d.LastUsedAt != nil {
		v := *d.LastUsedAt
		lastUsed = &v
	}
	if d.RevokedAt != nil {
		v := *d.RevokedAt
		revoked = &v
	}
	return api.TokenRecord{
		TokenID:     d.TokenID,
		AccountID:   d.AccountID,
		UID:         d.UID,
		Name:        d.Name,
		TokenPrefix: d.TokenPrefix,
		TokenHash:   d.TokenHash,
		Scopes:      slices.Clone(d.Scopes),
		ExpiresAt:   d.ExpiresAt,
		LastUsedAt:  lastUsed,
		CreatedAt:   d.CreatedAt,
		RevokedAt:   revoked,
	}
}
