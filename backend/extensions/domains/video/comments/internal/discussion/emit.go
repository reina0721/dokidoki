package discussion

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
)

func (s Service) EmitComment(ctx context.Context, uuid string, in Input) Emission {
	uid, state := s.mayPost(ctx, *in.VideoID, uuid)
	if state != MayPost {
		return Emission{State: state}
	}
	row, err := s.Store.Publish(ctx, uuid, uid, *in.VideoID, in.Text)
	if errors.Is(err, api.ErrCommentSender) {
		return Emission{State: SenderUnresolved}
	}
	if err != nil {
		return Emission{State: InsertFailed}
	}
	return Emission{State: Sent, Comment: row}
}
