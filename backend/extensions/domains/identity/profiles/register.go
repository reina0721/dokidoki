package profiles

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/review"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/settings"
)

type Operations interface {
	profile.Store
	settings.Store
	review.Mutations
}
type RouteInputs struct {
	Routes     transport.Routes
	Operations Operations
	Subjects   identity.Accounts
	Bootstrap  identity.Bootstrap
	Decisions  httpapi.Decisions
	Cookies    httpapi.Cookies
	JSON       httpapi.JSON
	Names      api.Names
	Audit      audit.Recorder
	Admission  admission.Policy
	Clock      clock.Source
	Random     entropy.Generator
}
type reviewRecords struct {
	review.Mutations
	views api.Composite
}

func (r reviewRecords) Reviews(ctx context.Context, q review.Query) ([]profile.Fields, int64, error) {
	rows, count, err := r.views.ReviewPage(ctx, q)
	if rows == nil || err != nil {
		return nil, count, err
	}
	out := make([]profile.Fields, len(rows))
	for i, row := range rows {
		out[i] = profile.RowFields(row)
	}
	return out, count, nil
}
func handlers(in RouteInputs, views api.Composite) httpapi.Handlers {
	profiles := profile.Service{Clock: in.Clock, Views: views, Store: in.Operations, Accounts: in.Subjects, Names: in.Names}
	h := httpapi.Handlers{Audit: in.Audit, Policy: in.Admission, Profile: profiles, Settings: settings.Service{Clock: in.Clock, Policy: in.Admission, Store: in.Operations, Accounts: in.Subjects},
		Review:    review.Service{Clock: in.Clock, Random: in.Random, Store: reviewRecords{in.Operations, views}, Accounts: in.Subjects, Names: profiles, Bootstrap: in.Bootstrap},
		Decisions: in.Decisions, Cookies: in.Cookies, JSON: in.JSON}
	return h
}

func BindRoutes(in RouteInputs) error { return handlers(in, nil).RegisterOperations(in.Routes) }

type ViewInputs struct {
	Routes    transport.Routes
	Views     api.Composite
	Decisions httpapi.Decisions
	Cookies   httpapi.Cookies
	JSON      httpapi.JSON
	Audit     audit.Recorder
	Admission admission.Policy
}

func BindViewRoutes(in ViewInputs) error {
	h := httpapi.Handlers{Policy: in.Admission, Audit: in.Audit, Decisions: in.Decisions, Cookies: in.Cookies, JSON: in.JSON,
		Profile: profile.Service{Views: in.Views}, Review: review.Service{Store: reviewRecords{views: in.Views}}}
	return h.RegisterViews(in.Routes)
}
