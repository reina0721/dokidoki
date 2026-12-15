package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	ctrlcrypto "github.com/reina0721/dokidoki/backend/extensions/system/controlconfig/internal/crypto"
)

const ControlRedirectNamespace = "system.control_redirect"

var _ runtimecfg.KeyringController = (*Service)(nil)

// KeyringInfo returns active and loaded envelope encryption key identifiers and last rotation timestamp.
func (s *Service) KeyringInfo() (activeKeyID string, loadedKeyIDs []string, lastRotatedAt int64) {
	box, err := s.ensureBox()
	if err != nil || box == nil {
		return "", nil, 0
	}
	return box.Info()
}

// RotateKey promotes a new master key (generating a random 32-byte key when newRawMasterKey is blank),
// persists the updated multi-key ring on single_node deployments, and re-encrypts all persisted
// sensitive namespace fields in-place with zero downtime.
func (s *Service) RotateKey(ctx context.Context, newKeyID, newRawMasterKey, actorAccountID, note string) (int, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	box, err := s.ensureBox()
	if err != nil {
		return 0, err
	}
	curID, loaded, _ := box.Info()
	kid := strings.TrimSpace(newKeyID)
	if kid == "" {
		kid = fmt.Sprintf("k%d", len(loaded)+1)
		for slices.Contains(loaded, kid) {
			kid += "_r"
		}
	}
	if kid == curID {
		return 0, fmt.Errorf("%w: new key ID %q matches currently active key", runtimecfg.ErrInvalidInput, kid)
	}
	secret := strings.TrimSpace(newRawMasterKey)
	now := s.nowMillis()
	if s.clusterMode == storageport.ClusterStatelessHA {
		if secret != "" || !box.HasKey(kid) {
			return 0, fmt.Errorf("%w: stateless_ha rejects volatile single-node RAM key generation; pre-distribute a shared CONFIG_MASTER_KEY ring or external KMS key across all replicas before rotating", storageport.ErrInvalidStorageState)
		}
		if err := box.PromoteLoadedKey(kid, now); err != nil {
			return 0, err
		}
	} else {
		if secret == "" {
			secret, err = ctrlcrypto.GenerateRandomKey()
			if err != nil {
				return 0, err
			}
		}
		if err := box.ActivateKey(kid, secret, now); err != nil {
			return 0, err
		}
		if err := ctrlcrypto.PersistKeyring(s.dataDir, box); err != nil {
			return 0, err
		}
	}

	s.writeMu.RLock()
	b, rel, acqErr := s.acquireBackend()
	if acqErr != nil {
		s.writeMu.RUnlock()
		return 0, acqErr
	}
	specs := s.ListSchemas()
	reencrypted := 0
	var maxSeq int64
	changeNote := strings.TrimSpace(note)
	if changeNote == "" {
		changeNote = fmt.Sprintf("online master key rotation %s -> %s", curID, kid)
	}
	actor := strings.TrimSpace(actorAccountID)
	if actor == "" {
		actor = "system.controlconfig.keyring"
	}

	for _, spec := range specs {
		if !schemaHasSensitiveFields(spec) {
			continue
		}
		curRec, found, getErr := b.GetNamespace(ctx, spec.Namespace)
		if getErr != nil {
			rel()
			s.writeMu.RUnlock()
			return reencrypted, getErr
		}
		if !found || len(curRec.Values) == 0 {
			continue
		}
		updated := runtimecfg.CloneValues(curRec.Values)
		changed := false
		for _, f := range spec.Fields {
			if !f.Sensitive {
				continue
			}
			rawVal, ok := updated[f.Key].(string)
			if !ok || rawVal == "" {
				continue
			}
			resealed, didReseal, rErr := box.Reencrypt(spec.Namespace, f.Key, rawVal)
			if rErr != nil {
				rel()
				s.writeMu.RUnlock()
				return reencrypted, fmt.Errorf("reencrypt %s.%s: %w", spec.Namespace, f.Key, rErr)
			}
			if didReseal {
				updated[f.Key] = resealed
				changed = true
			}
		}
		if !changed {
			continue
		}
		rawJSON, mErr := json.Marshal(updated)
		if mErr != nil {
			rel()
			s.writeMu.RUnlock()
			return reencrypted, mErr
		}
		prevVer := curRec.Version
		nextVer := prevVer + 1
		rec := runtimecfg.NamespaceRecord{
			Namespace:      spec.Namespace,
			Version:        nextVer,
			Values:         updated,
			RawJSON:        rawJSON,
			UpdatedBy:      actor,
			ChangeNote:     changeNote,
			UpdatedAtMilli: now,
		}
		rev := runtimecfg.NamespaceRevision{
			Namespace:      spec.Namespace,
			Version:        nextVer,
			Values:         runtimecfg.CloneValues(updated),
			RawJSON:        slices.Clone(rawJSON),
			ActorAccountID: actor,
			ChangeNote:     changeNote,
			Action:         "update",
			CreatedAtMilli: now,
		}
		seq, sErr := b.SaveNamespace(ctx, rec, rev, &prevVer, runtimecfg.ReloadHot)
		if sErr != nil {
			rel()
			s.writeMu.RUnlock()
			return reencrypted, sErr
		}
		if seq > maxSeq {
			maxSeq = seq
		}
		reencrypted++
	}
	rel()
	s.writeMu.RUnlock()
	if maxSeq > 0 {
		_ = s.applyCommitted(ctx, maxSeq)
	}
	return reencrypted, nil
}

