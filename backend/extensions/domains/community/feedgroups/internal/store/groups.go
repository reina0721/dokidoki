package store

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
)

const DefaultMaxGroupMembers = 500

// Consumer-owned unnamed struct alias matching accounts.directory@1.
type AccountSummary = domain.AccountSummary

type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

type AssetReferences interface {
	Attach(context.Context, string, string, string, string, string) error
	Detach(context.Context, string, string, string, string) error
}

type BlockRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

type FeedGroups struct {
	Store      datastore.Store
	Accounts   AccountDirectory
	References AssetReferences
	Blocking   BlockRelations
	MaxMembers int
}

func (g *FeedGroups) maxMembers() int {
	if g.MaxMembers > 0 {
		return g.MaxMembers
	}
	return DefaultMaxGroupMembers
}

type groupDoc struct {
	ID            string   `store:"_id,omitempty"`
	GroupID       string   `store:"feedGroupUuid"`
	OwnerID       string   `store:"feedGroupCreatorUuid"`
	Name          string   `store:"feedGroupName"`
	Cover         string   `store:"customCover,omitempty"`
	MemberIDs     []string `store:"uuidList"`
	PendingReview bool     `store:"isUpdatedAfterReview,omitempty"`
	CreatedAt     int64    `store:"createDateTime"`
	UpdatedAt     int64    `store:"editDateTime"`
}

func toAPIGroup(d groupDoc) api.Group {
	members := d.MemberIDs
	if members == nil {
		members = []string{}
	}
	return api.Group{
		GroupID:       d.GroupID,
		OwnerID:       d.OwnerID,
		Name:          d.Name,
		Cover:         d.Cover,
		MemberIDs:     members,
		PendingReview: d.PendingReview,
		CreatedAt:     d.CreatedAt,
		UpdatedAt:     d.UpdatedAt,
	}
}

func (g *FeedGroups) collection() (datastore.Collection, error) {
	if g.Store == nil {
		return nil, errors.New("feedgroups datastore unavailable")
	}
	return g.Store.Collection("feed-groups"), nil
}

func (g *FeedGroups) detachCtx(ctx context.Context) context.Context {
	if g.Store != nil {
		return g.Store.DetachTx(ctx)
	}
	return ctx
}

func (g *FeedGroups) GroupAuthors(ctx context.Context, owner, group string) ([]string, error) {
	col, err := g.collection()
	if err != nil {
		return nil, err
	}
	var row struct {
		Authors []string `store:"uuidList"`
	}
	err = col.FindOne(
		ctx,
		datastore.And(
			datastore.Eq("feedGroupUuid", group),
			datastore.Eq("feedGroupCreatorUuid", owner),
		),
		datastore.FindOneOptions{Projection: []string{"uuidList"}},
		&row,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return nil, api.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if row.Authors == nil {
		return []string{}, nil
	}
	return row.Authors, nil
}

func (g *FeedGroups) IsMemberOfAny(ctx context.Context, ownerAccountID string, groupIDs []string, memberAccountID string) (bool, error) {
	if ownerAccountID == "" || memberAccountID == "" || len(groupIDs) == 0 {
		return false, nil
	}
	filtered := make([]string, 0, len(groupIDs))
	seen := make(map[string]struct{}, len(groupIDs))
	for _, id := range groupIDs {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		filtered = append(filtered, id)
	}
	if len(filtered) == 0 {
		return false, nil
	}
	col, err := g.collection()
	if err != nil {
		return false, err
	}
	n, err := col.Count(ctx, datastore.And(
		datastore.Eq("feedGroupCreatorUuid", ownerAccountID),
		datastore.In("feedGroupUuid", filtered),
		datastore.Eq("uuidList", memberAccountID),
	))
	return n > 0, err
}

func (g *FeedGroups) resolveMembers(ctx context.Context, ownerAccountID string, uids []int64) ([]string, error) {
	if len(uids) == 0 {
		return []string{}, nil
	}
	if g.Accounts == nil {
		return nil, errors.New("account directory unavailable")
	}
	found, err := g.Accounts.BatchByUIDs(ctx, uids)
	if err != nil {
		return nil, err
	}
	members := make([]string, 0, len(uids))
	seen := make(map[string]bool, len(uids))
	for _, uid := range uids {
		acc, ok := found[uid]
		if !ok || acc.AccountID == "" {
			return nil, api.ErrMembers
		}
		if g.Blocking != nil && ownerAccountID != "" && acc.AccountID != ownerAccountID {
			blocked, byOther, _, bErr := g.Blocking.BlockRelations(ctx, ownerAccountID, acc.AccountID, acc.UID)
			if bErr != nil {
				return nil, bErr
			}
			if blocked || byOther {
				return nil, api.ErrBlocked
			}
		}
		if !seen[acc.AccountID] {
			seen[acc.AccountID] = true
			members = append(members, acc.AccountID)
		}
	}
	if len(members) > g.maxMembers() {
		return nil, api.ErrCapacity
	}
	return members, nil
}

func (g *FeedGroups) Create(ctx context.Context, in api.CreateInput) (api.Group, error) {
	members, err := g.resolveMembers(ctx, in.OwnerAccountID, in.MemberUIDs)
	if err != nil {
		return api.Group{}, err
	}
	id, err := entropy.UUIDv7(nil)
	if err != nil {
		return api.Group{}, err
	}
	col, err := g.collection()
	if err != nil {
		return api.Group{}, err
	}
	doc := groupDoc{
		GroupID:       id,
		OwnerID:       in.OwnerAccountID,
		Name:          in.Name,
		Cover:         in.Cover,
		MemberIDs:     members,
		PendingReview: true,
		CreatedAt:     in.Now,
		UpdatedAt:     in.Now,
	}
	if err := col.InsertOne(ctx, doc); err != nil {
		return api.Group{}, err
	}
	if g.References != nil && in.Cover != "" {
		detached := g.detachCtx(ctx)
		if err := g.References.Attach(detached, in.OwnerAccountID, "group-cover", "group/"+id, "cover", in.Cover); err != nil {
			_, _ = col.DeleteOne(detached, datastore.Eq("feedGroupUuid", id))
			return api.Group{}, err
		}
	}
	return toAPIGroup(doc), nil
}

func (g *FeedGroups) List(ctx context.Context, q api.ListQuery) ([]api.Group, int64, error) {
	col, err := g.collection()
	if err != nil {
		return nil, 0, err
	}
	filter := datastore.Eq("feedGroupCreatorUuid", q.OwnerAccountID)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Group{}, 0, nil
	}
	skip := int64((q.Page - 1) * q.PageSize)
	var docs []groupDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createDateTime"), datastore.Asc("feedGroupUuid")},
		Skip:  skip,
		Limit: int64(q.PageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Group, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIGroup(d))
	}
	return out, total, nil
}

