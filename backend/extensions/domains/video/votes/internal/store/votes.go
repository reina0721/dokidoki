package store

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
)

const (
	summaryCacheName       = "votes-summary"
	summaryCacheTTL        = 5 * time.Second
	summaryCacheMaxEntries = 8192
	maxVoteUpsertRetries   = 4
)

type ResolvedVideo = struct {
	VideoUUID       string
	VideoID         int64
	ShortCode       string
	AuthorAccountID string
	AuthorUID       int64
	Published       bool
}

type VideoResolver interface {
	Resolve(ctx context.Context, ref string) (ResolvedVideo, bool, error)
}

type BlockRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

type VoteCounts struct {
	Upvotes   int64
	Downvotes int64
}

type VoteStore struct {
	Store        datastore.Store
	Resolver     VideoResolver
	Relations    BlockRelations
	summaryCache hotcache.Namespace
}

func NewVoteStore(st datastore.Store, resolver VideoResolver, relations BlockRelations, factory hotcache.Factory) (*VoteStore, error) {
	var ns hotcache.Namespace
	if factory != nil {
		var err error
		ns, err = factory.Namespace(hotcache.Spec{
			Name:       summaryCacheName,
			MaxEntries: summaryCacheMaxEntries,
			DefaultTTL: summaryCacheTTL,
		})
		if err != nil {
			return nil, err
		}
	}
	return &VoteStore{
		Store:        st,
		Resolver:     resolver,
		Relations:    relations,
		summaryCache: ns,
	}, nil
}

func (s *VoteStore) requireStore() (datastore.Store, error) {
	if s == nil || s.Store == nil {
		return nil, errors.New("votes datastore unavailable")
	}
	return s.Store, nil
}

func (s *VoteStore) loadCounts(ctx context.Context, videoUUID string) (VoteCounts, error) {
	st, err := s.requireStore()
	if err != nil {
		return VoteCounts{}, err
	}
	var doc struct {
		Upvotes   int64 `store:"upvotes"`
		Downvotes int64 `store:"downvotes"`
	}
	err = st.Collection(CountersCollection).FindOne(
		ctx,
		datastore.Eq("_id", videoUUID),
		datastore.FindOneOptions{},
		&doc,
	)
	if err == nil {
		if doc.Upvotes < 0 {
			doc.Upvotes = 0
		}
		if doc.Downvotes < 0 {
			doc.Downvotes = 0
		}
		return VoteCounts{Upvotes: doc.Upvotes, Downvotes: doc.Downvotes}, nil
	}
	if !errors.Is(err, datastore.ErrNotFound) {
		return VoteCounts{}, err
	}
	votes := st.Collection(VotesCollection)
	up, err := votes.Count(ctx, datastore.And(
		datastore.Eq("videoUuid", videoUUID),
		datastore.Eq("direction", api.DirectionUp),
	))
	if err != nil {
		return VoteCounts{}, err
	}
	down, err := votes.Count(ctx, datastore.And(
		datastore.Eq("videoUuid", videoUUID),
		datastore.Eq("direction", api.DirectionDown),
	))
	if err != nil {
		return VoteCounts{}, err
	}
	return VoteCounts{Upvotes: up, Downvotes: down}, nil
}

func (s *VoteStore) Summary(ctx context.Context, videoUUID, viewerAccountID string) (upvotes, downvotes int64, viewerVote string, err error) {
	var counts VoteCounts
	if s.summaryCache != nil && videoUUID != "" {
		counts, err = hotcache.GetOrLoad(ctx, s.summaryCache, videoUUID, func(loadCtx context.Context) (VoteCounts, error) {
			return s.loadCounts(loadCtx, videoUUID)
		})
	} else {
		counts, err = s.loadCounts(ctx, videoUUID)
	}
	if err != nil {
		return 0, 0, "", err
	}
	if viewerAccountID != "" {
		st, vErr := s.requireStore()
		if vErr != nil {
			return 0, 0, "", vErr
		}
		var row struct {
			Direction string `store:"direction"`
		}
		e := st.Collection(VotesCollection).FindOne(
			ctx,
			datastore.And(
				datastore.Eq("videoUuid", videoUUID),
				datastore.Eq("accountId", viewerAccountID),
			),
			datastore.FindOneOptions{Projection: []string{"direction"}},
			&row,
		)
		if e == nil {
			viewerVote = row.Direction
		} else if !errors.Is(e, datastore.ErrNotFound) {
			return 0, 0, "", e
		}
	}
	return counts.Upvotes, counts.Downvotes, viewerVote, nil
}

func (s *VoteStore) resolvePublished(ctx context.Context, ref string) (ResolvedVideo, error) {
	if s.Resolver == nil {
		return ResolvedVideo{}, errors.New("video resolver unavailable")
	}
	v, found, err := s.Resolver.Resolve(ctx, ref)
	if err != nil {
		return ResolvedVideo{}, err
	}
	if !found || !v.Published {
		return ResolvedVideo{}, api.ErrVideoNotFound
	}
	return v, nil
}

func voteDelta(prevDir, nextDir string) (deltaUp, deltaDown int64) {
	if prevDir == nextDir {
		return 0, 0
	}
	switch prevDir {
	case api.DirectionUp:
		deltaUp--
	case api.DirectionDown:
		deltaDown--
	}
	switch nextDir {
	case api.DirectionUp:
		deltaUp++
	case api.DirectionDown:
		deltaDown++
	}
	return deltaUp, deltaDown
}

