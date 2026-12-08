package readproof

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
)

type Inputs struct {
	Sessions interface {
		AddResolver(access.SessionResolver) error
	}
	Permissions interface {
		AddPermissionCheck(access.PermissionCheck) error
	}
}

func Register(in Inputs) error {
	if err := in.Sessions.AddResolver(func(ctx context.Context, token string) (access.Principal, bool, error) {
		switch token {
		case "ok":
			return access.Principal{AccountID: "reader", UID: 7}, true, ctx.Err()
		case "guest":
			return access.Principal{AccountID: "missing", UID: 8}, true, ctx.Err()
		case "dupe":
			return access.Principal{AccountID: "duplicate", UID: 9}, true, ctx.Err()
		}
		return access.Principal{}, false, ctx.Err()
	}); err != nil {
		return err
	}
	return in.Permissions.AddPermissionCheck(func(ctx context.Context, p access.Principal, _ string) (bool, error) {
		return p.AccountID == "reader", ctx.Err()
	})
}

type Search struct{}

func BindSearch() (result Search, err error) { return Search{}, nil }
func (Search) Enabled() bool                 { return true }
func (Search) Candidates(ctx context.Context, q struct{ Keyword string }) (struct{ IDs []int64 }, error) {
	var out struct{ IDs []int64 }
	if q.Keyword == "One" {
		out.IDs = []int64{1}
	}
	return out, ctx.Err()
}

type DisabledIndex struct{}

func BindIndex() (result DisabledIndex, err error) { return DisabledIndex{}, nil }
func (DisabledIndex) Enabled() bool                { return false }
func (DisabledIndex) Publish(context.Context, struct {
	VideoID                            int64
	Title, Description, Category, Tags json.RawMessage
}) error {
	return errors.New("unexpected search publication")
}
func (DisabledIndex) Delete(context.Context, int64) error {
	return errors.New("unexpected search deletion")
}
