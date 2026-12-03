package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"strconv"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

func indexSource(row map[string]any) publication.IndexSource {
	var source publication.IndexSource
	for _, field := range []struct {
		key  string
		dest *json.RawMessage
	}{
		{"title", &source.Title}, {"description", &source.Description}, {"videoCategory", &source.Category}, {"videoTagList", &source.Tags},
	} {
		if v, ok := row[field.key]; ok {
			data, err := json.Marshal(v)
			if err != nil {
				source.EncodingError = err
				break
			}
			*field.dest = data
		}
	}
	return source
}

// IndexCompletionContext preserves the request cause and cancellation but keeps
// durable bookkeeping and truth reads outside an embedding's uncommitted session.
func (w Writer) IndexCompletionContext(ctx context.Context) (context.Context, bool) {
	session := mongo.SessionFromContext(ctx)
	if session == nil {
		return ctx, true
	}
	return mongo.NewSessionContext(ctx, nil), !session.TransactionRunning()
}

func (w Writer) ChangeIndex(ctx context.Context, id, uid int64, token string, change publication.Change, apply publication.ApplyIndex) (bool, error) {
	changed := false
	err := w.Tx.Within(ctx, func(tx context.Context) error {
		changed = false // each retry measures its own locked preimage
		var actor string
		if change != publication.Reconcile {
			var err error
			actor, err = w.Actor(tx, uid, token)
			if err != nil {
				return err
			}
		}
		video, err := w.LockVideo(tx, id, change == publication.Remove)
		if errors.Is(err, api.ErrNotFound) && change == publication.Reconcile {
			return apply(tx, publication.IndexSource{}, false)
		}
		if err != nil {
			return err
		}
		published := video.Row["pendingReview"] == false
		switch change {
		case publication.Approve:
			changed = !published
			if err := video.Approve(tx); err != nil {
				return err
			}
			published = true
		case publication.Remove:
			changed = true
			if err := w.Archive(tx, video, uid, actor, func() time.Time { return clock.Now(w.Clock) }); err != nil {
				return err
			}
			published = false
		}
		if w.References != nil && change != publication.Reconcile {
			stage := "approved"
			if change == publication.Remove {
				stage = "archived"
			}
			if err := w.References.Mark(tx, "video/"+strconv.FormatInt(id, 10), stage); err != nil {
				return err
			}
		}
		var source publication.IndexSource
		if published {
			source = indexSource(video.Row)
		}
		if err := apply(tx, source, published); err != nil {
			return err
		}
		if change == publication.Remove {
			return nil
		}
		return video.RestoreLock(tx)
	})
	return err == nil && changed, err
}
