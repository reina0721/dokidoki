package store

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
)

// Consumer-owned unnamed struct aliases (zero cross-domain Go imports).
type AccountSummary = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
	CreatedAt int64
}

type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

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

type TagCard = struct {
	TagID         int64
	DefaultLocale string
	DisplayName   string
}

type TagCards interface {
	BatchByIDs(ctx context.Context, tagIDs []int64) (map[int64]TagCard, error)
}

// ResolvedTagCard structurally matches tags.resolve@1.0.0 without cross-leaf Go imports.
type ResolvedTagCard = struct {
	TagID           int64
	CanonicalTagID  int64
	DefaultLocale   string
	DisplayName     string
	MergedIntoTagID int64
	Locked          bool
}

// TagResolver structurally matches tags.resolve@1.0.0 without cross-leaf Go imports.
type TagResolver interface {
	CanonicalizeIDs(ctx context.Context, ids []int64) ([]int64, error)
	ExpandQueryIDs(ctx context.Context, ids []int64, includeChildren bool) ([]int64, error)
	BatchCardsLocalized(ctx context.Context, ids []int64, locales []string) (map[int64]ResolvedTagCard, error)
}

type MutualUnfollower interface {
	RemoveMutual(ctx context.Context, aAccountID, bAccountID string) error
}

type BlockStore struct {
	Store       datastore.Store
	Accounts    AccountDirectory
	Profiles    ProfileCards
	Tags        TagCards
	TagResolver TagResolver
	Unfollow    MutualUnfollower
	Cache       api.PolicyCache
	Observer    telemetry.Observer
}

type blockDoc struct {
	RuleID       string `store:"ruleId"`
	Type         string `store:"type"`
	Value        string `store:"value"`
	OperatorUUID string `store:"operatorUUID"`
	OperatorUID  int64  `store:"operatorUid"`
	CreatedAt    int64  `store:"createDateTime"`
	UpdatedAt    int64  `store:"editDateTime"`
}

func publicKindToStorage(kind string) (rules.BlockKind, bool) {
	switch kind {
	case api.KindUser:
		return rules.BlockUser, true
	case api.KindHideUser:
		return rules.BlockHide, true
	case api.KindTag:
		return rules.BlockTag, true
	case api.KindKeyword:
		return rules.BlockKeyword, true
	case api.KindRegex:
		return rules.BlockRegex, true
	default:
		return "", false
	}
}

func storageKindToPublic(kind string) string {
	switch rules.BlockKind(kind) {
	case rules.BlockUser:
		return api.KindUser
	case rules.BlockHide:
		return api.KindHideUser
	case rules.BlockTag:
		return api.KindTag
	case rules.BlockKeyword:
		return api.KindKeyword
	case rules.BlockRegex:
		return api.KindRegex
	default:
		return kind
	}
}

func (s *BlockStore) Create(ctx context.Context, in api.CreateRuleInput) (api.Rule, error) {
	storageKind, ok := publicKindToStorage(in.Kind)
	if !ok {
		return api.Rule{}, errors.New("invalid block kind")
	}
	limit, _ := rules.Limit(storageKind)
	storedVal := in.Value
	var targetUID int64
	var tagID int64
	if storageKind == rules.BlockUser || storageKind == rules.BlockHide {
		if s.Accounts == nil {
			return api.Rule{}, errors.New("account directory unavailable")
		}
		target, found, err := s.Accounts.ByUID(ctx, in.TargetUID)
		if err != nil {
			return api.Rule{}, err
		}
		if !found {
			return api.Rule{}, api.ErrTargetNotFound
		}
		if target.AccountID == in.ActorAccountID {
			return api.Rule{}, api.ErrCannotBlockSelf
		}
		storedVal = target.AccountID
		targetUID = target.UID
	} else if storageKind == rules.BlockTag {
		if in.TagID <= 0 {
			return api.Rule{}, api.ErrTargetNotFound
		}
		tagID = in.TagID
		if s.TagResolver != nil {
			canon, err := s.TagResolver.CanonicalizeIDs(ctx, []int64{tagID})
			if err != nil {
				return api.Rule{}, err
			}
			if len(canon) > 0 && canon[0] > 0 {
				tagID = canon[0]
			}
		}
		if s.Tags != nil {
			cards, err := s.Tags.BatchByIDs(ctx, []int64{tagID})
			if err != nil {
				return api.Rule{}, err
			}
			if _, ok := cards[tagID]; !ok {
				return api.Rule{}, api.ErrTargetNotFound
			}
		}
		storedVal = strconv.FormatInt(tagID, 10)
	}
	ruleID, err := entropy.UUIDv7(nil)
	if err != nil {
		return api.Rule{}, err
	}
	if s.Store == nil {
		return api.Rule{}, errors.New("blocking datastore unavailable")
	}
	doc := blockDoc{
		RuleID:       ruleID,
		Type:         string(storageKind),
		Value:        storedVal,
		OperatorUUID: in.ActorAccountID,
		OperatorUID:  in.ActorUID,
		CreatedAt:    in.Now,
		UpdatedAt:    in.Now,
	}
	err = s.Store.WithinTx(ctx, func(txCtx context.Context) error {
		col := s.Store.Collection("blocklists")
		count, err := col.Count(txCtx, datastore.And(
			datastore.Eq("operatorUUID", in.ActorAccountID),
			datastore.Eq("type", string(storageKind)),
		))
		if err != nil {
			return err
		}
		if count >= limit {
			return api.ErrQuotaExceeded
		}
		if err := col.InsertOne(txCtx, doc); err != nil {
			if errors.Is(err, datastore.ErrDuplicateKey) {
				return api.ErrAlreadyExists
			}
			return err
		}
		return nil
	})
	if err != nil {
		return api.Rule{}, err
	}
	if s.Cache != nil {
		s.Cache.Invalidate(in.ActorAccountID)
	}
	if storageKind == rules.BlockUser && s.Unfollow != nil && storedVal != "" {
		_ = s.Unfollow.RemoveMutual(s.Store.DetachTx(ctx), in.ActorAccountID, storedVal)
	}
	return api.Rule{
		RuleID:    doc.RuleID,
		Kind:      in.Kind,
		Value:     doc.Value,
		TargetUID: targetUID,
		TagID:     tagID,
		CreatedAt: doc.CreatedAt,
	}, nil
}

