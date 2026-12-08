package maintenance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

const maxUIDDiagnostics = 32

func Repair(store datastore.Store) (port.Repair, error) {
	if store == nil {
		return port.Repair{}, port.ErrRepairDefinition
	}
	def := sequenceRepairDigest()
	check := func(p port.Checkpoint) bool {
		return p.Phase <= 1 && p.Cursor == 0 && len(p.Token) == 0
	}
	page := func(ctx context.Context, p port.Checkpoint, batch port.Batch) (port.Checkpoint, bool, error) {
		var highest int64
		err := store.ScanCollection(ctx, "user-auths", 256, func(rows []datastore.RawDoc) error {
			for _, row := range rows {
				n, ok := parsePositiveInt64(row.Doc["uid"])
				if !ok {
					p.Invalid++
					if len(p.Diagnostics) < maxUIDDiagnostics {
						recordID := row.ID
						if uuid, ok := row.Doc["UUID"].(string); ok && uuid != "" {
							recordID = uuid
						}
						p.Diagnostics = append(p.Diagnostics, port.RepairDiagnostic{
							RecordID:  recordID,
							Field:     "uid",
							Reason:    "malformed_uid",
							ValueType: fmt.Sprintf("%T", row.Doc["uid"]),
						})
					}
					continue
				}
				if n > highest {
					highest = n
				}
			}
			return nil
		})
		if err != nil && !errors.Is(err, datastore.ErrNotFound) {
			return p, false, err
		}
		p.Checked++
		if highest == 0 {
			p.Phase = 1
			return p, true, nil
		}
		current, err := store.EnsureSequenceAtLeast(ctx, "user", 0)
		if err != nil {
			return p, false, err
		}
		if current < highest {
			p.Pending++
			if batch.Apply {
				if _, err := store.EnsureSequenceAtLeast(ctx, "user", highest); err != nil {
					return p, false, err
				}
				p.Changed++
			}
		}
		p.Phase = 1
		return p, true, nil
	}
	return port.NewRepair("accounts.uid", 1, def, check, page)
}

func sequenceRepairDigest() string {
	d, _ := json.Marshal(struct {
		ID         string
		Namespace  string
		Version    int
		Maximum    int64
		Seed       bool
		Collection string
		Field      string
	}{
		ID:         "accounts.uid",
		Namespace:  "user",
		Version:    1,
		Maximum:    math.MaxInt64,
		Seed:       false,
		Collection: "user-auths",
		Field:      "uid",
	})
	sum := sha256.Sum256(d)
	return hex.EncodeToString(sum[:])
}

func parsePositiveInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), n >= 1
	case int32:
		return int64(n), n >= 1
	case int64:
		return n, n >= 1
	case float64:
		if math.IsNaN(n) || n < 1 || n >= math.Exp2(63) || math.Trunc(n) != n {
			return 0, false
		}
		return int64(n), true
	default:
		return 0, false
	}
}
