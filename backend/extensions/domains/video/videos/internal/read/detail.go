package read

import (
	"context"
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
)

func readVideoUID(value any) int64 {
	switch n := value.(type) {
	case json.Number:
		if id, err := n.Int64(); err == nil {
			return id
		}
		if id, err := n.Float64(); err == nil {
			return int64(id)
		}
	case int32:
		return int64(n)
	case int64:
		return n
	case float64:
		return int64(n)
	}
	return -1
}

type DetailState uint8

const (
	DetailsUnavailable DetailState = iota
	NoVideo
	NoUploader
	NoSessionData
	VisibilityUnknown
	Restricted
	Loaded
)

type Engagement struct {
	Self, Following bool
	Votes           Ballot
}
type Visit struct{ Watch, History, Following, Votes error }
type DetailResult struct {
	State DetailState
	Video Row
	Visibility
	Viewer *Engagement
	Visit  Visit
	Err    error
}

func (v Service) Detail(ctx context.Context, id int64, uuid, token string) DetailResult {
	row, err := v.Store.Detail(ctx, id)
	if err != nil {
		if fault.Is(err, api.ErrNotFound) {
			return DetailResult{State: NoVideo}
		}
		return DetailResult{State: DetailsUnavailable, Err: err}
	}
	author, _ := row["uploaderUUID"].(string)
	info, ok := row["uploaderInfo"].(map[string]any)
	if !ok {
		return DetailResult{State: NoUploader}
	}
	uid, valid, err := v.session(ctx, uuid, token)
	if err != nil {
		return DetailResult{State: NoSessionData, Err: err}
	}
	result := DetailResult{State: Loaded, Video: row}
	if !valid {
		return result
	}
	result.Visibility, err = v.visibility(ctx, uuid, author, readVideoUID(info["uid"]))
	if err != nil {
		return DetailResult{State: VisibilityUnknown, Visibility: result.Visibility, Err: err}
	}
	if result.IsBlocked {
		return DetailResult{State: Restricted, Visibility: result.Visibility}
	}
	if uid > 0 && admission.AllowOrigin(ctx, v.Admission, admission.Guarded) {
		now := clock.Now(v.Clock)
		if id != 0 {
			result.Visit.Watch = v.History.RecordWatch(ctx, uuid, uid, id, now)
		}
		result.Visit.History = v.History.RecordHistory(ctx, uuid, uid, id, now)
	}
	following, err := v.Following.IsFollowing(ctx, uuid, author)
	result.Visit.Following = err
	votes, err := v.Votes.Votes(ctx, id, uuid)
	result.Visit.Votes = err
	result.Viewer = &Engagement{Self: uuid == author, Following: result.Visit.Following == nil && following, Votes: votes}
	return result
}