func (s *BlockStore) Delete(ctx context.Context, actorAccountID, ruleID string) error {
	if s.Store == nil {
		return errors.New("blocking datastore unavailable")
	}
	deleted, err := s.Store.Collection("blocklists").DeleteOne(ctx, datastore.And(
		datastore.Eq("ruleId", ruleID),
		datastore.Eq("operatorUUID", actorAccountID),
	))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrNotFound
	}
	if s.Cache != nil {
		s.Cache.Invalidate(actorAccountID)
	}
	return nil
}

func (s *BlockStore) List(ctx context.Context, q api.ListQuery) (items []api.Rule, total int64, err error) {
	if s.Observer != nil {
		start := time.Now()
		defer func() { telemetry.RecordQueryWork(ctx, s.Observer, start, err) }()
	}
	if s.Store == nil {
		return nil, 0, errors.New("blocking datastore unavailable")
	}
	col := s.Store.Collection("blocklists")
	filters := []datastore.Filter{datastore.Eq("operatorUUID", q.ActorAccountID)}
	if q.Kind != "" {
		sk, ok := publicKindToStorage(q.Kind)
		if !ok {
			return []api.Rule{}, 0, nil
		}
		filters = append(filters, datastore.Eq("type", string(sk)))
	}
	filter := datastore.And(filters...)
	total, err = col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Rule{}, 0, nil
	}
	skip := int64((q.Page - 1) * q.PageSize)
	var docs []blockDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createDateTime"), datastore.Asc("ruleId")},
		Skip:  skip,
		Limit: int64(q.PageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	items = make([]api.Rule, 0, len(docs))
	var accountIDs []string
	var tagIDs []int64
	for _, d := range docs {
		pubKind := storageKindToPublic(d.Type)
		r := api.Rule{
			RuleID:    d.RuleID,
			Kind:      pubKind,
			Value:     d.Value,
			CreatedAt: d.CreatedAt,
		}
		switch pubKind {
		case api.KindUser, api.KindHideUser:
			if d.Value != "" {
				accountIDs = append(accountIDs, d.Value)
			}
		case api.KindTag:
			if tid, parseErr := strconv.ParseInt(d.Value, 10, 64); parseErr == nil && tid > 0 {
				r.TagID = tid
				tagIDs = append(tagIDs, tid)
			}
		}
		items = append(items, r)
	}
	if s.Profiles != nil && len(accountIDs) > 0 {
		if cards, pErr := s.Profiles.BatchByAccountIDs(ctx, accountIDs); pErr == nil {
			for i := range items {
				if items[i].Kind == api.KindUser || items[i].Kind == api.KindHideUser {
					if c, ok := cards[items[i].Value]; ok {
						items[i].TargetUID = c.UID
						items[i].TargetUsername = c.Username
						items[i].TargetNickname = c.Nickname
						items[i].TargetAvatar = c.Avatar
					}
				}
			}
		}
	}
	if s.Tags != nil && len(tagIDs) > 0 {
		if cards, tErr := s.Tags.BatchByIDs(ctx, tagIDs); tErr == nil {
			for i := range items {
				if items[i].Kind == api.KindTag && items[i].TagID > 0 {
					if c, ok := cards[items[i].TagID]; ok {
						items[i].TagName = c.DisplayName
					}
				}
			}
		}
	}
	return items, total, nil
}
