package coord

import (
	"context"
	"errors"
	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"testing"
)

func TestWarmBatchRejectsEverySlotIfOneFails(t *testing.T) {
	c, r, h, app := setupTestCoordinator(t, newBaseTopology(), NewSchemaCollection())
	a, _ := c.BindStore(spi.ConsumerScope{ManifestID: "domains.a"})
	b, _ := c.BindStore(spi.ConsumerScope{ManifestID: "domains.b"})
	if err := app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Stop(context.Background()) })
	h.setPingError("store_v2", errors.New("network down"))
	next := r.Snapshot()
	next.Bindings.Extensions["domains.a"] = "store_doc"
	next.Bindings.Extensions["domains.b"] = "store_v2"
	r.Update(next)
	if a.StoreID() != "store_v1" || b.StoreID() != "store_v1" {
		t.Errorf("partial cutover: %s %s", a.StoreID(), b.StoreID())
	}
	for _, id := range []string{"store_doc", "store_v2"} {
		if got := h.backends(id); len(got) != 1 || !got[0].closed.Load() {
			t.Errorf("candidate %s leaked", id)
		}
	}
	if h.backends("store_v1")[0].closed.Load() {
		t.Fatal("active backend closed on failed warmup")
	}
}

func TestWarmSeedAndReusedPoolPingBeforeAdmission(t *testing.T) {
	schemas := NewSchemaCollection()
	scope := spi.ConsumerScope{ManifestID: "domains.a"}
	seedFailure := true
	seeds := 0
	if err := schemas.AddScopedSchema(scope, datastoreport.SchemaSpec{ID: "warm.v1", Collections: []datastoreport.CollectionSpec{{Name: "docs"}}, Seed: func(_ context.Context, s datastoreport.Store) error {
		if s.StoreID() == "store_v2" {
			seeds++
			if seedFailure {
				return errors.New("recovery failed")
			}
		}
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	top := newBaseTopology()
	top.Bindings.Extensions["domains.b"] = "store_v2"
	c, r, h, app := setupTestCoordinator(t, top, schemas)
	a, _ := c.BindStore(scope)
	b, _ := c.BindStore(spi.ConsumerScope{ManifestID: "domains.b"})
	if err := app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Stop(context.Background()) })
	next := r.Snapshot()
	next.Bindings.Extensions["domains.a"] = "store_v2"
	h.setPingError("store_v2", errors.New("shared database offline"))
	r.Update(next)
	if a.StoreID() != "store_v1" || seeds != 0 {
		t.Errorf("reused unreachable pool admitted: %s seeds=%d", a.StoreID(), seeds)
	}
	h.setPingError("store_v2", nil)
	r.Update(next)
	if a.StoreID() != "store_v1" || seeds != 1 || b.StoreID() != "store_v2" || h.backends("store_v2")[0].closed.Load() {
		t.Errorf("seed rollback did not retain borrowed pool: %s seeds=%d", a.StoreID(), seeds)
	}
	seedFailure = false
	r.Update(next)
	if a.StoreID() != "store_v2" || seeds != 2 || len(h.backends("store_v2")) != 1 {
		t.Errorf("healthy retry failed: %s seeds=%d", a.StoreID(), seeds)
	}
}