// MigrateBackend opens a candidate remote or local ConfigStore endpoint, copies all active
// configuration namespaces and feature flags transactionally, and hot-swaps the active
// control-plane backend without dropping live snapshots.
func (s *Service) MigrateBackend(ctx context.Context, target any, actorAccountID, note string) (int, int, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return 0, 0, err
	}
	ep, ok := target.(storageport.Endpoint)
	if !ok {
		return 0, 0, fmt.Errorf("%w: target must be storage.Endpoint", runtimecfg.ErrInvalidInput)
	}

	nextBackend, err := OpenBackend(ep, s.backends)
	if err != nil {
		return 0, 0, err
	}
	if err := nextBackend.Open(ctx); err != nil {
		return 0, 0, err
	}
	committed := false
	defer func() {
		if !committed {
			// Release uncommitted candidate control-store backend on aborted migration.
			_ = nextBackend.Close(context.Background())
		}
	}()
	if err := nextBackend.Ping(ctx); err != nil {
		return 0, 0, fmt.Errorf("ping candidate control store: %w", err)
	}

	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	curBackend, curRel, acqErr := s.acquireBackend()
	if acqErr != nil {
		return 0, 0, acqErr
	}
	defer curRel()
	actor := strings.TrimSpace(actorAccountID)
	if actor == "" {
		actor = "system.storage.control-migrator"
	}
	changeNote := strings.TrimSpace(note)
	if changeNote == "" {
		changeNote = "control-plane store live migration"
	}
	now := s.nowMillis()

	// Copy all registered namespaces (preserving sealed ciphertexts intact).
	migratedNS := 0
	for _, spec := range s.schemas.Snapshot(s.localPolicy) {
		rec, found, gErr := curBackend.GetNamespace(ctx, spec.Namespace)
		if gErr != nil {
			return 0, 0, gErr
		}
		if !found {
			continue
		}
		existingDst, dstFound, dErr := nextBackend.GetNamespace(ctx, spec.Namespace)
		if dErr != nil {
			return 0, 0, dErr
		}
		expectedVer := int64(0)
		nextVer := rec.Version
		if nextVer < 1 {
			nextVer = 1
		}
		if dstFound {
			expectedVer = existingDst.Version
			if existingDst.Version >= nextVer {
				nextVer = existingDst.Version + 1
			}
		}
		rawJSON := rec.RawJSON
		if len(rawJSON) == 0 {
			rawJSON, _ = json.Marshal(rec.Values)
		}
		cpRec := runtimecfg.NamespaceRecord{
			Namespace:      spec.Namespace,
			Version:        nextVer,
			Values:         runtimecfg.CloneValues(rec.Values),
			RawJSON:        slices.Clone(rawJSON),
			UpdatedBy:      actor,
			ChangeNote:     changeNote,
			UpdatedAtMilli: now,
		}
		cpRev := runtimecfg.NamespaceRevision{
			Namespace:      spec.Namespace,
			Version:        nextVer,
			Values:         runtimecfg.CloneValues(rec.Values),
			RawJSON:        slices.Clone(rawJSON),
			ActorAccountID: actor,
			ChangeNote:     changeNote,
			Action:         "update",
			CreatedAtMilli: now,
		}
		if _, sErr := nextBackend.SaveNamespace(ctx, cpRec, cpRev, &expectedVer, runtimecfg.ReloadHot); sErr != nil {
			return 0, 0, fmt.Errorf("copy namespace %s to target control store: %w", spec.Namespace, sErr)
		}
		migratedNS++
	}

	// Copy all feature flags in bounded pages.
	migratedFlags := 0
	for page := 1; ; page++ {
		flags, _, fErr := curBackend.ListFlags(ctx, page, 100)
		if fErr != nil {
			return 0, 0, fErr
		}
		if len(flags) == 0 {
			break
		}
		for _, fl := range flags {
			dstFl, dstFound, gErr := nextBackend.GetFlag(ctx, fl.Key)
			if gErr != nil {
				return 0, 0, gErr
			}
			if !dstFound {
				cp := fl
				cp.Version = 1
				rev := runtimecfg.FeatureFlagRevision{
					Key: cp.Key, Version: 1, Snapshot: cp, ActorAccountID: actor,
					Action: "create", Reason: changeNote, CreatedAtMilli: now,
				}
				if _, iErr := nextBackend.InsertFlag(ctx, cp, rev); iErr != nil {
					return 0, 0, fmt.Errorf("copy flag %s: %w", fl.Key, iErr)
				}
			} else {
				prev := dstFl.Version
				cp := fl
				cp.Version = prev + 1
				rev := runtimecfg.FeatureFlagRevision{
					Key: cp.Key, Version: cp.Version, Snapshot: cp, ActorAccountID: actor,
					Action: "update", Reason: changeNote, CreatedAtMilli: now,
				}
				if _, uErr := nextBackend.SaveFlag(ctx, cp, rev, &prev); uErr != nil {
					return 0, 0, fmt.Errorf("update copied flag %s: %w", fl.Key, uErr)
				}
			}
			migratedFlags++
		}
		if len(flags) < 100 {
			break
		}
	}

	seq, err := nextBackend.LatestChangeSeq(ctx)
	if err != nil {
		return 0, 0, err
	}

	// Write encrypted redirect marker into the retiring control store BEFORE swapping backendPool
	// so sibling OS processes polling curBackend discover the new control store immediately.
	if err := s.writeControlRedirectRecord(ctx, curBackend, ep, actor, changeNote, now); err != nil {
		return 0, 0, fmt.Errorf("persist control redirect marker: %w", err)
	}

	if _, err := s.backendPool.Swap(ep.ID, ep.Driver, ep.ID+":"+ep.Driver, nextBackend, func(closeCtx context.Context) error {
		return nextBackend.Close(closeCtx)
	}); err != nil {
		return 0, 0, err
	}
	s.backendMu.Lock()
	s.endpoint = ep.Clone()
	s.backendMu.Unlock()
	committed = true
	s.signalPushRebind()
	s.notifyControlEndpointObservers(ep.Clone())

	clear(s.dirtyNamespaces)
	s.scannedSeq.Store(seq)
	s.appliedSeq.Store(seq)
	if err := s.hydrateAllSnapshots(ctx); err != nil {
		return migratedNS, migratedFlags, errors.Join(errors.New("control store swapped with snapshot refresh warning"), err)
	}
	return migratedNS, migratedFlags, nil
}

