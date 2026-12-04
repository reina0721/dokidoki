package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
)

func (Subjects) RoleMembershipSourceV1() string { return "account_rbac_members" }
func (Subjects) ReviewProfileSourceV1() string  { return "account_profile_reviews_v1" }

// The read view publishes a bounded field set. The metadata bag retains explicit
// nulls from imported documents; a current typed value wins over the prior value.
const reviewViewDDL = `CREATE VIEW account_profile_reviews_v1 AS SELECT a.uuid,a.uid,m.roles_json,
 (SELECT json_group_object(k,json(v)) FROM (
  SELECT '_id' k,a.wire_id v UNION ALL SELECT 'UUID',json_quote(a.uuid)
  UNION ALL SELECT 'uid',json_quote(a.uid) WHERE a.uid IS NOT NULL
  UNION ALL SELECT 'roles',m.roles_json WHERE m.roles_json IS NOT NULL
  UNION ALL SELECT 'userCreateDateTime',json_quote(a.created_ms) WHERE a.created_ms IS NOT NULL
  UNION ALL SELECT 'email',json_quote(c.email) WHERE c.email IS NOT NULL
  UNION ALL SELECT j.key,CASE j.type WHEN 'text' THEN json_quote(j.value) WHEN 'true' THEN 'true' WHEN 'false' THEN 'false' WHEN 'null' THEN 'null' ELSE j.value END
   FROM json_each(a.profile_fields) j WHERE j.key='totalCount' OR
   (j.key='uid' AND a.uid IS NULL) OR
   (j.key='userCreateDateTime' AND a.created_ms IS NULL) OR (j.key='email' AND c.email IS NULL)
 )) AS doc_json FROM accounts a JOIN account_rbac_members m ON m.uuid=a.uuid LEFT JOIN account_credentials c ON c.uuid=a.uuid`

func (s Subjects) private(ctx context.Context, where string, args []any, withEmail bool) ([]map[string]json.RawMessage, error) {
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := run.QueryContext(ctx, `SELECT a.wire_id,a.uuid,a.uid,a.created_ms,a.password_updated_ms,
		m.roles_json,c.authenticator_type,a.bootstrap_hint,c.email,a.profile_fields FROM accounts a JOIN account_rbac_members m ON m.uuid=a.uuid
		LEFT JOIN account_credentials c ON c.uuid=a.uuid WHERE `+where+" LIMIT 2", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []map[string]json.RawMessage
	for rows.Next() {
		var wire, uuid, metadata string
		var uid, created, updated *int64
		var roles, factor, hint, email *string
		if err := rows.Scan(&wire, &uuid, &uid, &created, &updated, &roles, &factor, &hint, &email, &metadata); err != nil {
			return nil, err
		}
		var source map[string]json.RawMessage
		if err := json.Unmarshal([]byte(metadata), &source); err != nil {
			return nil, err
		}
		out := map[string]json.RawMessage{"_id": json.RawMessage(wire)}
		for _, key := range []string{"uid", "userCreateDateTime", "passwordUpdateDateTime", "authenticatorType", "userDataBootstrapHint"} {
			if v, ok := source[key]; ok {
				out[key] = v
			}
		}
		put := func(k string, v any) { out[k], _ = json.Marshal(v) }
		put("uuid", uuid)
		if uid != nil {
			put("uid", *uid)
		}
		if created != nil {
			put("userCreateDateTime", *created)
		}
		if updated != nil {
			put("passwordUpdateDateTime", *updated)
		}
		if roles != nil {
			out["roles"] = json.RawMessage(*roles)
		}
		if factor != nil {
			put("authenticatorType", *factor)
		}
		if hint != nil {
			put("userDataBootstrapHint", *hint)
		}
		if withEmail {
			if email != nil {
				put("email", *email)
			} else if v, ok := source["email"]; ok {
				out["email"] = v
			}
		}
		result = append(result, out)
	}
	return result, rows.Err()
}
func (s Subjects) SelfProfileFacts(ctx context.Context, uuid, token string) ([]map[string]json.RawMessage, error) {
	return s.private(ctx, "a.uuid=? AND a.token=?", []any{uuid, token}, true)
}
func (s Subjects) BootstrapProfileFacts(ctx context.Context, uid int64, hint string) ([]map[string]json.RawMessage, error) {
	return s.private(ctx, "a.uid=? AND a.bootstrap_hint=?", []any{uid, hint}, false)
}
func (s Subjects) PublicProfileFacts(ctx context.Context, uid int64) (map[string]json.RawMessage, bool, error) {
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return nil, false, err
	}
	var raw string
	err = run.QueryRowContext(ctx, "SELECT doc_json FROM account_profile_reviews_v1 WHERE uid=?", uid).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return nil, false, err
	}
	for k := range values {
		switch k {
		case "_id", "UUID", "userCreateDateTime", "roles":
		default:
			delete(values, k)
		}
	}
	return values, true, nil
}
