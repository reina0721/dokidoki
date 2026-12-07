package store

import (
	"context"
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/internal/jumppolicy"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// PolicyService owns the acyclic domains.vanity.allocator-policy runtime state.
// It depends solely on database.connection (and optional clock) and performs zero I/O at bind time.
type PolicyService struct {
	db          docconn.Connection
	clock       clock.Source
	uidEngine   *jumppolicy.Engine
	videoEngine *jumppolicy.Engine

	mu            sync.Mutex
	uidVaultCache []int64
	vidVaultCache []int64
}

// NewPolicyService constructs a zero-I/O PolicyService with empty default snapshots.
func NewPolicyService(db docconn.Connection, clk clock.Source) *PolicyService {
	return &PolicyService{
		db:          db,
		clock:       clk,
		uidEngine:   jumppolicy.NewEngine(nil, nil),
		videoEngine: jumppolicy.NewEngine(nil, nil),
	}
}

// IDPolicy returns the lock-free O(1) UID jump policy bound to vanity.id-policy@1.
func (p *PolicyService) IDPolicy() api.IDPolicy {
	return p.uidEngine
}

// VideoIDPolicy returns the lock-free O(1) video ID jump policy.
func (p *PolicyService) VideoIDPolicy() api.IDPolicy {
	return p.videoEngine
}

// Unit registers host lifecycle startup loading so rules hydrate during Init rather than binding.
func (p *PolicyService) Unit(id string) host.Unit {
	return host.Unit{
		ID: id,
		Init: func(ctx context.Context, _ host.ResourceScope, _ host.TaskScope) error {
			return p.Reload(ctx)
		},
	}
}

// Reload fetches active skip rules and vault numbers from persistence and swaps snapshots atomically.
func (p *PolicyService) Reload(ctx context.Context) error {
	if p == nil || p.db == nil {
		return nil
	}
	db := docconn.Database(p.db)
	if db == nil {
		return nil
	}

	uidRules, vidRules, err := loadActiveSkipRules(ctx, db)
	if err != nil {
		return err
	}
	uidVault, vidVault, err := loadVaultNumbers(ctx, db)
	if err != nil {
		return err
	}

	p.mu.Lock()
	p.uidVaultCache = uidVault
	p.vidVaultCache = vidVault
	p.mu.Unlock()

	p.uidEngine.ReplaceSnapshot(uidRules, uidVault)
	p.videoEngine.ReplaceSnapshot(vidRules, vidVault)
	return nil
}

// UpdateRules hot-reloads the lock-free snapshot for kind immediately after rule updates.
func (p *PolicyService) UpdateRules(ctx context.Context, kind string, rules []api.SkipRule) error {
	if p == nil {
		return nil
	}
	if !api.ValidKind(kind) {
		return api.ErrInvalidInput
	}
	if err := jumppolicy.ValidateRules(rules); err != nil {
		return err
	}

	var vaultNums []int64
	if p.db != nil && docconn.Database(p.db) != nil {
		uidVault, vidVault, err := loadVaultNumbers(ctx, docconn.Database(p.db))
		if err != nil {
			return err
		}
		p.mu.Lock()
		p.uidVaultCache = uidVault
		p.vidVaultCache = vidVault
		p.mu.Unlock()
		if kind == api.KindUID {
			vaultNums = uidVault
		} else {
			vaultNums = vidVault
		}
	} else {
		p.mu.Lock()
		if kind == api.KindUID {
			vaultNums = append([]int64(nil), p.uidVaultCache...)
		} else {
			vaultNums = append([]int64(nil), p.vidVaultCache...)
		}
		p.mu.Unlock()
	}

	if kind == api.KindUID {
		p.uidEngine.ReplaceSnapshot(rules, vaultNums)
	} else {
		p.videoEngine.ReplaceSnapshot(rules, vaultNums)
	}
	return nil
}

func loadActiveSkipRules(ctx context.Context, db *mongo.Database) (uidRules []api.SkipRule, vidRules []api.SkipRule, err error) {
	cur, err := db.Collection(colSkipRules).Find(ctx, bson.M{"enabled": true})
	if err != nil {
		return nil, nil, err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var row skipRuleDoc
		if err := cur.Decode(&row); err != nil {
			return nil, nil, err
		}
		rule := row.toAPI()
		switch rule.Kind {
		case api.KindVideoID:
			vidRules = append(vidRules, rule)
		default:
			uidRules = append(uidRules, rule)
		}
	}
	return uidRules, vidRules, cur.Err()
}

func loadVaultNumbers(ctx context.Context, db *mongo.Database) (uidNums []int64, vidNums []int64, err error) {
	cur, err := db.Collection(colVault).Find(ctx, bson.M{}, options.Find().SetProjection(bson.M{"_id": 0, "kind": 1, "number": 1}))
	if err != nil {
		return nil, nil, err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var row struct {
			Kind   string `bson:"kind"`
			Number int64  `bson:"number"`
		}
		if err := cur.Decode(&row); err != nil {
			return nil, nil, err
		}
		if row.Number < 1 {
			continue
		}
		if row.Kind == api.KindVideoID {
			vidNums = append(vidNums, row.Number)
		} else {
			uidNums = append(uidNums, row.Number)
		}
	}
	return uidNums, vidNums, cur.Err()
}
