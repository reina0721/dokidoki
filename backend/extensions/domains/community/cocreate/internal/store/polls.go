package store

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
)

var errPollTallyConflict = errors.New("cocreate: concurrent poll tally update")

const maxPollVoteCasRetries = 32

func (s *CocreateStore) CreatePoll(ctx context.Context, in api.CreatePollInput) (api.Poll, error) {
	ds, err := s.store()
	if err != nil {
		return api.Poll{}, err
	}
	now := s.nowMillis(in.Now)
	pollID, err := s.newUUID(now)
	if err != nil {
		return api.Poll{}, err
	}
	opts := make([]api.PollOption, len(in.Options))
	for i, o := range in.Options {
		optID := o.OptionID
		if optID == "" {
			optID = "opt_" + strconv.Itoa(i+1)
		}
		opts[i] = api.PollOption{
			OptionID:  optID,
			Text:      o.Text,
			ImageKey:  o.ImageKey,
			VoteCount: 0,
		}
	}
	// Validate and attach poll option images outside any local transaction to honor single-leaf tx boundaries.
	attachedSlots, err := s.attachPollOptionImages(ctx, in.CreatorAccountID, pollID, opts)
	if err != nil {
		return api.Poll{}, err
	}

	poll := api.Poll{
		PollID:                pollID,
		CreatorAccountID:      in.CreatorAccountID,
		CreatorUID:            in.CreatorUID,
		Title:                 in.Title,
		Description:           in.Description,
		SelectionMode:         in.SelectionMode,
		MinChoices:            in.MinChoices,
		MaxChoices:            in.MaxChoices,
		Options:               opts,
		Anonymous:             in.Anonymous,
		HideResultsBeforeVote: in.HideResultsBeforeVote,
		ClosesAt:              in.ClosesAt,
		TotalVoters:           0,
		TotalVotes:            0,
		Status:                api.PollStatusOpen,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	if err := ds.Collection(colPolls).InsertOne(ctx, toPollDoc(poll)); err != nil {
		s.detachPollOptionImages(ctx, in.CreatorAccountID, pollID, attachedSlots)
		return api.Poll{}, err
	}
	return poll, nil
}

func (s *CocreateStore) ListPolls(ctx context.Context, q api.ListPollsQuery) ([]api.Poll, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	var clauses []datastore.Filter
	if q.Status != "" {
		clauses = append(clauses, datastore.Eq("status", q.Status))
	}
	if q.CreatorUID > 0 {
		clauses = append(clauses, datastore.Eq("creatorUid", q.CreatorUID))
	}
	filter := datastore.And(clauses...)
	total, err := ds.Collection(colPolls).Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize, 20, 100)
	skip := int64((page - 1) * pageSize)
	var docs []pollDoc
	if err := ds.Collection(colPolls).Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("pollId")},
			Skip:  skip,
			Limit: int64(pageSize),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}
	out := make([]api.Poll, len(docs))
	for i, d := range docs {
		out[i] = fromPollDoc(d)
	}
	return out, total, nil
}

