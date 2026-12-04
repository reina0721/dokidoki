package ledger

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	bolt "go.etcd.io/bbolt"
)

func TestLegacyPendingRequiresConfirmedDestination(t *testing.T) {
	cfg := Settings{Journal: filepath.Join(testcheckout.PrivateDir(t), "pending"), Capacity: 2}
	b, err := bolt.Open(cfg.Journal, 0600, nil)
	if err != nil {
		t.Fatal(err)
	}
	pending := fact(1)
	err = b.Update(func(tx *bolt.Tx) error {
		meta, err := tx.CreateBucket([]byte("destination"))
		if err != nil {
			return err
		}
		if err = meta.Put([]byte("database"), []byte("legacy")); err != nil {
			return err
		}
		q, err := tx.CreateBucket([]byte("pending"))
		if err != nil {
			return err
		}
		payload, err := json.Marshal(pending)
		if err != nil {
			return err
		}
		if err := q.Put([]byte(pending.ID), payload); err != nil {
			return err
		}
		return q.SetSequence(1)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	id := audit.DestinationIdentity{Logical: "ledger", Physical: "mongo.physical", Legacy: "legacy"}
	if j, err := openJournal(cfg, id); !errors.Is(err, errDestination) {
		if j != nil {
			j.db.Close()
		}
		t.Fatal("unconfirmed legacy replay", err)
	}
	id.Explicit = true
	j, err := openJournal(cfg, id)
	if err != nil {
		t.Fatal(err)
	}
	batch, err := j.batch("", 2)
	if err != nil || len(batch) != 1 || !audit.SameFact(batch[0].fact, pending) {
		t.Fatal("migration lost pending receipt", err)
	}
	if err := j.db.Close(); err != nil {
		t.Fatal(err)
	}
	for _, changed := range []audit.DestinationIdentity{{Logical: "other", Physical: id.Physical, Legacy: id.Legacy, Explicit: true}, {Logical: id.Logical, Physical: "mongo.different", Legacy: id.Legacy, Explicit: true}, {Logical: id.Logical, Physical: "sqlite.file", Explicit: true}} {
		if j, err := openJournal(cfg, changed); !errors.Is(err, errDestination) {
			if j != nil {
				j.db.Close()
			}
			t.Fatal("wrong destination received journal", err)
		}
	}
	j, err = openJournal(cfg, id)
	if err != nil {
		t.Fatal(err)
	}
	defer j.db.Close()
	err = j.db.View(func(tx *bolt.Tx) error {
		meta := tx.Bucket([]byte("destination"))
		if string(meta.Get([]byte("database"))) != "legacy" || string(meta.Get([]byte("version"))) != "2" {
			t.Fatal("migration lost legacy metadata")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
