package profile

import (
	"context"
	"encoding/json"
	"errors"
	"math"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
)

type AccountSource interface {
	SelfProfileFacts(context.Context, string, string) ([]map[string]json.RawMessage, error)
	BootstrapProfileFacts(context.Context, int64, string) ([]map[string]json.RawMessage, error)
	PublicProfileFacts(context.Context, int64) (map[string]json.RawMessage, bool, error)
	ReviewProfileSourceV1() string
}
type InvitationLinks interface {
	ProfileInvitationCodes(context.Context, []string) (map[string][]json.RawMessage, error)
	ProfileInvitationSourceV1() string
}
type PrivateReader interface {
	PrivateFields(context.Context, string, bool) (map[string]any, error)
}
type PrivateViews struct {
	Accounts    AccountSource
	Invitations InvitationLinks
	Records     PrivateReader
	Tx          transaction.Transactor
}

var ErrAmbiguousPrivate = errors.New("multiple records joined to a private user profile")

func (p PrivateViews) self(ctx context.Context, uuid, token string, uid int64, hint string, bootstrap bool) (out api.Row, cookie *int64, refresh string, found bool, err error) {
	err = p.Tx.Within(ctx, func(tx context.Context) error {
		out, cookie, refresh, found = api.Row{}, nil, "", false
		var accounts []map[string]json.RawMessage
		var err error
		if bootstrap {
			accounts, err = p.Accounts.BootstrapProfileFacts(tx, uid, hint)
		} else {
			accounts, err = p.Accounts.SelfProfileFacts(tx, uuid, token)
		}
		if err != nil || len(accounts) == 0 {
			return err
		}
		if len(accounts) != 1 {
			return ErrAmbiguousPrivate
		}
		account := accounts[0]
		var owner string
		_ = json.Unmarshal(account["uuid"], &owner)
		row, err := p.Records.PrivateFields(tx, owner, bootstrap)
		if err != nil {
			return err
		}
		for field, value := range account {
			row[field] = value
		}
		if !bootstrap {
			links, err := p.Invitations.ProfileInvitationCodes(tx, []string{owner})
			if err != nil {
				return err
			}
			switch codes := links[owner]; len(codes) {
			case 0:
			case 1:
				if codes[0] != nil {
					row["invitationCode"] = codes[0]
				}
			default:
				return ErrAmbiguousPrivate
			}
			raw := account["uid"]
			if len(raw) > 0 && string(raw) != "null" {
				var number json.Number
				if json.Unmarshal(raw, &number) == nil {
					if n, e := number.Int64(); e == nil {
						cookie = &n
					} else if f, e := number.Float64(); e == nil && math.Trunc(f) == f && math.Abs(f) <= 1<<53-1 {
						n := int64(f)
						cookie = &n
					}
				}
			}
			_ = json.Unmarshal(account["userDataBootstrapHint"], &refresh)
		}
		out, found = ProjectRow(row), true
		return nil
	})
	if err != nil {
		return api.Row{}, nil, "", false, err
	}
	return
}
func (p PrivateViews) SelfProfile(ctx context.Context, uuid, token string) (api.Row, *int64, string, bool, error) {
	if uuid == "" || token == "" {
		return api.Row{}, nil, "", false, nil
	}
	return p.self(ctx, uuid, token, 0, "", false)
}
func (p PrivateViews) BootstrapProfile(ctx context.Context, uid int64, hint string) (api.Row, bool, error) {
	if uid < 0 || uid > 1<<53-1 || hint == "" {
		return api.Row{}, false, nil
	}
	row, _, _, found, err := p.self(ctx, "", "", uid, hint, true)
	return row, found, err
}
