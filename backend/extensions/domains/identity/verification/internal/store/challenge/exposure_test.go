package challenge

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type spyStore struct {
	datastore.Store
	mu       sync.Mutex
	calls    int
	returned int
	leaked   bool
}

func (s *spyStore) Collection(name string) datastore.Collection {
	return spyCollection{Collection: s.Store.Collection(name), spy: s}
}

type spyCollection struct {
	datastore.Collection
	spy *spyStore
}

func (c spyCollection) checkProjection(proj []string) {
	forbidden := []string{"email", "deliveryGeneration", "createdBy", "oldExtraField"}
	c.spy.mu.Lock()
	defer c.spy.mu.Unlock()
	if len(proj) == 0 {
		c.spy.leaked = true
		return
	}
	for _, f := range forbidden {
		if slices.Contains(proj, f) {
			c.spy.leaked = true
		}
	}
}

func (c spyCollection) FindOne(ctx context.Context, filter datastore.Filter, opts datastore.FindOneOptions, out any) error {
	c.checkProjection(opts.Projection)
	err := c.Collection.FindOne(ctx, filter, opts, out)
	c.spy.mu.Lock()
	c.spy.calls++
	if err == nil {
		c.spy.returned++
	}
	c.spy.mu.Unlock()
	return err
}

func (c spyCollection) FindOneAndUpdate(ctx context.Context, filter datastore.Filter, mutation datastore.Mutation, opts datastore.FindOneAndUpdateOptions, out any) error {
	c.checkProjection(opts.Projection)
	return c.Collection.FindOneAndUpdate(ctx, filter, mutation, opts, out)
}

func TestProofResponseNeverReadsUsedExpiredOrUnrelatedFields(t *testing.T) {
	const private = "not-a-proof-field-private-sentinel"
	ctx := t.Context()
	rawDS := datastoretest.NewStore(t, "domains.verification", store.Schema())
	spy := &spyStore{Store: rawDS}
	s := Challenges{Store: spy}
	now := time.Now().UTC().Truncate(time.Millisecond)
	for _, bound := range []bool{false, true} {
		col, key := s.challenges(bound)
		for _, k := range []string{"used", "expired", "active"} {
			stamp := now.Add(-time.Minute)
			if k == "expired" {
				stamp = now.Add(-2 * time.Minute)
			}
			code := "000123"
			if k != "active" {
				code = private
			}
			doc := datastore.Document{
				"_id":                     datastore.NewID(),
				key:                       k,
				"exclusive":               "fixture",
				"email":                   k + "-" + private,
				"used":                    k == "used",
				"verificationCode":        code,
				"createdBy":               private,
				"verificationCreatedDate": stamp.UnixMilli(),
				"deliveryGeneration":      datastore.NewID(),
				"oldExtraField":           private,
				"totalCreateTimesToday":   1,
				"totalVerifierTimesToday": 0,
			}
			if err := col.InsertOne(ctx, doc); err != nil {
				t.Fatal(err)
			}
			proof, err := s.ClaimEmail(ctx, bound, k, "fixture", now, 5, time.Minute)
			if k == "active" {
				if err != nil || proof.Code != code || proof.Created != stamp.UnixMilli() || proof.Attempts != 1 || proof.Sends != 1 {
					t.Fatal("active exact-TTL boundary or proof DTO changed", err)
				}
			} else if !errors.Is(err, datastore.ErrNotFound) {
				t.Fatal("received inactive challenge", err)
			}
		}
	}
	spy.mu.Lock()
	defer spy.mu.Unlock()
	if spy.calls != 6 || spy.returned != 2 || spy.leaked {
		t.Fatal("proof data exposure changed", spy.calls, spy.returned, spy.leaked)
	}
}
