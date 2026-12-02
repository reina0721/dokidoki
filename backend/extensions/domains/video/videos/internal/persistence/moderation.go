package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"time"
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

func (w Writer) ChangeIndex(ctx context.Context, id, uid int64, token string, change publication.Change, apply publication.ApplyIndex) error {
	return w.Tx.Within(ctx, func(tx context.Context) error {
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
			if err := video.Approve(tx); err != nil {
				return err
			}
			published = true
		case publication.Remove:
			if err := w.Archive(tx, video, uid, actor, time.Now); err != nil {
				return err
			}
			published = false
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
}