func (g *FeedGroups) Update(ctx context.Context, in api.UpdateInput) (api.Group, error) {
	col, err := g.collection()
	if err != nil {
		return api.Group{}, err
	}
	mut := datastore.NewMutation().
		Set("isUpdatedAfterReview", true).
		Set("editDateTime", in.Now)
	if in.Name != nil {
		mut = mut.Set("feedGroupName", *in.Name)
	}
	if in.Cover != nil {
		mut = mut.Set("customCover", *in.Cover)
	}
	where := datastore.And(
		datastore.Eq("feedGroupUuid", in.GroupID),
		datastore.Eq("feedGroupCreatorUuid", in.OwnerAccountID),
	)
	var prev groupDoc
	err = col.FindOneAndUpdate(
		ctx,
		where,
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: false},
		&prev,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Group{}, api.ErrNotFound
	}
	if err != nil {
		return api.Group{}, err
	}

	if g.References != nil && in.Cover != nil {
		detached := g.detachCtx(ctx)
		if err := g.References.Attach(detached, in.OwnerAccountID, "group-cover", "group/"+in.GroupID, "cover", *in.Cover); err != nil {
			rollback := datastore.NewMutation().
				Set("feedGroupName", prev.Name).
				Set("isUpdatedAfterReview", prev.PendingReview).
				Set("editDateTime", prev.UpdatedAt)
			if prev.Cover != "" {
				rollback = rollback.Set("customCover", prev.Cover)
			} else {
				rollback = rollback.Unset("customCover")
			}
			_, _ = col.UpdateOne(detached, where, rollback, false)
			return api.Group{}, err
		}
	}

	updated := prev
	updated.PendingReview = true
	updated.UpdatedAt = in.Now
	if in.Name != nil {
		updated.Name = *in.Name
	}
	if in.Cover != nil {
		updated.Cover = *in.Cover
	}
	return toAPIGroup(updated), nil
}

