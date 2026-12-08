package store

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/watch"
)

func watchDocuments(o watch.Observation) (datastore.Filter, datastore.Mutation) {
	start, _ := o.Window()
	now := o.At.UnixMilli()
	match := datastore.And(
		datastore.Eq("accountId", o.UUID),
		datastore.Eq("videoId", o.Video),
		datastore.Eq("watchDay", start),
	)
	mut := datastore.NewMutation().
		SetOnInsert("accountId", o.UUID).
		SetOnInsert("uid", o.UID).
		SetOnInsert("videoId", o.Video).
		SetOnInsert("watchDay", start).
		SetOnInsert("watchDateTime", now).
		SetOnInsert("createdAt", now)
	return match, mut
}

func (w Writer) RecordWatch(ctx context.Context, accountID string, uid, videoID int64, now time.Time) error {
	return w.Write(ctx, watch.Observation{UUID: accountID, UID: uid, Video: videoID, At: now})
}

func (w Writer) Write(ctx context.Context, o watch.Observation) error {
	match, mut := watchDocuments(o)
	coll, err := collection(w.store, "video-watch-records")
	if err != nil {
		return err
	}
	_, err = coll.UpdateOne(w.store.DetachTx(ctx), match, mut, true)
	if errors.Is(err, datastore.ErrDuplicateKey) {
		return nil
	}
	return err
}

func (w Writer) Independent(ctx context.Context) bool { return transaction.OwnerFrom(ctx) != "" }

func (w Writer) Shared(ctx context.Context, o watch.Observation, seal func() bool) (bool, error) {
	coll, err := collection(w.store, "video-watch-records")
	if err != nil {
		return false, err
	}
	match, mut := watchDocuments(o)
	writeCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	result, err := coll.UpdateOne(writeCtx, match, mut, true)
	cancel()
	return confirmWatch(ctx, coll, match, mut, result, err, seal())
}

func confirmWatch(ctx context.Context, coll datastore.Collection, match datastore.Filter, mut datastore.Mutation, result datastore.UpdateResult, err error, joined bool) (bool, error) {
	if err == nil && (result.Upserted == 1 || !joined) {
		return true, nil
	}
	if errors.Is(err, datastore.ErrDuplicateKey) {
		return true, nil
	}
	if err != nil && !unknownWatch(err) {
		return false, err
	}
	readCtx, finish := context.WithTimeout(ctx, 2*time.Second)
	defer finish()
	count, readErr := coll.Count(readCtx, match)
	if readErr != nil {
		return false, readErr
	}
	if count == 0 {
		if err != nil {
			return false, err
		}
		return false, errors.New("watch record disappeared before confirmation")
	}
	if count > 1 && err != nil {
		retryCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		_, retryErr := coll.UpdateOne(retryCtx, match, mut, true)
		return false, retryErr
	}
	return count >= 1, nil
}

func unknownWatch(err error) bool {
	return errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, datastore.ErrUnavailable) ||
		errors.Is(err, transaction.ErrCommitUnconfirmed)
}

func (w Writer) RecordHistory(ctx context.Context, accountID string, uid, videoID int64, now time.Time) error {
	return w.RecordHistoryWithTitle(ctx, accountID, uid, videoID, "", now)
}

func (w Writer) RecordHistoryWithTitle(ctx context.Context, accountID string, uid, videoID int64, title string, now time.Time) error {
	in := api.UpsertInput{
		AccountID:  accountID,
		UID:        uid,
		TargetType: api.TargetVideo,
		TargetID:   strconv.FormatInt(videoID, 10),
		Now:        now.UnixMilli(),
	}
	if title != "" {
		in.Title = &title
	}
	_, err := w.Upsert(ctx, in)
	return err
}