func (s *VoteStore) applyCounterDelta(ctx context.Context, videoUUID string, deltaUp, deltaDown, now int64, upsert bool) (VoteCounts, error) {
	st, err := s.requireStore()
	if err != nil {
		return VoteCounts{}, err
	}
	var out VoteCounts
	err = st.WithinTx(ctx, func(txCtx context.Context) error {
		counters := st.Collection(CountersCollection)
		var cur struct {
			Upvotes   int64 `store:"upvotes"`
			Downvotes int64 `store:"downvotes"`
		}
		findErr := counters.FindOne(txCtx, datastore.Eq("_id", videoUUID), datastore.FindOneOptions{}, &cur)
		if errors.Is(findErr, datastore.ErrNotFound) {
			if !upsert {
				out = VoteCounts{}
				return nil
			}
			up := max(int64(0), deltaUp)
			down := max(int64(0), deltaDown)
			if _, err := counters.UpdateOne(
				txCtx,
				datastore.Eq("_id", videoUUID),
				datastore.NewMutation().
					Set("upvotes", up).
					Set("downvotes", down).
					Set("updatedAt", now),
				true,
			); err != nil {
				return err
			}
			out = VoteCounts{Upvotes: up, Downvotes: down}
			return nil
		}
		if findErr != nil {
			return findErr
		}
		up := max(int64(0), cur.Upvotes+deltaUp)
		down := max(int64(0), cur.Downvotes+deltaDown)
		if _, err := counters.UpdateOne(
			txCtx,
			datastore.Eq("_id", videoUUID),
			datastore.NewMutation().
				Set("upvotes", up).
				Set("downvotes", down).
				Set("updatedAt", now),
			false,
		); err != nil {
			return err
		}
		out = VoteCounts{Upvotes: up, Downvotes: down}
		return nil
	})
	if err != nil {
		return VoteCounts{}, err
	}
	if s.summaryCache != nil {
		s.summaryCache.Delete(videoUUID)
	}
	return out, nil
}

func (s *VoteStore) Vote(ctx context.Context, videoRef, accountID string, uid int64, direction string, now int64) (api.SummaryResult, error) {
	v, err := s.resolvePublished(ctx, videoRef)
	if err != nil {
		return api.SummaryResult{}, err
	}
	if s.Relations != nil && v.AuthorAccountID != "" && v.AuthorAccountID != accountID {
		blocked, byOther, _, bErr := s.Relations.BlockRelations(ctx, accountID, v.AuthorAccountID, v.AuthorUID)
		if bErr != nil {
			return api.SummaryResult{}, bErr
		}
		if blocked || byOther {
			return api.SummaryResult{}, api.ErrBlocked
		}
	}
	st, err := s.requireStore()
	if err != nil {
		return api.SummaryResult{}, err
	}
	col := st.Collection(VotesCollection)
	var prevDir string
	for attempt := 0; attempt < maxVoteUpsertRetries; attempt++ {
		var prev struct {
			Direction string `store:"direction"`
		}
		err = col.FindOneAndUpdate(
			ctx,
			datastore.And(
				datastore.Eq("videoUuid", v.VideoUUID),
				datastore.Eq("accountId", accountID),
			),
			datastore.NewMutation().
				Set("videoId", v.VideoID).
				Set("uid", uid).
				Set("direction", direction).
				Set("updatedAt", now).
				SetOnInsert("videoUuid", v.VideoUUID).
				SetOnInsert("accountId", accountID).
				SetOnInsert("createdAt", now),
			datastore.FindOneAndUpdateOptions{
				Upsert:      true,
				ReturnAfter: false,
				Projection:  []string{"direction"},
			},
			&prev,
		)
		if errors.Is(err, datastore.ErrDuplicateKey) {
			continue
		}
		if errors.Is(err, datastore.ErrNotFound) {
			prevDir = ""
			err = nil
			break
		}
		if err != nil {
			return api.SummaryResult{}, err
		}
		prevDir = prev.Direction
		break
	}
	if err != nil {
		return api.SummaryResult{}, err
	}
	deltaUp, deltaDown := voteDelta(prevDir, direction)
	var counts VoteCounts
	if deltaUp != 0 || deltaDown != 0 {
		counts, err = s.applyCounterDelta(ctx, v.VideoUUID, deltaUp, deltaDown, now, true)
	} else {
		counts, err = s.loadCounts(ctx, v.VideoUUID)
	}
	if err != nil {
		return api.SummaryResult{}, err
	}
	return api.SummaryResult{
		VideoUUID:  v.VideoUUID,
		VideoID:    v.VideoID,
		Upvotes:    counts.Upvotes,
		Downvotes:  counts.Downvotes,
		ViewerVote: direction,
	}, nil
}

func (s *VoteStore) RemoveVote(ctx context.Context, videoRef, accountID string) error {
	v, err := s.resolvePublished(ctx, videoRef)
	if err != nil {
		return err
	}
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	var deleted struct {
		Direction string `store:"direction"`
	}
	err = st.Collection(VotesCollection).FindOneAndDelete(
		ctx,
		datastore.And(
			datastore.Eq("videoUuid", v.VideoUUID),
			datastore.Eq("accountId", accountID),
		),
		datastore.FindOneOptions{Projection: []string{"direction"}},
		&deleted,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	deltaUp, deltaDown := voteDelta(deleted.Direction, "")
	if deltaUp == 0 && deltaDown == 0 {
		return nil
	}
	_, err = s.applyCounterDelta(ctx, v.VideoUUID, deltaUp, deltaDown, time.Now().UnixMilli(), false)
	return err
}
