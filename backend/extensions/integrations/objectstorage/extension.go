// Package objectstorage provides a vendor-neutral pluggable object storage adapter.
package objectstorage

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/internal/factory"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Settings = config.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return config.Load(ctx, s)
}

type LocalTokenClaims = struct {
	Action      string
	Key         string
	UploadID    string
	ContentType string
	Disposition string
	PartNumber  int32
	MaxBytes    int64
	ExpiresAt   int64
}

type LocalTokenHandler interface {
	VerifyToken(token string, now time.Time) (LocalTokenClaims, error)
	VerifyAndWriteUpload(ctx context.Context, token string, r io.Reader, size int64) (etag string, written int64, err error)
	VerifyDownload(token string) (key, contentType, disposition string, err error)
	PutMultipartPart(ctx context.Context, key, uploadID string, partNumber int32, r io.Reader) (etag string, err error)
}

type Inputs struct {
	Units         spi.UnitSink
	Settings      Settings
	HTTP          *http.Client
	Gates         dependency.Factory
	Clock         clock.Source
	Random        io.Reader
	Logger        *slog.Logger
	Topology      storage.Router
	RuntimeCfg    runtimecfg.Reader
	Probers       storage.ProberSink
	SlotReporters storage.SlotReporterSink
	ObjectStores  objectstore.ProviderSink
	BlobMigrators storage.BlobMigratorSink
}

type Outputs struct {
	Store       objectstore.Store
	LocalTokens LocalTokenHandler
}

func Bind(in Inputs) (ports Outputs, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "storage.objects"}, in.Settings.Budget)
	if err != nil {
		return Outputs{}, err
	}
	proxy := factory.NewProxy(factory.ProxyOptions{
		Settings:   in.Settings,
		HTTP:       in.HTTP,
		Gate:       gate,
		Clock:      in.Clock,
		Random:     in.Random,
		Logger:     in.Logger,
		Topology:   in.Topology,
		RuntimeCfg: in.RuntimeCfg,
	})
	if in.Probers != nil {
		for _, prober := range factory.Probers(in.HTTP) {
			if err := in.Probers.AddProber(prober); err != nil {
				return Outputs{}, err
			}
		}
	}
	if in.SlotReporters != nil {
		if err := in.SlotReporters.AddSlotReporter(storage.SlotStatusReporter{
			ID:     "objectstorage",
			Report: proxy.SlotStatuses,
		}); err != nil {
			return Outputs{}, err
		}
	}
	if in.ObjectStores != nil {
		if err := in.ObjectStores.AddObjectStore(objectstore.ProviderEntry{
			ID:    "default",
			Store: proxy.Store(),
		}); err != nil {
			return Outputs{}, err
		}
	}
	if in.BlobMigrators != nil {
		if err := in.BlobMigrators.AddBlobMigrator(factory.NewBlobMigrator(in.Settings, in.HTTP, gate, in.Clock, in.Random)); err != nil {
			return Outputs{}, err
		}
	}
	if in.Units != nil {
		unit := host.Unit{
			ID: "integrations.objectstorage.store",
			Init: func(ctx context.Context, res host.ResourceScope, _ host.TaskScope) error {
				if err := proxy.Open(ctx); err != nil {
					return err
				}
				if err := res.Defer("object storage root", func(closeCtx context.Context) error {
					return proxy.Close(closeCtx)
				}); err != nil {
					return errors.Join(err, proxy.Close(ctx))
				}
				return nil
			},
			Quiesce: proxy.Quiesce,
		}
		if err := in.Units.Add(unit); err != nil {
			return Outputs{}, err
		}
	}
	return Outputs{
		Store:       proxy.Store(),
		LocalTokens: proxy.LocalTokens(),
	}, nil
}