func (g *FeedGroups) AddMembers(ctx context.Context, ownerAccountID, groupID string, uids []int64, now int64) (api.Group, error) {
	incoming, err := g.resolveMembers(ctx, ownerAccountID, uids)
	if err != nil {
		return api.Group{}, err
	}
	col, err := g.collection()
	if err != nil {
		return api.Group{}, err
	}
	var updated groupDoc
	err = g.Store.WithinTx(ctx, func(txCtx context.Context) error {
		where := datastore.And(
			datastore.Eq("feedGroupUuid", groupID),
			datastore.Eq("feedGroupCreatorUuid", ownerAccountID),
		)
		var existing groupDoc
		if err := col.FindOne(txCtx, where, datastore.FindOneOptions{}, &existing); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		seen := make(map[string]bool, len(incoming)+len(existing.MemberIDs))
		merged := make([]string, 0, len(incoming)+len(existing.MemberIDs))
		for _, id := range incoming {
			if !seen[id] {
				seen[id] = true
				merged = append(merged, id)
			}
		}
		for _, id := range existing.MemberIDs {
			if !seen[id] {
				seen[id] = true
				merged = append(merged, id)
			}
		}
		if len(merged) > g.maxMembers() {
			return api.ErrCapacity
		}
		return col.FindOneAndUpdate(
			txCtx,
			where,
			datastore.NewMutation().
				Set("uuidList", merged).
				Set("editDateTime", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
	})
	if err != nil {
		return api.Group{}, err
	}
	return toAPIGroup(updated), nil
}

func (g *FeedGroups) RemoveMember(ctx context.Context, ownerAccountID, groupID string, uid int64, now int64) error {
	if g.Accounts == nil {
		return errors.New("account directory unavailable")
	}
	acc, found, err := g.Accounts.ByUID(ctx, uid)
	if err != nil {
		return err
	}
	if !found || acc.AccountID == "" {
		return api.ErrMembers
	}
	col, err := g.collection()
	if err != nil {
		return err
	}
	res, err := col.UpdateOne(
		ctx,
		datastore.And(
			datastore.Eq("feedGroupUuid", groupID),
			datastore.Eq("feedGroupCreatorUuid", ownerAccountID),
		),
		datastore.NewMutation().
			Pull("uuidList", acc.AccountID).
			Set("editDateTime", now),
		false,
	)
	if err != nil {
		return err
	}
	if res.Matched == 0 {
		return api.ErrNotFound
	}
	return nil
}

func (g *FeedGroups) DeleteOwned(ctx context.Context, ownerAccountID, groupID string) error {
	return g.deleteByFilter(ctx, datastore.And(
		datastore.Eq("feedGroupUuid", groupID),
		datastore.Eq("feedGroupCreatorUuid", ownerAccountID),
	), groupID)
}

func (g *FeedGroups) AdminApprove(ctx context.Context, groupID string, now int64) error {
	col, err := g.collection()
	if err != nil {
		return err
	}
	res, err := col.UpdateOne(
		ctx,
		datastore.Eq("feedGroupUuid", groupID),
		datastore.NewMutation().
			Set("isUpdatedAfterReview", false).
			Set("editDateTime", now),
		false,
	)
	if err != nil {
		return err
	}
	if res.Matched == 0 {
		return api.ErrNotFound
	}
	return nil
}

func (g *FeedGroups) AdminReject(ctx context.Context, in api.AdminRejectInput) (api.Group, error) {
	col, err := g.collection()
	if err != nil {
		return api.Group{}, err
	}
	where := datastore.Eq("feedGroupUuid", in.GroupID)
	var prev groupDoc
	err = col.FindOne(ctx, where, datastore.FindOneOptions{}, &prev)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Group{}, api.ErrNotFound
	}
	if err != nil {
		return api.Group{}, err
	}
	clearCover := in.ClearCover
	resetName := in.ResetName
	if !clearCover && !resetName {
		if prev.Cover != "" {
			clearCover = true
		} else {
			resetName = true
		}
	}
	mut := datastore.NewMutation().
		Set("isUpdatedAfterReview", false).
		Set("editDateTime", in.Now)
	if clearCover {
		mut = mut.Unset("customCover")
	}
	if resetName {
		mut = mut.Set("feedGroupName", "Follow Group")
	}
	var updated groupDoc
	if err := col.FindOneAndUpdate(
		ctx,
		where,
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Group{}, api.ErrNotFound
		}
		return api.Group{}, err
	}
	if clearCover && g.References != nil && prev.OwnerID != "" && prev.Cover != "" {
		detached := g.detachCtx(ctx)
		if err := g.References.Detach(detached, prev.OwnerID, "group-cover", "group/"+in.GroupID, "cover"); err != nil {
			rollback := datastore.NewMutation().
				Set("feedGroupName", prev.Name).
				Set("customCover", prev.Cover).
				Set("isUpdatedAfterReview", prev.PendingReview).
				Set("editDateTime", prev.UpdatedAt)
			_, _ = col.UpdateOne(detached, where, rollback, false)
			return api.Group{}, err
		}
	}
	return toAPIGroup(updated), nil
}

func (g *FeedGroups) AdminDelete(ctx context.Context, groupID string) error {
	return g.deleteByFilter(ctx, datastore.Eq("feedGroupUuid", groupID), groupID)
}

func (g *FeedGroups) ListPending(ctx context.Context, page, pageSize int) ([]api.Group, int64, error) {
	col, err := g.collection()
	if err != nil {
		return nil, 0, err
	}
	filter := datastore.Eq("isUpdatedAfterReview", true)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Group{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	var docs []groupDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createDateTime"), datastore.Asc("feedGroupUuid")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Group, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIGroup(d))
	}
	return out, total, nil
}

func (g *FeedGroups) deleteByFilter(ctx context.Context, filter datastore.Filter, groupID string) error {
	col, err := g.collection()
	if err != nil {
		return err
	}
	var deleted groupDoc
	err = col.FindOneAndDelete(ctx, filter, datastore.FindOneOptions{}, &deleted)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.ErrNotFound
	}
	if err != nil {
		return err
	}
	if g.References != nil && deleted.OwnerID != "" {
		detached := g.detachCtx(ctx)
		if err := g.References.Detach(detached, deleted.OwnerID, "group-cover", "group/"+groupID, "cover"); err != nil {
			_ = col.InsertOne(detached, deleted)
			return err
		}
	}
	return nil
}