func (s *CocreateStore) GetPoll(ctx context.Context, pollID string) (api.Poll, error) {
	ds, err := s.store()
	if err != nil {
		return api.Poll{}, err
	}
	var doc pollDoc
	err = ds.Collection(colPolls).FindOne(ctx, datastore.Eq("pollId", pollID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Poll{}, api.ErrNotFound
	}
	if err != nil {
		return api.Poll{}, err
	}
	return fromPollDoc(doc), nil
}

func (s *CocreateStore) BatchGetPolls(ctx context.Context, pollIDs []string) (map[string]api.Poll, error) {
	out := make(map[string]api.Poll, len(pollIDs))
	if len(pollIDs) == 0 {
		return out, nil
	}
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	var docs []pollDoc
	if err := ds.Collection(colPolls).Find(ctx, datastore.In("pollId", pollIDs), datastore.FindOptions{}, &docs); err != nil {
		return nil, err
	}
	for _, d := range docs {
		out[d.PollID] = fromPollDoc(d)
	}
	return out, nil
}

func (s *CocreateStore) GetPollVote(ctx context.Context, pollID, accountID string) (api.PollVote, bool, error) {
	if accountID == "" {
		return api.PollVote{}, false, nil
	}
	ds, err := s.store()
	if err != nil {
		return api.PollVote{}, false, err
	}
	var doc pollVoteDoc
	err = ds.Collection(colPollVotes).FindOne(
		ctx,
		datastore.And(datastore.Eq("pollId", pollID), datastore.Eq("accountId", accountID)),
		datastore.FindOneOptions{},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.PollVote{}, false, nil
	}
	if err != nil {
		return api.PollVote{}, false, err
	}
	return fromPollVoteDoc(doc), true, nil
}

func (s *CocreateStore) BatchGetPollVotesByAccount(ctx context.Context, pollIDs []string, accountID string) (map[string]api.PollVote, error) {
	out := make(map[string]api.PollVote, len(pollIDs))
	if accountID == "" || len(pollIDs) == 0 {
		return out, nil
	}
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	var docs []pollVoteDoc
	if err := ds.Collection(colPollVotes).Find(
		ctx,
		datastore.And(datastore.In("pollId", pollIDs), datastore.Eq("accountId", accountID)),
		datastore.FindOptions{},
		&docs,
	); err != nil {
		return nil, err
	}
	for _, d := range docs {
		out[d.PollID] = fromPollVoteDoc(d)
	}
	return out, nil
}

func (s *CocreateStore) CastPollVote(ctx context.Context, in api.CastVoteInput) (api.Poll, api.PollVote, error) {
	ds, err := s.store()
	if err != nil {
		return api.Poll{}, api.PollVote{}, err
	}
	now := s.nowMillis(in.Now)
	var updatedPoll api.Poll
	var savedVote api.PollVote

	for attempt := 0; attempt < maxPollVoteCasRetries; attempt++ {
		err = ds.WithinTx(ctx, func(txCtx context.Context) error {
			var pDoc pollDoc
			if fErr := ds.Collection(colPolls).FindOne(txCtx, datastore.Eq("pollId", in.PollID), datastore.FindOneOptions{}, &pDoc); fErr != nil {
				if errors.Is(fErr, datastore.ErrNotFound) {
					return api.ErrNotFound
				}
				return fErr
			}
			if pDoc.Status != api.PollStatusOpen || (pDoc.ClosesAt > 0 && now >= pDoc.ClosesAt) {
				return api.ErrPollClosed
			}
			validOpts := make(map[string]int, len(pDoc.Options))
			for idx, o := range pDoc.Options {
				validOpts[o.OptionID] = idx
			}
			chosen := make([]string, 0, len(in.OptionIDs))
			for _, id := range in.OptionIDs {
				if _, ok := validOpts[id]; !ok {
					return api.ErrInvalidInput
				}
				if !slices.Contains(chosen, id) {
					chosen = append(chosen, id)
				}
			}
			if len(chosen) < pDoc.MinChoices || len(chosen) > pDoc.MaxChoices {
				return api.ErrInvalidInput
			}

			vote := api.PollVote{
				PollID:    in.PollID,
				AccountID: in.AccountID,
				UID:       in.UID,
				OptionIDs: chosen,
				CreatedAt: now,
			}
			if insErr := ds.Collection(colPollVotes).InsertOne(txCtx, toPollVoteDoc(vote)); insErr != nil {
				if errors.Is(insErr, datastore.ErrDuplicateKey) {
					return api.ErrPollAlreadyVoted
				}
				return insErr
			}

			nextOpts := slices.Clone(pDoc.Options)
			for _, optID := range chosen {
				nextOpts[validOpts[optID]].VoteCount++
			}

			var after pollDoc
			updErr := ds.Collection(colPolls).FindOneAndUpdate(
				txCtx,
				datastore.And(
					datastore.Eq("pollId", in.PollID),
					datastore.Eq("status", api.PollStatusOpen),
					datastore.Eq("totalVoters", pDoc.TotalVoters),
				),
				datastore.NewMutation().
					Set("options", nextOpts).
					Inc("totalVoters", int64(1)).
					Inc("totalVotes", int64(len(chosen))).
					Set("updatedAt", now),
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&after,
			)
			if updErr != nil {
				if errors.Is(updErr, datastore.ErrNotFound) {
					var latest pollDoc
					if rErr := ds.Collection(colPolls).FindOne(txCtx, datastore.Eq("pollId", in.PollID), datastore.FindOneOptions{}, &latest); rErr != nil {
						if errors.Is(rErr, datastore.ErrNotFound) {
							return api.ErrNotFound
						}
						return rErr
					}
					if latest.Status != api.PollStatusOpen {
						return api.ErrPollClosed
					}
					return errPollTallyConflict
				}
				return updErr
			}
			updatedPoll = fromPollDoc(after)
			savedVote = vote
			return nil
		})
		if errors.Is(err, errPollTallyConflict) {
			continue
		}
		break
	}
	if err != nil {
		if errors.Is(err, errPollTallyConflict) {
			return api.Poll{}, api.PollVote{}, api.ErrConflict
		}
		return api.Poll{}, api.PollVote{}, err
	}
	return updatedPoll, savedVote, nil
}

func (s *CocreateStore) ClosePoll(ctx context.Context, pollID, actorAccountID string, isAdmin bool, now int64) (api.Poll, error) {
	ds, err := s.store()
	if err != nil {
		return api.Poll{}, err
	}
	ts := s.nowMillis(now)
	var pDoc pollDoc
	err = ds.Collection(colPolls).FindOne(ctx, datastore.Eq("pollId", pollID), datastore.FindOneOptions{}, &pDoc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Poll{}, api.ErrNotFound
	}
	if err != nil {
		return api.Poll{}, err
	}
	if !isAdmin && pDoc.CreatorAccountID != actorAccountID {
		return api.Poll{}, api.ErrForbidden
	}
	if pDoc.Status == api.PollStatusClosed {
		return api.Poll{}, api.ErrPollClosed
	}
	var after pollDoc
	err = ds.Collection(colPolls).FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("pollId", pollID), datastore.Eq("status", api.PollStatusOpen)),
		datastore.NewMutation().
			Set("status", api.PollStatusClosed).
			Set("closedAt", ts).
			Set("updatedAt", ts),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&after,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Poll{}, api.ErrPollClosed
	}
	if err != nil {
		return api.Poll{}, err
	}
	return fromPollDoc(after), nil
}

func (s *CocreateStore) ListPollVoters(ctx context.Context, pollID string, page, pageSize int) ([]api.PollVote, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	var pDoc pollDoc
	err = ds.Collection(colPolls).FindOne(ctx, datastore.Eq("pollId", pollID), datastore.FindOneOptions{}, &pDoc)
	if errors.Is(err, datastore.ErrNotFound) {
		return nil, 0, api.ErrNotFound
	}
	if err != nil {
		return nil, 0, err
	}
	if pDoc.Anonymous {
		return nil, 0, api.ErrPollAnonymous
	}
	filter := datastore.Eq("pollId", pollID)
	total, err := ds.Collection(colPollVotes).Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	p, ps := normalizePage(page, pageSize, 20, 100)
	var docs []pollVoteDoc
	if err := ds.Collection(colPollVotes).Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Asc("accountId")},
			Skip:  int64((p - 1) * ps),
			Limit: int64(ps),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}
	out := make([]api.PollVote, len(docs))
	for i, d := range docs {
		out[i] = fromPollVoteDoc(d)
	}
	return out, total, nil
}

func normalizePage(page, pageSize, defSize, maxSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = defSize
	}
	if pageSize > maxSize {
		pageSize = maxSize
	}
	return page, pageSize
}
