package videos

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/httpapi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/read"
)

type AccountSource interface {
	ProfileAccount(context.Context, read.Subject, string) (string, int64, error)
}

type ViewInputs struct {
	Routes    transport.Routes
	Videos    api.Views
	Accounts  AccountSource
	Following read.Following
	Blocking  read.BlockRelations
	History   read.History
	Votes     read.Votes
	Search    read.SearchIndex
	Cookies   httpapi.VideoCookies
	JSON      httpapi.VideoCodec
	Admission admission.Policy
	Clock     clock.Source
}
type videoViews struct{ api.Views }

func (v videoViews) Exists(ctx context.Context, id int64) bool {
	ok, _ := v.ExistsResult(ctx, id)
	return ok
}
func (v videoViews) Detail(ctx context.Context, id int64) (map[string]any, error) {
	row, found, err := v.FindDetail(ctx, id)
	if err == nil && !found {
		return nil, api.ErrNotFound
	}
	return row, err
}

type viewers struct{ AccountSource }

func (v viewers) LookupAccount(ctx context.Context, s read.Subject, token string) (string, int64, bool, error) {
	uuid, uid, err := v.ProfileAccount(ctx, s, token)
	if reason, ok := fault.As[interface {
		error
		AccountAbsent() bool
	}](err); ok && reason.AccountAbsent() {
		return "", 0, false, nil
	}
	return uuid, uid, err == nil, err
}
func BindReadRoutes(in ViewInputs) error {
	service := read.Service{Clock: in.Clock, Store: videoViews{in.Videos}, Accounts: viewers{in.Accounts}, Following: in.Following, Blocking: in.Blocking, History: in.History, Votes: in.Votes, SearchIndex: in.Search, Admission: in.Admission}
	return (httpapi.ReadHandlers{Service: service, Cookies: in.Cookies, JSON: in.JSON}).Register(in.Routes)
}
