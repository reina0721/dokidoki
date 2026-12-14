package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type upsertPoolRequest struct {
	Pool            storageport.StoragePool `json:"pool"`
	ExpectedVersion *int64                  `json:"expectedVersion,omitempty"`
	ChangeNote      string                  `json:"changeNote,omitempty"`
}

type cordonStoreRequest struct {
	Cordoned   bool   `json:"cordoned"`
	ChangeNote string `json:"changeNote,omitempty"`
}

type migrateControlStoreRequest struct {
	TargetEndpoint endpointInput `json:"targetEndpoint"`
	ChangeNote     string        `json:"changeNote,omitempty"`
}

type rotateKeyringRequest struct {
	NewKeyID   string `json:"newKeyId,omitempty"`
	ChangeNote string `json:"changeNote,omitempty"`
}

type controlMigrationRequest struct {
	Action              storageport.MigrationAction `json:"action"`
	ThrottleBytesPerSec int64                       `json:"throttleBytesPerSec,omitempty"`
}

type updateBackupPolicyRequest struct {
	Policy     storageport.BackupPolicy `json:"policy"`
	ChangeNote string                   `json:"changeNote,omitempty"`
}

type startCloneHTTPRequest struct {
	Mode                  storageport.CloneMode `json:"mode"`
	SourceBackupID        string                `json:"sourceBackupId,omitempty"`
	TargetEndpoint        endpointInput         `json:"targetEndpoint"`
	SliceDays             int                   `json:"sliceDays,omitempty"`
	SamplePercent         int                   `json:"samplePercent,omitempty"`
	SanitizePII           bool                  `json:"sanitizePii"`
	QuarantineSideEffects bool                  `json:"quarantineSideEffects"`
	Note                  string                `json:"note,omitempty"`
}

func (h Handlers) governance() storageport.GovernanceManager {
	if h.Governance != nil {
		return h.Governance
	}
	if gov, ok := h.Manager.(storageport.GovernanceManager); ok {
		return gov
	}
	return nil
}

func (h Handlers) requireGovernance(w http.ResponseWriter, r *http.Request) (storageport.GovernanceManager, bool) {
	gov := h.governance()
	if gov == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.governance_unavailable", nil)
		return nil, false
	}
	return gov, true
}

func (h Handlers) upsertPool(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()
	gov, ok := h.requireGovernance(w, r)
	if !ok {
		return
	}

	poolID := strings.TrimSpace(r.PathValue("poolId"))
	if !storeIDRe.MatchString(poolID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil, transport.FieldError{
			Field:   "poolId",
			Code:    "validation.invalid_format",
			Message: "poolId must match ^[a-z][a-z0-9_-]{1,47}$",
		})
		return
	}
	var body upsertPoolRequest
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	if id := strings.TrimSpace(body.Pool.ID); id != "" && id != poolID {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil, transport.FieldError{
			Field:   "pool.id",
			Code:    "validation.invalid_value",
			Message: "pool.id must match path poolId",
		})
		return
	}
	body.Pool.ID = poolID
	note := strings.TrimSpace(body.ChangeNote)
	if utf8.RuneCountInString(note) > maxNoteRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil)
		return
	}

	view, err := gov.UpsertPool(r.Context(), body.Pool, body.ExpectedVersion, p.AccountID, note)
	ev := audit.Event{
		Action:  audit.Define("admin.infrastructure.pool.upsert"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("storage_pool", poolID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeGovernanceErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, ev)
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, h.enrichTopologyView(view))
}

func (h Handlers) deletePool(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()
	gov, ok := h.requireGovernance(w, r)
	if !ok {
		return
	}

	poolID := strings.TrimSpace(r.PathValue("poolId"))
	if !storeIDRe.MatchString(poolID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil)
		return
	}
	expectedVersion, verErr := parseOptionalExpectedVersion(r.URL.Query().Get("expectedVersion"))
	if verErr != nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil, *verErr)
		return
	}
	note := strings.TrimSpace(r.URL.Query().Get("changeNote"))

	view, err := gov.DeletePool(r.Context(), poolID, expectedVersion, p.AccountID, note)
	ev := audit.Event{
		Action:  audit.Define("admin.infrastructure.pool.delete"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("storage_pool", poolID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeGovernanceErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, ev)
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, h.enrichTopologyView(view))
}

func (h Handlers) cordonStore(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()
	gov, ok := h.requireGovernance(w, r)
	if !ok {
		return
	}

	storeID := strings.TrimSpace(r.PathValue("storeId"))
	if !storeIDRe.MatchString(storeID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil)
		return
	}
	var body cordonStoreRequest
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	health, err := gov.SetNodeCordon(r.Context(), storeID, body.Cordoned, p.AccountID, strings.TrimSpace(body.ChangeNote))
	ev := audit.Event{
		Action:  audit.Define("admin.infrastructure.store.cordon"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("storage_store", storeID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeGovernanceErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, ev)
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, health)
}

