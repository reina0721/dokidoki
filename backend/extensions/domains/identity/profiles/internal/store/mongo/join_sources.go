package store

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"strings"
)

func (p *Profiles) PrivateFields(ctx context.Context, uuid string, bootstrap bool) (map[string]any, error) {
	all := map[string]any{}
	read := func(coll, keys string) error {
		projection := profileProjection(keys)
		projection["_id"] = 0
		cur, err := p.Adapter.Documents(p.Database.Database(), coll).Find(ctx, bson.M{"UUID": uuid}, options.Find().SetProjection(projection).SetLimit(2).SetCollation(&options.Collation{Locale: "simple"}))
		if err != nil {
			return err
		}
		defer cur.Close(ctx)
		var rows []map[string]any
		if err := cur.All(ctx, &rows); err != nil {
			return err
		}
		if len(rows) > 1 {
			return profile.ErrAmbiguousPrivate
		}
		if len(rows) == 1 {
			for _, k := range strings.Fields(keys) {
				if v, ok := rows[0][k]; ok {
					all[k] = v
				}
			}
		}
		return nil
	}
	keys := profileBasic
	if !bootstrap {
		keys += " gender label userBirthday"
	}
	if err := read("user-infos", keys); err != nil {
		return nil, err
	}
	if bootstrap {
		if err := read("user-settings", profileUI); err != nil {
			return nil, err
		}
	}
	return all, nil
}
