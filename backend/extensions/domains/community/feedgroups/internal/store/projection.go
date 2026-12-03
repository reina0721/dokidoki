package store

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func project(row bson.M) *api.Group {
	if row == nil {
		return nil
	}
	var result api.Group
	for k, v := range row {
		data, err := json.Marshal(v)
		if err != nil {
			data = []byte{0xff}
		}
		switch k {
		case "_id":
			result.ID = data
		case "__v":
			result.Revision = data
		case "feedGroupUuid":
			result.UUID = data
		case "feedGroupCreatorUuid":
			result.Owner = data
		case "feedGroupName":
			result.Name = data
		case "uuidList":
			result.Members = data
		case "customCover":
			result.Cover = data
		case "editDateTime":
			result.Edited = data
		case "createDateTime":
			result.Created = data
		case "isUpdatedAfterReview":
			result.Updated = data
		default:
			if result.Extra == nil {
				result.Extra = map[string]json.RawMessage{}
			}
			result.Extra[k] = data
		}
	}
	return &result
}
func semantic(err error) error {
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.ErrMissing
	}
	return err
}
func (g *FeedGroups) Groups(ctx context.Context, owner string) ([]api.Group, error) {
	rows, err := g.List(ctx, owner)
	if err != nil || rows == nil {
		return nil, semantic(err)
	}
	result := make([]api.Group, len(rows))
	for i, row := range rows {
		if item := project(row); item != nil {
			result[i] = *item
		}
	}
	return result, nil
}
func (g *FeedGroups) Update(ctx context.Context, owner, id, name, cover string) (*api.Group, error) {
	row, err := g.Edit(ctx, owner, id, name, cover)
	if err != nil {
		return nil, semantic(err)
	}
	return project(row), nil
}
func (g *FeedGroups) ChangeMembers(ctx context.Context, owner, id string, uids []float64, remove bool) (*api.Group, error) {
	row, err := g.Members(ctx, owner, id, uids, remove)
	if err != nil {
		return nil, semantic(err)
	}
	return project(row), nil
}

type Authors struct{ Groups *FeedGroups }

func (a Authors) GroupAuthors(ctx context.Context, owner, group string) ([]string, error) {
	names, err := a.Groups.GroupAuthors(ctx, owner, group)
	return names, semantic(err)
}
