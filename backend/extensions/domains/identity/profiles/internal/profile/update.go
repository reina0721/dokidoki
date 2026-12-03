package profile

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/fields"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
)

func (s Service) Update(ctx context.Context, actor string, patch Fields) Outcome {
	name, ok := patch["username"].(string)
	if !ok {
		return Outcome{Code: InvalidPatch}
	}
	name = NormalizeUsername(name)
	if name != "" {
		check := s.Username(ctx, name, actor)
		if check.Code == NameLookupFailed {
			return Outcome{Code: UpdateNameLookupFailed, Cause: check.Cause}
		}
		if check.Code != NameAvailable {
			return Outcome{Code: UpdateNameUnavailable}
		}
	}
	if nick, _ := patch["userNickname"].(string); nick != "" && !validProfileName(nick) {
		return Outcome{Code: InvalidNickname}
	}
	if signature, _ := patch["signature"].(string); profileLength(signature) > 200 {
		return Outcome{Code: SignatureTooLong}
	}
	_, uid, err := s.Accounts.ProfileAccount(ctx, identity.Subject{UUID: actor}, "")
	if err != nil {
		return Outcome{Cause: err, Code: UpdateSessionDenied}
	}
	patch["username"] = name
	patch["isUpdatedAfterReview"] = true
	patch["editOperatorUUID"] = actor
	patch["editDateTime"] = clock.Now(s.Clock).UnixMilli()
	row, err := s.Store.SaveProfile(ctx, actor, uid, fields.WithIDs(patch))
	if err != nil {
		return Outcome{Cause: err, Code: UpdateFailed}
	}
	return Outcome{Code: ProfileUpdated, Document: row}
}
