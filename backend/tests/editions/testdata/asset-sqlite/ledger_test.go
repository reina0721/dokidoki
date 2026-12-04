package assets_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets"
	adapter "github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/adapters/sqlite"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	sqlitehost "github.com/reina0721/dokidoki/backend/extensions/system/sqlite"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type units []host.Unit

func (u *units) Add(v host.Unit) error { *u = append(*u, v); return nil }

type signer struct{ url string }

type instant struct{}

func (instant) Now() time.Time { return time.Unix(42, 0) }
func (s signer) IssueImage(ctx context.Context, ticket media.ImageTicket) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url+"/"+ticket.AssetName, nil)
	if err != nil {
		return "", err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	return res.Header.Get("Location"), nil
}

func TestGroupCoverCommitsBeforeSigningAndJoinsSlotMutations(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "assets.db")
	setups := sqlitehost.NewSetups()
	if err := adapter.RegisterSetups(setups); err != nil {
		t.Fatal(err)
	}
	var u units
	ports, err := sqlitehost.Bind(sqlitehost.Inputs{Units: &u, Settings: sqlitehost.Settings{Path: path, Mode: "writer"}, Setups: setups})
	if err != nil {
		t.Fatal(err)
	}
	app, err := host.New(host.Plan{Units: u}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err = app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := app.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	}()
	store, err := adapter.BindStore(adapter.Inputs{Database: ports.Database, Boundary: ports.Boundary})
	if err != nil {
		t.Fatal(err)
	}
	witness, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer witness.Close()
	const filename = "feed-group-cover-owner-00000000000000000000000000000000-42000"
	id := media.Fingerprint(filename)
	var calls atomic.Int32
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var status, owner, purpose string
		if err := witness.QueryRow("SELECT status,owner,purpose FROM asset_reservations WHERE id=?", id).Scan(&status, &owner, &purpose); err != nil || status != "reserved" || owner != "owner" || purpose != "group-cover" || r.URL.Path != "/"+filename {
			t.Error(status, owner, purpose, err)
		}
		w.Header().Set("Location", "/upload/group-file")
		w.WriteHeader(http.StatusCreated)
	}))
	defer peer.Close()
	covers, err := assets.BindCovers(assets.ImageInputs{Journal: store.Journal, Adapter: signer{peer.URL}, Clock: instant{}, Random: bytes.NewReader(make([]byte, 32))})
	if err != nil {
		t.Fatal(err)
	}
	location, name, err := covers.Group.GroupCover(ctx, "owner")
	if err != nil || location != "/upload/group-file" || name != filename {
		t.Fatal(location, name, err)
	}
	if _, _, err = covers.Group.GroupCover(ctx, "owner"); err == nil || calls.Load() != 1 {
		t.Fatal("collision sent twice", calls.Load(), err)
	}
	if err = store.Journal.Finish(ctx, name, false); err == nil {
		t.Fatal("late failure superseded success")
	}
	if err = store.Journal.Finish(ctx, name, true); err != nil {
		t.Fatal(err)
	}
	refs := store.References
	attach := func(tx context.Context, owner, f string) error {
		return refs.Attach(tx, owner, "group-cover", "group/g", "cover", f)
	}
	if err = attach(ctx, "owner", name); !errors.Is(err, transaction.ErrNotJoined) {
		t.Fatal("detached reference", err)
	}
	if err = ports.Transactor.Within(ctx, func(tx context.Context) error {
		if err := store.Journal.Reserve(tx, api.Reservation{ID: "nested", Name: "nested", Owner: "owner", Purpose: "group-cover", Created: time.Now()}); !errors.Is(err, transaction.ErrAlreadyJoined) {
			t.Fatal(err)
		}
		if err := attach(tx, "owner", name); err != nil {
			return err
		}
		return context.Canceled
	}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	var count int
	if err = witness.QueryRow("SELECT count(*) FROM asset_references").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	for _, c := range []struct{ owner, name, source string }{{"other", name, "ownership-mismatch"}, {"owner", "old-key", "historical"}, {"owner", "https://cdn.example/file?token=secret", "external"}, {"owner", "", "default"}, {"owner", name, "pending"}} {
		if err = ports.Transactor.Within(ctx, func(tx context.Context) error { return attach(tx, c.owner, c.name) }); err != nil {
			t.Fatal(err)
		}
		var source string
		var asset *string
		if err = witness.QueryRow("SELECT source,asset FROM asset_references WHERE entity='group/g' AND slot='cover'").Scan(&source, &asset); err != nil || source != c.source {
			t.Fatal(source, err)
		}
		if c.name == "" {
			if asset != nil {
				t.Fatal("default references an asset")
			}
		} else if asset == nil || *asset != media.Fingerprint(c.name) {
			t.Fatal("incorrect reference identity")
		}
	}
	if err = ports.Transactor.Within(ctx, func(tx context.Context) error { return refs.Mark(tx, "group/g", "approved") }); err != nil {
		t.Fatal(err)
	}
	if err = ports.Transactor.Within(ctx, func(tx context.Context) error { return refs.Detach(tx, "other", "group-cover", "group/g", "cover") }); err != nil {
		t.Fatal(err)
	}
	var stage string
	if err = witness.QueryRow("SELECT entity_stage FROM asset_references WHERE entity='group/g'").Scan(&stage); err != nil || stage != "approved" {
		t.Fatal(stage, err)
	}
	if err = ports.Transactor.Within(ctx, func(tx context.Context) error { return refs.Detach(tx, "owner", "group-cover", "group/g", "cover") }); err != nil {
		t.Fatal(err)
	}
	if err = witness.QueryRow("SELECT count(*) FROM asset_references").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	var status string
	if err = witness.QueryRow("SELECT status FROM asset_reservations WHERE id=?", id).Scan(&status); err != nil || status != "issued" {
		t.Fatal(status, err)
	}
}
