package api

import "github.com/reina0721/dokidoki/backend/contracts/domain"

import "context"

// RelationshipPrivacy exposes the persisted visibility settings used by
// the owner of follow and follower lists.
type RelationshipPrivacy interface {
	RelationshipPrivacy(context.Context, string) ([]struct{ Key, Visibility string }, error)
}

// InteractionPrivacy is the unnamed struct alias exposed via profiles.interaction-privacy@1
// so sibling domains enforce fine-grained messaging, mention, timeline, download, watermark,
// and crawler indexing policies without cross-domain Go imports.
type InteractionPrivacy = domain.InteractionPrivacy

type InteractionPrivacyReader interface {
	InteractionPrivacy(ctx context.Context, accountID string) (InteractionPrivacy, error)
}
