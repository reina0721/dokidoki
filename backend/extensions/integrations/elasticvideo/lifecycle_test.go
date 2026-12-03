package elasticvideo_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/elasticvideo"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type discoveryUnit struct{ unit host.Unit }

func (d *discoveryUnit) Add(u host.Unit) error { d.unit = u; return nil }

func TestOnlyDynamicIndexAcquiresDiscoveryLifecycle(t *testing.T) {
	for _, values := range []section{{}, {"ELASTICSEARCH_CLUSTER_HOST": "http://127.0.0.1", "ELASTICSEARCH_ADMIN_USERNAME": "fixture", "ELASTICSEARCH_ADMIN_PASSWORD": "synthetic", "ELASTICSEARCH_VIDEO_INDEX": "fixed"}} {
		sink := &discoveryUnit{}
		cfg, err := elasticvideo.LoadAccess(t.Context(), values)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := elasticvideo.BindManaged(elasticvideo.Inputs{Units: sink, Settings: cfg, Client: &http.Client{}}); err != nil || sink.unit.ID != "" {
			t.Fatal("idle discovery acquired a host resource", sink.unit.ID, err)
		}
	}
}

func TestHostJoinsMetadataOnShutdownAndInitRollback(t *testing.T) {
	for _, phase := range []string{"shutdown", "init rollback"} {
		t.Run(phase, func(t *testing.T) {
			started, stopped, finished := make(chan struct{}), make(chan struct{}), make(chan error, 1)
			peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				close(started)
				<-r.Context().Done()
				close(stopped)
			}))
			t.Cleanup(peer.Close)
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			cfg, err := elasticvideo.LoadAccess(ctx, section{"ELASTICSEARCH_CLUSTER_HOST": peer.URL, "ELASTICSEARCH_ADMIN_USERNAME": "fixture", "ELASTICSEARCH_ADMIN_PASSWORD": "synthetic"})
			if err != nil {
				t.Fatal(err)
			}
			sink := &discoveryUnit{}
			bound, err := elasticvideo.BindManaged(elasticvideo.Inputs{Units: sink, Settings: cfg, Client: peer.Client()})
			reader := bound.Reader
			if err != nil {
				t.Fatal(err)
			}
			begin := func() error {
				go func() { _, err := reader.Search(ctx, "fixture"); finished <- err }()
				select {
				case <-started:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			plan := host.Plan{Units: []host.Unit{sink.unit}}
			fail := errors.New("fixture initialization failure")
			if phase == "init rollback" {
				plan.Units = append(plan.Units, host.Unit{ID: "consumer", Init: func(context.Context, host.ResourceScope, host.TaskScope) error {
					if err := begin(); err != nil {
						return err
					}
					return fail
				}})
				plan.Edges = []host.Edge{{From: sink.unit.ID, To: "consumer", Reason: "video-search.candidates"}}
			}
			app, err := host.New(plan, host.Options{ShutdownTimeout: 2 * time.Second})
			if err != nil {
				t.Fatal(err)
			}
			err = app.Start(ctx)
			if phase == "shutdown" {
				if err != nil {
					t.Fatal(err)
				}
				if err := begin(); err != nil {
					t.Fatal(err)
				}
				if err := app.Stop(ctx); err != nil {
					t.Fatal(err)
				}
			} else if !errors.Is(err, fail) {
				t.Fatal("unexpected rollback", err)
			}
			select {
			case <-stopped:
			case <-ctx.Done():
				t.Fatal("host left physical request active")
			}
			select {
			case err := <-finished:
				if err == nil {
					t.Fatal("discovery succeeded while shutting down")
				}
			case <-ctx.Done():
				t.Fatal("host left caller blocked")
			}
		})
	}
}
