package indexrepair_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexworker"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/indexrepair"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type interruptEnroll struct {
	inner interface {
		Enroll(context.Context, int64) error
	}
	remaining int
}

type barrierEnroll struct {
	inner interface {
		Enroll(context.Context, int64) error
	}
	entered chan<- struct{}
	release <-chan struct{}
}

func (e barrierEnroll) Enroll(ctx context.Context, id int64) error {
	e.entered <- struct{}{}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-e.release:
		return e.inner.Enroll(ctx, id)
	}
}

func TestConcurrentInventoryAdvancesOneCheckpoint(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	ds := datastoretest.NewStore(t, "domains.videos")
	l := indexrepair.New(ds, indexrepair.Defaults())
	if err := ds.Collection("videos").InsertOne(ctx, datastore.Document{"videoId": int64(91)}); err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}, 2), make(chan struct{})
	scan := indexrepair.Inventory{Store: ds, Work: barrierEnroll{l, entered, release}}
	type result struct {
		p   indexworker.Page
		err error
	}
	out := make(chan result, 2)
	for range 2 {
		go func() { p, err := scan.Page(ctx); out <- result{p, err} }()
	}
	for range 2 {
		select {
		case <-entered:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	close(release)
	advanced := 0
	for range 2 {
		r := <-out
		if r.err != nil {
			t.Fatal(r.err)
		}
		if r.p.Advanced {
			advanced++
		}
	}
	p, err := scan.Progress(ctx)
	if advanced != 1 || err != nil || p.Revision != 1 || p.Source != "removed-videos" {
		t.Fatal(advanced, p, err)
	}
	var doc datastore.Document
	if err := ds.Collection(indexrepair.WorkCollection).FindOne(
		ctx,
		datastore.And(datastore.Eq("_id", int64(91)), datastore.Eq("generation", int64(1))),
		datastore.FindOneOptions{},
		&doc,
	); err != nil {
		t.Fatal(err)
	}
}

func TestManualPagesAreBoundedAndRedactHistoricalReason(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	ds := datastoretest.NewStore(t, "domains.videos")
	l := indexrepair.New(ds, indexrepair.Defaults())
	var docs []any
	for id := int64(1); id <= 35; id++ {
		docs = append(docs, datastore.Document{"_id": id, "generation": int64(4), "attempts": 2, "state": "manual", "reason": "untrusted-history-sentinel"})
	}
	if err := ds.Collection(indexrepair.WorkCollection).InsertMany(ctx, docs, true); err != nil {
		t.Fatal(err)
	}
	seen := map[int64]bool{}
	var after int64
	for _, count := range []int{32, 3} {
		var out bytes.Buffer
		u, err := indexworker.Ops(indexworker.OpsSettings{Action: "manual", ID: after}, l, indexrepair.Inventory{Store: ds, Work: l}, &out)
		if err != nil {
			t.Fatal(err)
		}
		if err = u.Start(ctx, nil, nil); err != nil || bytes.Contains(out.Bytes(), []byte("sentinel")) {
			t.Fatal("unexpected output", err)
		}
		var r report
		if err = json.Unmarshal(out.Bytes(), &r); err != nil || r.Manual == nil || len(r.Manual.Items) != count {
			t.Fatal(r, err)
		}
		for _, i := range r.Manual.Items {
			if i.Reason != "unknown" || seen[i.ID] || i.ID <= after || i.Attempts != 2 {
				t.Fatal(i)
			}
			seen[i.ID] = true
		}
		after = r.Manual.NextAfter
	}
	if len(seen) != 35 || after != 0 {
		t.Fatal(len(seen), after)
	}
}

func (e *interruptEnroll) Enroll(ctx context.Context, id int64) error {
	if e.remaining == 0 {
		return errors.New("interrupted page")
	}
	e.remaining--
	return e.inner.Enroll(ctx, id)
}

func TestInventoryPersistsBoundedPagesAndCatchesOldWriters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ds := datastoretest.NewStore(t, "domains.videos")
	l := indexrepair.New(ds, indexrepair.Defaults())
	scan := indexrepair.Inventory{Store: ds, Work: l}
	var out bytes.Buffer
	unit, err := indexworker.Ops(indexworker.OpsSettings{Action: "status"}, l, scan, &out)
	if err != nil {
		t.Fatal(err)
	}
	if err := unit.Start(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
	var r report
	if err := json.Unmarshal(out.Bytes(), &r); err != nil || r.Status == nil || r.Status.Inventory.Revision != 0 {
		t.Fatal(out.String(), err)
	}
	names, err := ds.ListCollections(ctx)
	if err != nil || len(names) != 0 {
		t.Fatal("status created collections", names, err)
	}
	if err := l.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	docs := make([]any, 0, 70)
	for id := 1; id <= 66; id++ {
		docs = append(docs, datastore.Document{"videoId": int32(id)})
	}
	docs = append(docs, datastore.Document{"videoId": 67.0}, datastore.Document{"videoId": 67.5}, datastore.Document{"videoId": []any{int64(68)}})
	if err := ds.Collection("videos").InsertMany(ctx, docs, true); err != nil {
		t.Fatal(err)
	}
	if err := ds.Collection("removed-videos").InsertOne(ctx, datastore.Document{"videoId": int64(100)}); err != nil {
		t.Fatal(err)
	}
	if err := ds.Collection(indexrepair.WorkCollection).InsertMany(ctx, []any{
		datastore.Document{"_id": int64(108), "state": "clean", "generation": int64(19)},
		datastore.Document{"_id": int64(109), "state": "manual", "generation": int64(9)},
	}, true); err != nil {
		t.Fatal(err)
	}

	broken := indexrepair.Inventory{Store: ds, Work: &interruptEnroll{inner: l, remaining: 2}}
	if _, err := broken.Page(ctx); err == nil {
		t.Fatal("expected interrupted partial page")
	}
	p, err := scan.Progress(ctx)
	if err != nil || p.Revision != 0 {
		t.Fatal(p, err)
	}
	first, err := scan.Page(ctx)
	if err != nil || first.Examined != 64 || !first.Advanced {
		t.Fatal(first, err)
	}
	if err = ds.Collection("videos").InsertOne(ctx, datastore.Document{"videoId": int64(900)}); err != nil {
		t.Fatal(err)
	}
	second := indexrepair.Inventory{Store: ds, Work: l}
	next, err := second.Page(ctx)
	if err != nil || next.Source != "videos" || next.Examined != 4 || next.Invalid != 1 {
		t.Fatal(next, err)
	}
	p, err = scan.Progress(ctx)
	if err != nil || p.Source != "removed-videos" || p.Revision != 2 || p.AdvancedAt == nil {
		t.Fatal(p, err)
	}
	for n := 0; n < 8; n++ {
		page, err := second.Page(ctx)
		if err != nil || page.Examined > 64 {
			t.Fatal(page, err)
		}
		if page.CycleComplete {
			break
		}
		if n == 7 {
			t.Fatal("cycle did not finish")
		}
	}
	checkState := func(id int64, state string, generation int64) {
		t.Helper()
		var doc datastore.Document
		if err := ds.Collection(indexrepair.WorkCollection).FindOne(
			ctx,
			datastore.And(datastore.Eq("_id", id), datastore.Eq("state", state), datastore.Eq("generation", generation)),
			datastore.FindOneOptions{},
			&doc,
		); err != nil {
			t.Fatalf("id %d: %v", id, err)
		}
	}
	for _, id := range []int64{1, 2, 66, 67, 100} {
		checkState(id, "waiting", 1)
	}
	checkState(108, "waiting", 20)
	checkState(109, "manual", 9)
	for range 2 {
		if _, err := second.Page(ctx); err != nil {
			t.Fatal(err)
		}
	}
	checkState(900, "waiting", 1)
	out.Reset()
	run, err := indexworker.Ops(indexworker.OpsSettings{Action: "replay", ID: 109}, l, scan, &out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{true, false} {
		out.Reset()
		if err := run.Start(ctx, nil, nil); err != nil {
			t.Fatal(err)
		}
		var rep report
		if err := json.Unmarshal(out.Bytes(), &rep); err != nil || rep.Replayed == nil || *rep.Replayed != want {
			t.Fatal(out.String(), err)
		}
	}
	checkState(109, "waiting", 10)
}
