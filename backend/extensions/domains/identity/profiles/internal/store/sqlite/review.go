package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
)

type Composite struct {
	profile.PrivateViews
	DB Database
}

func name(value string) (string, error) {
	if value == "" || strings.IndexByte(value, 0) >= 0 {
		return "", errors.New("invalid published profile source")
	}
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`, nil
}

func (c Composite) ReviewPage(ctx context.Context, q api.ReviewQuery) ([]api.Row, int64, error) {
	switch q.Sort {
	case "uid", "createDateTime", "editDateTime", "username", "userNickname":
	default:
		return nil, 0, errors.New("invalid profile sort")
	}
	accounts, err := name(c.Accounts.ReviewProfileSourceV1())
	if err != nil {
		return nil, 0, err
	}
	links, err := name(c.Invitations.ProfileInvitationSourceV1())
	if err != nil {
		return nil, 0, err
	}
	var out []api.Row
	var count int64
	err = c.Tx.Within(ctx, func(tx context.Context) error {
		run, err := c.DB.Runner(tx)
		if err != nil {
			return err
		}
		// Count joins the profile, but not the invitations. For the page,
		// expand invitation multiplicity before taking the historical window.
		base := `WITH candidates AS (SELECT a.uid AS uid,a.uuid AS uuid,a.doc_json AS account_doc,p.doc_json AS profile_doc
			FROM ` + accounts + ` a LEFT JOIN profiles p ON a.uuid=p.uuid`
		if q.BlockedOnly {
			base += " WHERE EXISTS(SELECT 1 FROM json_each(a.roles_json) role WHERE role.value='blocked')"
		}
		base += ")"
		filter := " WHERE 1=1"
		var filters []any
		if !q.BlockedOnly && q.UID != nil && *q.UID != -1 {
			filter += " AND uid=?"
			filters = append(filters, *q.UID)
		}
		if !q.BlockedOnly && q.PendingOnly {
			filter += ` AND json_type(profile_doc,'$.isUpdatedAfterReview')='true'`
		}
		if err := run.QueryRowContext(tx, base+" SELECT count(*) FROM candidates"+filter, filters...).Scan(&count); err != nil {
			return err
		}
		page := "SELECT c.*,NULL AS code FROM candidates c"
		if !q.BlockedOnly {
			page = "SELECT c.*,i.code_json AS code FROM candidates c LEFT JOIN " + links + " i ON i.assignee_uuid=c.uuid"
		}
		order := " ASC"
		if q.Descending {
			order = " DESC"
		}
		page += " ORDER BY json_extract(c.profile_doc,?)" + order + " LIMIT ? OFFSET ?"
		args := []any{"$." + q.Sort, q.Size, (q.Page - 1) * q.Size}
		args = append(args, filters...)
		query := base + ", page AS MATERIALIZED (" + page + ") SELECT account_doc,profile_doc,code FROM page" + filter
		rows, err := run.QueryContext(tx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		out = []api.Row{}
		for rows.Next() {
			var auth []byte
			var details, code sql.NullString
			if err := rows.Scan(&auth, &details, &code); err != nil {
				return err
			}
			account, err := decode(auth)
			if err != nil {
				return err
			}
			result := pick(account, "_id uid UUID userCreateDateTime roles email totalCount")
			keys := "username userNickname"
			if !q.BlockedOnly {
				keys += " avatar userBannerImage signature gender userBirthday isUpdatedAfterReview editOperatorUUID editDateTime"
				if code.Valid {
					result["invitationCode"] = json.RawMessage(code.String)
				}
			}
			if details.Valid {
				data, err := decode([]byte(details.String))
				if err != nil {
					return err
				}
				for k, v := range pick(data, keys) {
					result[k] = v
				}
			}
			out = append(out, profile.ProjectRow(result))
		}
		return rows.Err()
	})
	if err != nil {
		return nil, 0, err
	}
	return out, count, nil
}
