package profile

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
)

type PublicView struct {
	AuthFields AccountSource
	Accounts   identity.Accounts
	Blocking   identity.Blocking
	Following  identity.Following
	Read       func(context.Context, int64) (Fields, error)
}

func (p PublicView) PublicProfile(ctx context.Context, uid int64, viewer, token string) (Fields, Visibility, error) {
	var state Visibility
	account, found, err := p.AuthFields.PublicProfileFacts(ctx, uid)
	if err != nil {
		return nil, state, err
	}
	var target string
	if found {
		_ = json.Unmarshal(account["UUID"], &target)
	}
	if target == "" {
		return nil, state, transaction.ErrNotFound
	}
	trusted := false
	if viewer != "" && token != "" {
		_, _, err := p.Accounts.ProfileAccount(ctx, identity.Subject{UUID: viewer}, token)
		reason, absent := fault.As[interface {
			error
			AccountAbsent() bool
		}](err)
		if err != nil && !(absent && reason.AccountAbsent()) && !errors.Is(err, transaction.ErrNotFound) {
			return nil, state, err
		}
		trusted = err == nil
	}
	follow := false
	if trusted {
		state.Blocked, state.ByOther, state.Hidden, err = p.Blocking.BlockRelations(ctx, viewer, target, uid)
		if err != nil {
			return nil, state, err
		}
		if state.Blocked {
			return nil, state, nil
		}
		if viewer != target {
			follow, err = p.Following.IsFollowing(ctx, viewer, target)
			if err != nil {
				return nil, state, err
			}
		}
	}
	data, err := p.Read(ctx, uid)
	if err != nil {
		return nil, state, err
	}
	for _, key := range []string{"roles", "userCreateDateTime"} {
		if v, ok := account[key]; ok {
			data[key] = v
		}
	}
	data["isFollowing"], data["isSelf"] = follow, viewer == target
	return data, state, nil
}
