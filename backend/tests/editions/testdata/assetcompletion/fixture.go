// Package completion verifies the same durable ownership and replay rules on
// the actual dialects, including references recorded before the receipt.
package completion

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
)

func Check(t *testing.T, tx transaction.Transactor, journal api.Journal, facts api.CompletionStore, refs api.References, source func(string) string) {
	t.Helper()
	ctx := t.Context()
	size := int64(171)
	good := media.Completion{ReservationID: "session1", Owner: "17", Purpose: "video-stream", Object: "opaque", Version: "v1", Playback: "https://playback.test/opaque/manifest/video.mpd", Bytes: size}
	confirm := func(f media.Completion) error {
		return tx.Within(ctx, func(work context.Context) error { return facts.RecordCompletion(work, f) })
	}
	attach := func(owner, slot, link string) error {
		return tx.Within(ctx, func(work context.Context) error {
			return refs.Attach(work, owner, good.Purpose, "video/18", slot, link)
		})
	}
	for _, id := range []string{good.ReservationID, "session2"} {
		if err := journal.Reserve(ctx, api.Reservation{ID: id, Owner: good.Owner, Purpose: good.Purpose, Created: time.Now(), DeclaredBytes: &size}); err != nil {
			t.Fatal(err)
		}
		if err := journal.Finish(ctx, id, true); err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range []struct{ owner, slot, link string }{{"17", "1", good.Object}, {"17", "2", good.Playback}, {"18", "3", good.Playback}} {
		if e := attach(row.owner, row.slot, row.link); e != nil {
			t.Fatal(e)
		}
	}
	if source("1") != "historical" || source("2") != "external" {
		t.Fatal("identity inferred before verified receipt")
	}
	for _, bad := range []func(*media.Completion){func(f *media.Completion) { f.Owner = "18" }, func(f *media.Completion) { f.Bytes++ }, func(f *media.Completion) { f.Purpose = "avatar" }, func(f *media.Completion) { f.ReservationID = "unknown" }, func(f *media.Completion) { f.Playback += "?token=secret" }} {
		f := good
		bad(&f)
		if e := confirm(f); !errors.Is(e, api.ErrCompletion) {
			t.Fatal("unbound evidence accepted", e)
		}
	}
	fail := errors.New("business failed after receipt")
	if e := tx.Within(ctx, func(work context.Context) error {
		if e := facts.RecordCompletion(work, good); e != nil {
			return e
		}
		return fail
	}); !errors.Is(e, fail) || source("2") != "external" {
		t.Fatal("rolled-back completion escaped", e)
	}
	for range 2 {
		if e := confirm(good); e != nil {
			t.Fatal("valid receipt", e)
		}
	}
	if source("1") != "pending" || source("2") != "pending" || source("3") != "ownership-mismatch" {
		t.Fatal("late receipt failed to reconcile origin", source("1"), source("2"), source("3"))
	}
	for _, bad := range []func(*media.Completion){func(f *media.Completion) { f.ReservationID = "session2" }, func(f *media.Completion) { f.Version = "v2" }, func(f *media.Completion) { f.Object = "replacement" }, func(f *media.Completion) { f.Playback = "https://playback.test/new" }} {
		f := good
		bad(&f)
		if e := confirm(f); !errors.Is(e, api.ErrCompletion) {
			t.Fatal("conflicting immutable version", e)
		}
	}
	if e := attach("17", "4", good.Playback); e != nil || source("4") != "pending" {
		t.Fatal("new business reference lost confirmed mapping", e)
	}
	// A failed business attachment leaves the immutable completion available
	// to a later correct association; no object is removed by that failure.
	err := tx.Within(ctx, func(work context.Context) error {
		if e := refs.Detach(work, "17", good.Purpose, "video/18", "4"); e != nil {
			return e
		}
		return fail
	})
	if !errors.Is(err, fail) || source("4") != "pending" {
		t.Fatal("lost association on business rollback", err)
	}
}
