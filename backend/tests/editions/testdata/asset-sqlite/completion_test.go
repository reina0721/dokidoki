package assets_test

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/adapters/sqlite"
	system "github.com/reina0721/dokidoki/backend/extensions/system/sqlite"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/editions/testdata/assetcompletion"
	"path/filepath"
	"testing"
)

type collected []host.Unit

func (p *collected) Add(unit host.Unit) error { *p = append(*p, unit); return nil }

func TestVerifiedUploadBindsReservationAndObjectVersion(t *testing.T) {
	var units collected
	setup := system.NewSetups()
	if err := sqlite.RegisterSetups(setup); err != nil {
		t.Fatal(err)
	}
	pool, err := system.Bind(system.Inputs{Units: &units, Setups: setup, Settings: system.Settings{Path: filepath.Join(t.TempDir(), "media.db"), Mode: "writer"}})
	if err != nil {
		t.Fatal(err)
	}
	app, err := host.New(host.Plan{Units: units}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err = app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	})
	port, err := sqlite.BindStore(sqlite.Inputs{Database: pool.Database, Boundary: pool.Boundary})
	if err != nil {
		t.Fatal(err)
	}
	completion.Check(t, pool.Transactor, port.Journal, port.Completion, port.References, func(slot string) string {
		t.Helper()
		r, err := pool.Database.Runner(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		var source string
		if err = r.QueryRowContext(t.Context(), "SELECT source FROM asset_references WHERE entity=? AND slot=?", "video/18", slot).Scan(&source); err != nil {
			t.Fatal(err)
		}
		return source
	})
}
