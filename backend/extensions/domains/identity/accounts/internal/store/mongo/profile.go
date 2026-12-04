package store

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const reviewView = "account_profile_reviews_v1"
const roleView = "account_rbac_members_v1"

func (*Store) RoleMembershipSourceV1() string { return roleView }
func (*Store) ReviewProfileSourceV1() string  { return reviewView }
func (s *Store) profileFacts(ctx context.Context, where bson.D, fields []string, lower bool, limit int64) ([]map[string]json.RawMessage, error) {
	project := bson.D{}
	for _, field := range fields {
		project = append(project, bson.E{Key: field, Value: 1})
	}
	rows, err := s.accounts().Find(ctx, where, options.Find().SetProjection(project).SetCollation(&options.Collation{Locale: "simple"}).SetLimit(limit))
	if err != nil {
		return nil, err
	}
	defer rows.Close(ctx)
	var result []map[string]json.RawMessage
	for rows.Next(ctx) {
		// Decode nested documents as maps, including legacy object-valued IDs.
		var obj map[string]any
		dec := bson.NewDecoder(bson.NewDocumentReader(bytes.NewReader(rows.Current)))
		dec.DefaultDocumentMap()
		if err := dec.Decode(&obj); err != nil {
			return nil, err
		}
		if lower {
			if value, ok := obj["UUID"]; ok {
				obj["uuid"] = value
				delete(obj, "UUID")
			}
		}
		out := map[string]json.RawMessage{}
		for k, v := range obj {
			b, e := json.Marshal(v)
			if e != nil {
				return nil, e
			}
			out[k] = b
		}
		result = append(result, out)
	}
	return result, rows.Err()
}

var privateFields = []string{"uid", "UUID", "userCreateDateTime", "passwordUpdateDateTime", "roles", "authenticatorType", "userDataBootstrapHint"}

func (s *Store) SelfProfileFacts(ctx context.Context, uuid, token string) ([]map[string]json.RawMessage, error) {
	fields := append([]string{"email"}, privateFields...)
	return s.profileFacts(ctx, bson.D{{Key: "UUID", Value: uuid}, {Key: "token", Value: token}}, fields, true, 2)
}
func (s *Store) BootstrapProfileFacts(ctx context.Context, uid int64, hint string) ([]map[string]json.RawMessage, error) {
	return s.profileFacts(ctx, bson.D{{Key: "uid", Value: uid}, {Key: "userDataBootstrapHint", Value: hint}}, privateFields, true, 2)
}
func (s *Store) PublicProfileFacts(ctx context.Context, uid int64) (map[string]json.RawMessage, bool, error) {
	rows, err := s.profileFacts(ctx, bson.D{{Key: "uid", Value: uid}}, []string{"UUID", "userCreateDateTime", "roles"}, false, 1)
	if len(rows) == 0 || err != nil {
		return nil, false, err
	}
	return rows[0], true, nil
}

var _ api.ProfileSource = (*Store)(nil)