func (s *Service) writeControlRedirectRecord(ctx context.Context, dst Backend, targetEP storageport.Endpoint, actor, note string, now int64) error {
	epJSON, err := json.Marshal(targetEP)
	if err != nil {
		return err
	}
	encodedPayload := string(epJSON)
	if box, bErr := s.ensureBox(); bErr == nil && box != nil && box.Enabled() {
		sealed, encErr := box.Encrypt(ControlRedirectNamespace, "endpoint_json", encodedPayload)
		if encErr != nil {
			return encErr
		}
		encodedPayload = sealed
	}
	existing, found, err := dst.GetNamespace(ctx, ControlRedirectNamespace)
	if err != nil {
		return err
	}
	var expectedVer int64
	nextVer := int64(1)
	if found {
		expectedVer = existing.Version
		nextVer = existing.Version + 1
	}
	vals := map[string]any{
		"endpoint_json": encodedPayload,
		"switched_at":   now,
	}
	rawJSON, err := json.Marshal(vals)
	if err != nil {
		return err
	}
	rec := runtimecfg.NamespaceRecord{
		Namespace:      ControlRedirectNamespace,
		Version:        nextVer,
		Values:         vals,
		RawJSON:        rawJSON,
		UpdatedBy:      actor,
		ChangeNote:     note,
		UpdatedAtMilli: now,
	}
	rev := runtimecfg.NamespaceRevision{
		Namespace:      ControlRedirectNamespace,
		Version:        nextVer,
		Values:         runtimecfg.CloneValues(vals),
		RawJSON:        slices.Clone(rawJSON),
		ActorAccountID: actor,
		ChangeNote:     note,
		Action:         "update",
		CreatedAtMilli: now,
	}
	_, err = dst.SaveNamespace(ctx, rec, rev, &expectedVer, runtimecfg.ReloadHot)
	return err
}

func (s *Service) decodeControlRedirectRecord(rec runtimecfg.NamespaceRecord) (storageport.Endpoint, bool) {
	rawField, ok := rec.Values["endpoint_json"].(string)
	if !ok || strings.TrimSpace(rawField) == "" {
		return storageport.Endpoint{}, false
	}
	plain := rawField
	if ctrlcrypto.IsEncrypted(rawField) {
		box, err := s.ensureBox()
		if err != nil || box == nil {
			return storageport.Endpoint{}, false
		}
		dec, err := box.Decrypt(ControlRedirectNamespace, "endpoint_json", rawField)
		if err != nil {
			return storageport.Endpoint{}, false
		}
		plain = dec
	}
	var ep storageport.Endpoint
	if err := json.Unmarshal([]byte(plain), &ep); err != nil {
		return storageport.Endpoint{}, false
	}
	if strings.TrimSpace(ep.ID) == "" || strings.TrimSpace(ep.Driver) == "" {
		return storageport.Endpoint{}, false
	}
	return ep, true
}
