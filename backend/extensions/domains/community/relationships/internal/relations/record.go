package relations

import (
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
)

type failure struct{ code, message string }

func (f failure) Error() string               { return f.message }
func (f failure) RelationshipFailure() string { return f.code }

var (
	ErrOriginDenied   = failure{"origin", "relationship origin denied"}
	ErrFollowTarget   = failure{"target", "follow target not found"}
	ErrFollowSelf     = failure{"self", "self follow"}
	ErrFollowExists   = failure{"exists", "already following"}
	ErrFollowMissing  = failure{"missing", "missing or ambiguous relationship"}
	ErrFollowArchive  = failure{"archive", "could not archive relationship"}
	ErrFollowPrivate  = failure{"private", "relationship list is private"}
	ErrInvalidSession = failure{"session", "invalid relationship session"}
)

func failed(err error, cause failure) bool {
	decision, ok := fault.As[interface {
		error
		RelationshipFailure() string
	}](err)
	return ok && decision.RelationshipFailure() == cause.code
}

// Row includes exactly the projection returned by the legacy list. Missing
// fields stay absent and an explicit JSON null is retained, including for
// left-joined followings that have no matching profile.
type Row = struct {
	ID       json.RawMessage `json:"_id,omitempty"`
	Avatar   json.RawMessage `json:"avatar,omitempty"`
	Created  json.RawMessage `json:"followingCreateTime,omitempty"`
	UID      json.RawMessage `json:"uid,omitempty"`
	Nickname json.RawMessage `json:"userNickname,omitempty"`
	Username json.RawMessage `json:"username,omitempty"`
}
