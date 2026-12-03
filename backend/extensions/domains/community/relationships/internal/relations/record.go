package relations

import (
	"encoding/json"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
)

type failure struct {
	code  string
	cause error
}

func (f failure) Error() string               { return f.cause.Error() }
func (f failure) RelationshipFailure() string { return f.code }

var (
	ErrOriginDenied   = failure{"origin", errors.New("relationship origin denied")}
	ErrFollowTarget   = failure{"target", errors.New("follow target not found")}
	ErrFollowSelf     = failure{"self", errors.New("self follow")}
	ErrFollowExists   = failure{"exists", errors.New("already following")}
	ErrFollowMissing  = failure{"missing", errors.New("missing or ambiguous relationship")}
	ErrFollowArchive  = failure{"archive", errors.New("could not archive relationship")}
	ErrFollowPrivate  = failure{"private", errors.New("relationship list is private")}
	ErrInvalidSession = failure{"session", errors.New("invalid relationship session")}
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
	ID       json.RawMessage
	Avatar   json.RawMessage
	Created  json.RawMessage
	UID      json.RawMessage
	Nickname json.RawMessage
	Username json.RawMessage
}