func (h Handlers) migrateControlStore(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()
	gov, ok := h.requireGovernance(w, r)
	if !ok {
		return
	}

	var body migrateControlStoreRequest
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.TargetEndpoint.ID) == "" {
		body.TargetEndpoint.ID = "control_remote"
	}
	ep, errs := validateEndpointInput(body.TargetEndpoint, "targetEndpoint.", false)
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil, errs...)
		return
	}
	res, err := gov.MigrateControlStore(r.Context(), storageport.ControlMigrationRequest{
		TargetEndpoint: ep,
		ChangeNote:     strings.TrimSpace(body.ChangeNote),
	}, p.AccountID)
	ev := audit.Event{
		Action:  audit.Define("admin.infrastructure.control_store.migrate"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("control_store", ep.ID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		ev.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeGovernanceErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, ev)
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, res)
}

func (h Handlers) getKeyringStatus(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	gov, ok := h.requireGovernance(w, r)
	if !ok {
		return
	}
	st, err := gov.KeyringStatus(r.Context())
	if err != nil {
		h.writeGovernanceErr(w, r, err)
		return
	}
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, st)
}

func (h Handlers) rotateMasterKey(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()
	gov, ok := h.requireGovernance(w, r)
	if !ok {
		return
	}

	var body rotateKeyringRequest
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	res, err := gov.RotateMasterKey(r.Context(), strings.TrimSpace(body.NewKeyID), p.AccountID, strings.TrimSpace(body.ChangeNote))
	ev := audit.Event{
		Action:  audit.Define("admin.infrastructure.keyring.rotate"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("control_keyring", res.ActiveKeyID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		ev.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeGovernanceErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, ev)
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, res)
}

func (h Handlers) controlMigration(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()
	gov, ok := h.requireGovernance(w, r)
	if !ok {
		return
	}

	migrationID := strings.TrimSpace(r.PathValue("migrationId"))
	if !migrationIDRe.MatchString(migrationID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_migration", nil)
		return
	}
	var body controlMigrationRequest
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	st, err := gov.ControlMigration(r.Context(), migrationID, body.Action, body.ThrottleBytesPerSec, p.AccountID)
	ev := audit.Event{
		Action:  audit.Define("admin.infrastructure.migration.control"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("storage_migration", migrationID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeGovernanceErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, ev)
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, st)
}

func (h Handlers) getBackupPolicy(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	gov, ok := h.requireGovernance(w, r)
	if !ok {
		return
	}
	pol, err := gov.GetBackupPolicy(r.Context())
	if err != nil {
		h.writeGovernanceErr(w, r, err)
		return
	}
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, pol)
}

func (h Handlers) updateBackupPolicy(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()
	gov, ok := h.requireGovernance(w, r)
	if !ok {
		return
	}
	var body updateBackupPolicyRequest
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	pol, err := gov.UpdateBackupPolicy(r.Context(), body.Policy, p.AccountID, strings.TrimSpace(body.ChangeNote))
	ev := audit.Event{
		Action:  audit.Define("admin.infrastructure.backup.policy_update"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("backup_policy", "system.backup.policy"),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		ev.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeGovernanceErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, ev)
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, pol)
}

func (h Handlers) createBackup(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()
	gov, ok := h.requireGovernance(w, r)
	if !ok {
		return
	}
	var body storageport.BackupRequest
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	rec, err := gov.CreateBackup(r.Context(), body, p.AccountID)
	ev := audit.Event{
		Action:  audit.Define("admin.infrastructure.backup.create"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("panoramic_backup", rec.ID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		ev.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeGovernanceErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, ev)
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.Created(w, r, rec)
}

func (h Handlers) listBackups(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	gov, ok := h.requireGovernance(w, r)
	if !ok {
		return
	}
	limit, limitErr := parseMigrationLimit(r.URL.Query().Get("limit"))
	if limitErr != nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_pagination", nil, *limitErr)
		return
	}
	items, err := gov.ListBackups(r.Context(), limit)
	if err != nil {
		h.writeGovernanceErr(w, r, err)
		return
	}
	if items == nil {
		items = []storageport.BackupRecord{}
	}
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, items)
}

func (h Handlers) restoreBackup(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()
	gov, ok := h.requireGovernance(w, r)
	if !ok {
		return
	}
	backupID := strings.TrimSpace(r.PathValue("backupId"))
	if !migrationIDRe.MatchString(backupID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.backup_not_found", nil)
		return
	}
	rec, err := gov.RestoreBackup(r.Context(), backupID, p.AccountID)
	ev := audit.Event{
		Action:  audit.Define("admin.infrastructure.backup.restore"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("panoramic_backup", backupID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		ev.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, ev)
		if errors.Is(err, storageport.ErrStoreNotFound) {
			h.writeErr(w, r, http.StatusNotFound, "runtimeconfig.backup_not_found", nil)
			return
		}
		h.writeGovernanceErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, ev)
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, rec)
}

func (h Handlers) startClone(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()
	gov, ok := h.requireGovernance(w, r)
	if !ok {
		return
	}
	var body startCloneHTTPRequest
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.TargetEndpoint.ID) == "" {
		body.TargetEndpoint.ID = "clone_target"
	}
	ep, errs := validateEndpointInput(body.TargetEndpoint, "targetEndpoint.", false)
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_clone", nil, errs...)
		return
	}
	switch body.Mode {
	case "", storageport.CloneSkeleton, storageport.CloneSliced, storageport.CloneFull:
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_clone", nil)
		return
	}
	st, err := gov.StartClone(r.Context(), storageport.CloneRequest{
		Mode:                  body.Mode,
		SourceBackupID:        strings.TrimSpace(body.SourceBackupID),
		TargetEndpoint:        ep,
		SliceDays:             body.SliceDays,
		SamplePercent:         body.SamplePercent,
		SanitizePII:           body.SanitizePII,
		QuarantineSideEffects: body.QuarantineSideEffects,
		Note:                  strings.TrimSpace(body.Note),
	}, p.AccountID)
	ev := audit.Event{
		Action:  audit.Define("admin.infrastructure.clone.start"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("environment_clone", st.ID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeGovernanceErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, ev)
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.Created(w, r, st)
}

func (h Handlers) listClones(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	gov, ok := h.requireGovernance(w, r)
	if !ok {
		return
	}
	limit, limitErr := parseMigrationLimit(r.URL.Query().Get("limit"))
	if limitErr != nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_pagination", nil, *limitErr)
		return
	}
	items, err := gov.ListClones(r.Context(), limit)
	if err != nil {
		h.writeGovernanceErr(w, r, err)
		return
	}
	if items == nil {
		items = []storageport.CloneStatus{}
	}
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, items)
}

