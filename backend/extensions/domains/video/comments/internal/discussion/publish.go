package discussion

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
)

type Sender interface {
	CommentSender(context.Context, int64) (map[string]any, error)
}
type Records interface {
	InsertComment(context.Context, string, int64, float64, string, int64) (api.Comment, error)
	RemoveComment(context.Context, string, int64, float64, string, bool) error
	Vote(context.Context, int64, int64, string, string, bool, bool) (bool, error)
}

// ErrFloorContended requests one fresh allocation when two transactions
// concurrently discover a missing sequence. All other errors retain their cause.
var ErrFloorContended = errors.New("comment sequence initialized concurrently")

type Writes struct {
	Records
	Transactions transaction.Transactor
	Profiles     Sender
	Clock        clock.Source
}

func (w Writes) Publish(ctx context.Context, uuid string, uid int64, video float64, text string) (api.Comment, error) {
	var out api.Comment
	create := func(tx context.Context) error {
		row, e := w.Records.InsertComment(tx, uuid, uid, video, text, clock.Now(w.Clock).UnixMilli())
		if e != nil {
			return e
		}
		sender, e := w.Profiles.CommentSender(tx, uid)
		if errors.Is(e, transaction.ErrNotFound) || (sender == nil && e == nil) {
			return api.ErrCommentSender
		}
		if e != nil {
			return e
		}
		visible := make(map[string]any, len(sender))
		for k, v := range sender {
			if k != "_id" {
				visible[k] = v
			}
		}
		value, e := json.Marshal(visible)
		if e != nil {
			value = json.RawMessage{0xff}
		}
		row.User = value
		row.Upvoted = new(false)
		row.Downvoted = new(false)
		out = row
		return nil
	}
	e := w.Transactions.Within(ctx, create)
	if errors.Is(e, ErrFloorContended) {
		e = w.Transactions.Within(ctx, create)
	}
	if e != nil {
		return api.Comment{}, e
	}
	return out, nil
}
