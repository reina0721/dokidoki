package store

import (
	"context"
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/internal/jumppolicy"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

// PolicyService owns the acyclic domains.vanity.allocator-policy runtime state.
// It depends solely on datastore.store (and optional clock) and performs zero I/O at bind time.
type PolicyService struct {
	store       datastore.Store
	clock       clock.Source
	uidEngine   *jumppolicy.Engine
	videoEngine *jumppolicy.Engine

	mu            sync.Mutex
	uidVaultCache []int64
	vidVaultCache []int64
}

// NewPolicyService constructs a zero-I/O PolicyService with empty default snapshots.
func NewPolicyService(ds datastore.Store, clk clock.Source) *PolicyService {
	return &PolicyService{
		store:       ds,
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
	if p == nil || p.store == nil {
		return nil
	}

	uidRules, vidRules, err := loadActiveSkipRules(ctx, p.store)
	if err != nil {
		return err
	}
	uidVault, vidVault, err := loadVaultNumbers(ctx, p.store)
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
	if p.store != nil {
		uidVault, vidVault, err := loadVaultNumbers(ctx, p.store)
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

func loadActiveSkipRules(ctx context.Context, ds datastore.Store) (uidRules []api.SkipRule, vidRules []api.SkipRule, err error) {
	var rows []skipRuleDoc
	if err := ds.Collection(colSkipRules).Find(ctx, datastore.Eq("enabled", true), datastore.FindOptions{}, &rows); err != nil {
		return nil, nil, err
	}
	for _, row := range rows {
		rule := row.toAPI()
		switch rule.Kind {
		case api.KindVideoID:
			vidRules = append(vidRules, rule)
		default:
			uidRules = append(uidRules, rule)
		}
	}
	return uidRules, vidRules, nil
}

func loadVaultNumbers(ctx context.Context, ds datastore.Store) (uidNums []int64, vidNums []int64, err error) {
	var rows []struct {
		Kind   string `store:"kind"`
		Number int64  `store:"number"`
	}
	if err := ds.Collection(colVault).Find(ctx, datastore.All(), datastore.FindOptions{
		Projection: []string{"kind", "number"},
	}, &rows); err != nil {
		return nil, nil, err
	}
	for _, row := range rows {
		if row.Number < 1 {
			continue
		}
		if row.Kind == api.KindVideoID {
			vidNums = append(vidNums, row.Number)
		} else {
			uidNums = append(uidNums, row.Number)
		}
	}
	return uidNums, vidNums, nil
}
