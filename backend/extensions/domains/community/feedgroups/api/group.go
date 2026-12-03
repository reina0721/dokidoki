package api

import (
	"encoding/json"
	"errors"
)

// Full historical mutation receipts can carry owner-defined extra fields.
type Group struct {
	ID       json.RawMessage
	Revision json.RawMessage
	UUID     json.RawMessage
	Owner    json.RawMessage
	Name     json.RawMessage
	Members  json.RawMessage
	Cover    json.RawMessage
	Edited   json.RawMessage
	Created  json.RawMessage
	Updated  json.RawMessage
	Extra    map[string]json.RawMessage
}

var ErrMissing = errors.New("feed group unavailable")
var ErrMembers = errors.New("unresolved feed group member")
var ErrCapacity = errors.New("feed group at capacity")
