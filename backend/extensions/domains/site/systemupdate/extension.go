// Package systemupdate exposes RBAC- and Bearer-guarded admin update orchestration,
// dynamic multi-target driver configuration, custom script hooks, and live lifecycle receipt streams.
package systemupdate

import (
	"errors"
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	secretport "github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/internal/control"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/internal/httpapi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/internal/store"
)

type Guard = httpapi.Guard

type StoreInputs struct {
	Store datastore.Store
}

func BindStore(in StoreInputs) (out api.Store, err error) {
	if in.Store == nil {
		return nil, errors.New("domains.systemupdate.store requires datastore.store")
	}
	return store.NewRepository(in.Store), nil
}

type Inputs struct {
	Units      spi.UnitSink
	Routes     transport.Routes
	Store      api.Store
	Feed       release.FeedClient
	Host       release.HostAgent
	Secrets    secretport.Reader
	RuntimeCfg runtimecfg.Reader
	StorageGov storageport.GovernanceManager
	SafeHTTP   SafeHTTPClient
	Guard      Guard
	Responder  transport.Responder
	Audit      audit.Recorder
	Clock      clock.Source
	Random     io.Reader
}

func Register(in Inputs) error {
	if in.Routes == nil || in.Store == nil || in.Feed == nil || in.Host == nil || in.Guard == nil || in.Responder == nil || in.Audit == nil {
		return errors.New("domains.systemupdate.http requires routes, store, feed client, host agent, guard, responder, and audit recorder")
	}
	operatorHTTP, closeOperatorHTTP := resolveOperatorHTTPClient(in.SafeHTTP)
	svc := &control.Service{
		Store:             in.Store,
		Feed:              in.Feed,
		Host:              in.Host,
		Secrets:           in.Secrets,
		RuntimeCfg:        in.RuntimeCfg,
		StorageGov:        in.StorageGov,
		OutboundPost:      adaptSafeHTTPPoster(operatorHTTP),
		OutboundGet:       adaptSafeHTTPGetter(operatorHTTP),
		CloseOutboundHTTP: closeOperatorHTTP,
		Audit:             in.Audit,
		Clock:             in.Clock,
		Random:            in.Random,
	}
	if in.Units != nil {
		if err := in.Units.Add(svc.HostUnit()); err != nil {
			return err
		}
	}
	return httpapi.Register(in.Routes, svc, in.Guard, in.Responder)
}