func (h Handlers) listExplorerCollections(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	gov, ok := h.requireGovernance(w, r)
	if !ok {
		return
	}
	items, err := gov.ListExplorerCollections(r.Context())
	if err != nil {
		h.writeGovernanceErr(w, r, err)
		return
	}
	if items == nil {
		items = []storageport.ExplorerCollectionSummary{}
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  audit.Define("admin.infrastructure.explorer.list_collections"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("data_explorer", "collections"),
		Outcome: audit.Succeeded,
	})
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, items)
}

func (h Handlers) queryExplorerRecords(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()
	gov, ok := h.requireGovernance(w, r)
	if !ok {
		return
	}
	var body storageport.ExplorerQueryRequest
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Collection) == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_explorer", nil)
		return
	}
	res, err := gov.QueryExplorerRecords(r.Context(), body)
	ev := audit.Event{
		Action:  audit.Define("admin.infrastructure.explorer.query"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("data_explorer_collection", strings.TrimSpace(body.Collection)),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		if errors.Is(err, storageport.ErrStoreNotFound) {
			h.writeErr(w, r, http.StatusNotFound, "runtimeconfig.store_not_found", nil)
			return
		}
		if errors.Is(err, storageport.ErrInvalidStorageState) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_explorer", nil)
			return
		}
		h.writeGovernanceErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, ev)
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, res)
}

func (h Handlers) writeGovernanceErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, storageport.ErrBootstrapStoreLock):
		h.writeErr(w, r, http.StatusForbidden, "runtimeconfig.bootstrap_store_locked", nil)
	case errors.Is(err, storageport.ErrClusterLocalStore):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.cluster_local_store_forbidden", nil)
	case errors.Is(err, storageport.ErrStoreInUse):
		h.writeErr(w, r, http.StatusConflict, "runtimeconfig.store_in_use", nil)
	case errors.Is(err, storageport.ErrStoreNotFound):
		h.writeErr(w, r, http.StatusNotFound, "runtimeconfig.store_not_found", nil)
	case errors.Is(err, storageport.ErrMigrationConflict), errors.Is(err, runtimecfg.ErrVersionConflict):
		h.writeErr(w, r, http.StatusConflict, "runtimeconfig.version_conflict", nil)
	case errors.Is(err, storageport.ErrInvalidStorageState), errors.Is(err, storageport.ErrEngineIncompatible):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil)
	default:
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
	}
}
