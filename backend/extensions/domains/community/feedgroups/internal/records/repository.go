// Package records coordinates group storage, membership resolution and cover references.
package records

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
)

type Accounts interface {
	UIDs(context.Context, []float64) ([]struct {
		UID  int64
		UUID string
	}, error)
}
type References interface {
	Attach(context.Context, string, string, string, string, string) error
	Detach(context.Context, string, string, string, string) error
}
type Store interface {
	WriteGroups(context.Context, func(context.Context) error) error
	InsertGroup(context.Context, string, string, string, string, []string, int64) error
	OwnedMembers(context.Context, string, string) ([]string, error)
	ReplaceMembers(context.Context, string, string, []string, int64) (*api.Group, error)
	EditGroup(context.Context, string, string, string, string, int64) (*api.Group, error)
	DeleteGroup(context.Context, string, *string) (owner string, matched bool, err error)
	ApproveGroup(context.Context, string, int64) (bool, bool, error)
	Groups(context.Context, string) ([]api.Group, error)
}
type Repository struct {
	Store
	Accounts   Accounts
	References References
	Clock      clock.Source
}

func (r Repository) Create(ctx context.Context, owner, id, name, cover string, uids []float64) error {
	return r.WriteGroups(ctx, func(tx context.Context) error {
		members, err := r.resolveMembers(tx, uids)
		if err != nil {
			return err
		}
		if err = r.InsertGroup(tx, owner, id, name, cover, members, clock.Now(r.Clock).UnixMilli()); err != nil {
			return err
		}
		return r.References.Attach(tx, owner, "group-cover", "group/"+id, "cover", cover)
	})
}
func (r Repository) Update(ctx context.Context, owner, id, name, cover string) (*api.Group, error) {
	var group *api.Group
	err := r.WriteGroups(ctx, func(tx context.Context) error {
		var err error
		group, err = r.EditGroup(tx, owner, id, name, cover, clock.Now(r.Clock).UnixMilli())
		if err != nil {
			return err
		}
		return r.References.Attach(tx, owner, "group-cover", "group/"+id, "cover", cover)
	})
	if err != nil {
		return nil, err
	}
	return group, nil
}
func (r Repository) ChangeMembers(ctx context.Context, owner, id string, uids []float64, remove bool) (*api.Group, error) {
	var group *api.Group
	err := r.WriteGroups(ctx, func(tx context.Context) error {
		incoming, err := r.resolveMembers(tx, uids)
		if err != nil {
			return err
		}
		before, err := r.OwnedMembers(tx, owner, id)
		if err != nil {
			return err
		}
		unique := make(map[string]bool, len(incoming)+len(before))
		updated := make([]string, 0, len(incoming)+len(before))
		for _, uuid := range incoming {
			unique[uuid] = true
			if !remove {
				updated = append(updated, uuid)
			}
		}
		for _, uuid := range before {
			if !unique[uuid] {
				updated = append(updated, uuid)
				unique[uuid] = true
			}
		}
		if !remove && len(updated) > 10000 {
			return api.ErrCapacity
		}
		group, err = r.ReplaceMembers(tx, owner, id, updated, clock.Now(r.Clock).UnixMilli())
		return err
	})
	if err != nil {
		return nil, err
	}
	return group, nil
}
func (r Repository) DeleteOwned(ctx context.Context, id, owner string) error {
	_, _, err := r.delete(ctx, id, &owner)
	return err
}
func (r Repository) AdminDelete(ctx context.Context, id string) (bool, bool, error) {
	return r.delete(ctx, id, nil)
}
func (r Repository) delete(ctx context.Context, id string, owner *string) (bool, bool, error) {
	var changed bool
	err := r.WriteGroups(ctx, func(tx context.Context) error {
		who, ok, err := r.DeleteGroup(tx, id, owner)
		if err != nil {
			return err
		}
		changed = ok
		if !ok || who == "" {
			return nil
		}
		return r.References.Detach(tx, who, "group-cover", "group/"+id, "cover")
	})
	return err == nil, err == nil && changed, err
}
func (r Repository) Approve(ctx context.Context, id string) (bool, bool, error) {
	return r.ApproveGroup(ctx, id, clock.Now(r.Clock).UnixMilli())
}
