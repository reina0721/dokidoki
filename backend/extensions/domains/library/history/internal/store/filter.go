package store

import (
	"context"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
)

// ProfileCard matches profiles.cards@1 via unnamed struct alias (zero cross-domain Go import).
type ProfileCard = struct {
	AccountID string
	UID       int64
	Username  string
	Nickname  string
	Avatar    string
	Signature string
	Gender    string
}

type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

// VideoCard matches videos.cards@1 via unnamed struct alias.
type VideoCard = struct {
	VideoUUID       string
	VideoID         int64
	Title           string
	Cover           string
	Duration        float64
	AuthorAccountID string
	AuthorUID       int64
}

type VideoCards interface {
	BatchByRefs(ctx context.Context, refs []string) (map[string]VideoCard, error)
}

type Filter struct {
	store    datastore.Store
	observer telemetry.Observer
	profiles ProfileCards
	videos   VideoCards
}

func NewFilter(store datastore.Store, observer telemetry.Observer, profiles ProfileCards, videos VideoCards) Filter {
	return Filter{store: store, observer: observer, profiles: profiles, videos: videos}
}

func (f Filter) List(ctx context.Context, q api.ListQuery) (items []api.Entry, total int64, err error) {
	if f.observer != nil {
		start := time.Now()
		defer func() { telemetry.RecordQueryWork(ctx, f.observer, start, err) }()
	}
	col, err := collection(f.store, "browsing-histories")
	if err != nil {
		return nil, 0, err
	}
	conds := []datastore.Filter{datastore.Eq("accountId", q.AccountID)}
	if q.TargetType != "" {
		conds = append(conds, datastore.Eq("targetType", q.TargetType))
	}
	if term := strings.TrimSpace(q.Query); term != "" {
		// ReDoS-safe literal substring match across all datastore engines.
		conds = append(conds, datastore.Contains("title", term, true))
	}
	filter := datastore.And(conds...)
	total, err = col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Entry{}, 0, nil
	}
	skip := int64((q.Page - 1) * q.PageSize)
	var docs []historyDoc
	err = col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("updatedAt"), datastore.Asc("targetId")},
		Skip:  skip,
		Limit: int64(q.PageSize),
	}, &docs)
	if err != nil {
		return nil, 0, err
	}
	items = make([]api.Entry, 0, len(docs))
	var videoRefs []string
	for _, d := range docs {
		items = append(items, toAPIEntry(d))
		if d.TargetType == api.TargetVideo && d.TargetID != "" {
			videoRefs = append(videoRefs, d.TargetID)
		}
	}
	if f.videos != nil && len(videoRefs) > 0 {
		cards, cardErr := f.videos.BatchByRefs(ctx, videoRefs)
		if cardErr == nil && len(cards) > 0 {
			var authorIDs []string
			for i := range items {
				if items[i].TargetType != api.TargetVideo {
					continue
				}
				if vc, ok := cards[items[i].TargetID]; ok {
					if vc.Title != "" {
						items[i].Title = vc.Title
					}
					items[i].Image = vc.Cover
					items[i].Duration = vc.Duration
					items[i].UploaderUID = vc.AuthorUID
					if vc.AuthorAccountID != "" {
						authorIDs = append(authorIDs, vc.AuthorAccountID)
					}
				}
			}
			if f.profiles != nil && len(authorIDs) > 0 {
				if authors, pErr := f.profiles.BatchByAccountIDs(ctx, authorIDs); pErr == nil {
					for i := range items {
						if vc, ok := cards[items[i].TargetID]; ok {
							if p, ok := authors[vc.AuthorAccountID]; ok {
								items[i].Uploader = p.Username
								if items[i].UploaderUID == 0 {
									items[i].UploaderUID = p.UID
								}
							}
						}
					}
				}
			}
		}
	}
	return items, total, nil
}
