package httpapi

import (
	"cmp"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

const (
	defaultMigrationLimit = 50
	maxMigrationLimit     = 100
)

var (
	storeIDRe         = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,47}$`)
	driverNameRe      = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)
	migrationTargetRe = regexp.MustCompile(`^[a-z][a-z0-9._-]{0,127}$`)
	migrationIDRe     = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:-]{0,127}$`)
	uriCredsRe        = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)([^/\s@]+)@`)
)

type endpointInput struct {
	ID          string                 `json:"id,omitempty"`
	Driver      string                 `json:"driver"`
	Kind        storageport.EngineKind `json:"kind,omitempty"`
	Locality    storageport.Locality   `json:"locality,omitempty"`
	URI         string                 `json:"uri,omitempty"`
	Path        string                 `json:"path,omitempty"`
	Database    string                 `json:"database,omitempty"`
	Username    string                 `json:"username,omitempty"`
	Password    string                 `json:"password,omitempty"`
	TLSCA       string                 `json:"tlsCa,omitempty"`
	TLSCert     string                 `json:"tlsCert,omitempty"`
	TLSKey      string                 `json:"tlsKey,omitempty"`
	MaxPoolSize uint64                 `json:"maxPoolSize,omitempty"`
	Timeout     string                 `json:"timeout,omitempty"`
	Options     map[string]string      `json:"options,omitempty"`
}

type upsertStoreRequest struct {
	Endpoint        endpointInput `json:"endpoint"`
	ExpectedVersion *int64        `json:"expectedVersion,omitempty"`
	ChangeNote      string        `json:"changeNote,omitempty"`
}

type updateBindingsRequest struct {
	Bindings        storageport.Bindings `json:"bindings"`
	ForceNonEmpty   bool                 `json:"forceNonEmpty,omitempty"`
	ExpectedVersion *int64               `json:"expectedVersion,omitempty"`
	ChangeNote      string               `json:"changeNote,omitempty"`
}

type startMigrationRequest struct {
	ScopeKind           string `json:"scopeKind"`
	Target              string `json:"target"`
	TargetStoreID       string `json:"targetStoreId"`
	CopyOnly            bool   `json:"copyOnly,omitempty"`
	ShadowVerify        bool   `json:"shadowVerify,omitempty"`
	IncludeBlobs        bool   `json:"includeBlobs,omitempty"`
	ThrottleBytesPerSec int64  `json:"throttleBytesPerSec,omitempty"`
}

func (h Handlers) enrichTopologyView(view storageport.TopologyView) storageport.TopologyView {
	if h.Manager != nil && len(view.Slots) == 0 {
		if slots := h.Manager.SlotStatuses(); len(slots) > 0 {
			view.Slots = slots
		}
	}
	if view.Stores == nil {
		view.Stores = []storageport.StoreSummary{}
	}
	return view
}

func (h Handlers) requireManager(w http.ResponseWriter, r *http.Request) bool {
	if h.Manager == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.infrastructure_manager_unavailable", nil)
		return false
	}
	return true
}

func (h Handlers) probeStore(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()
	if !h.requireManager(w, r) {
		return
	}

	var body endpointInput
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	ep, fieldErrs := validateEndpointInput(body, "", false)
	if len(fieldErrs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil, fieldErrs...)
		return
	}

	res := h.Manager.ProbeEndpoint(r.Context(), ep)
	sanitized := sanitizeProbeResult(res, ep)
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, sanitized)
}

func (h Handlers) upsertStore(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()
	if !h.requireManager(w, r) {
		return
	}

	storeID := strings.TrimSpace(r.PathValue("storeId"))
	if !storeIDRe.MatchString(storeID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil, transport.FieldError{
			Field:   "storeId",
			Code:    "validation.invalid_format",
			Message: "storeId must match ^[a-z][a-z0-9_-]{1,47}$",
		})
		return
	}

	var body upsertStoreRequest
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	var fieldErrs []transport.FieldError
	if id := strings.TrimSpace(body.Endpoint.ID); id != "" && id != storeID {
		fieldErrs = append(fieldErrs, transport.FieldError{
			Field:   "endpoint.id",
			Code:    "validation.invalid_value",
			Message: "endpoint.id must match path storeId",
		})
	}
	ep, epErrs := validateEndpointInput(body.Endpoint, "endpoint.", true)
	fieldErrs = append(fieldErrs, epErrs...)
	ep.ID = storeID

	if body.ExpectedVersion != nil && *body.ExpectedVersion < 0 {
		fieldErrs = append(fieldErrs, transport.FieldError{
			Field:   "expectedVersion",
			Code:    "validation.out_of_range",
			Params:  map[string]any{"min": 0},
			Message: "expectedVersion must be non-negative",
		})
	}
	changeNote := strings.TrimSpace(body.ChangeNote)
	if utf8.RuneCountInString(changeNote) > maxNoteRunes {
		fieldErrs = append(fieldErrs, transport.FieldError{
			Field:   "changeNote",
			Code:    "validation.max_length",
			Params:  map[string]any{"max": maxNoteRunes},
			Message: "changeNote exceeds maximum length",
		})
	}
	if len(fieldErrs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil, fieldErrs...)
		return
	}

	view, err := h.Manager.UpsertEndpoint(r.Context(), ep, body.ExpectedVersion, p.AccountID, changeNote)
	ev := audit.Event{
		Action:  audit.Define("admin.infrastructure.store.upsert"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("storage_store", redactedAuditTarget(storeID, ep)),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		_ = audit.Emit(r.Context(), h.Audit, ev)
		transport.ReportResult(r.Context(), transport.Succeeded)
		h.Responder.OK(w, r, h.enrichTopologyView(view))
	case errors.Is(err, storageport.ErrBootstrapStoreLock):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusForbidden, "runtimeconfig.bootstrap_store_locked", nil)
	case errors.Is(err, storageport.ErrClusterLocalStore):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.cluster_local_store_forbidden", nil)
	case errors.Is(err, storageport.ErrInvalidStorageState), errors.Is(err, storageport.ErrEngineIncompatible):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil)
	case errors.Is(err, runtimecfg.ErrVersionConflict):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusConflict, "runtimeconfig.version_conflict", nil)
	default:
		ev.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, ev)
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
	}
}

func (h Handlers) deleteStore(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()
	if !h.requireManager(w, r) {
		return
	}

	storeID := strings.TrimSpace(r.PathValue("storeId"))
	if !storeIDRe.MatchString(storeID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil, transport.FieldError{
			Field:   "storeId",
			Code:    "validation.invalid_format",
			Message: "storeId must match ^[a-z][a-z0-9_-]{1,47}$",
		})
		return
	}

	var fieldErrs []transport.FieldError
	expectedVersion, verErr := parseOptionalExpectedVersion(r.URL.Query().Get("expectedVersion"))
	if verErr != nil {
		fieldErrs = append(fieldErrs, *verErr)
	}
	changeNote := strings.TrimSpace(r.URL.Query().Get("changeNote"))
	if utf8.RuneCountInString(changeNote) > maxNoteRunes {
		fieldErrs = append(fieldErrs, transport.FieldError{
			Field:   "changeNote",
			Code:    "validation.max_length",
			Params:  map[string]any{"max": maxNoteRunes},
			Message: "changeNote exceeds maximum length",
		})
	}
	if len(fieldErrs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil, fieldErrs...)
		return
	}

	view, err := h.Manager.DeleteEndpoint(r.Context(), storeID, expectedVersion, p.AccountID, changeNote)
	ev := audit.Event{
		Action:  audit.Define("admin.infrastructure.store.delete"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("storage_store", storeID),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		_ = audit.Emit(r.Context(), h.Audit, ev)
		transport.ReportResult(r.Context(), transport.Succeeded)
		h.Responder.OK(w, r, h.enrichTopologyView(view))
	case errors.Is(err, storageport.ErrBootstrapStoreLock):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusForbidden, "runtimeconfig.bootstrap_store_locked", nil)
	case errors.Is(err, storageport.ErrStoreInUse):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusConflict, "runtimeconfig.store_in_use", nil)
	case errors.Is(err, storageport.ErrStoreNotFound):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusNotFound, "runtimeconfig.store_not_found", nil)
	case errors.Is(err, runtimecfg.ErrVersionConflict):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusConflict, "runtimeconfig.version_conflict", nil)
	case errors.Is(err, storageport.ErrInvalidStorageState):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil)
	default:
		ev.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, ev)
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
	}
}

func (h Handlers) updateBindings(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()
	if !h.requireManager(w, r) {
		return
	}

	var body updateBindingsRequest
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	var fieldErrs []transport.FieldError
	bindings, bindErrs := normalizeBindings(body.Bindings)
	fieldErrs = append(fieldErrs, bindErrs...)
	if body.ExpectedVersion != nil && *body.ExpectedVersion < 0 {
		fieldErrs = append(fieldErrs, transport.FieldError{
			Field:   "expectedVersion",
			Code:    "validation.out_of_range",
			Params:  map[string]any{"min": 0},
			Message: "expectedVersion must be non-negative",
		})
	}
	changeNote := strings.TrimSpace(body.ChangeNote)
	if utf8.RuneCountInString(changeNote) > maxNoteRunes {
		fieldErrs = append(fieldErrs, transport.FieldError{
			Field:   "changeNote",
			Code:    "validation.max_length",
			Params:  map[string]any{"max": maxNoteRunes},
			Message: "changeNote exceeds maximum length",
		})
	}
	if len(fieldErrs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil, fieldErrs...)
		return
	}

	view, err := h.Manager.UpdateBindings(r.Context(), bindings, body.ForceNonEmpty, body.ExpectedVersion, p.AccountID, changeNote)
	ev := audit.Event{
		Action:  audit.Define("admin.infrastructure.bindings.update"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("storage_bindings", "topology"),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		_ = audit.Emit(r.Context(), h.Audit, ev)
		transport.ReportResult(r.Context(), transport.Succeeded)
		h.Responder.OK(w, r, h.enrichTopologyView(view))
	case errors.Is(err, storageport.ErrMigrationRequired):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusConflict, "runtimeconfig.migration_required", nil)
	case errors.Is(err, storageport.ErrBootstrapStoreLock):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusForbidden, "runtimeconfig.bootstrap_store_locked", nil)
	case errors.Is(err, storageport.ErrClusterLocalStore):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.cluster_local_store_forbidden", nil)
	case errors.Is(err, storageport.ErrStoreNotFound):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.store_not_found", nil)
	case errors.Is(err, storageport.ErrInvalidStorageState), errors.Is(err, storageport.ErrEngineIncompatible):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil)
	case errors.Is(err, runtimecfg.ErrVersionConflict):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusConflict, "runtimeconfig.version_conflict", nil)
	default:
		ev.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, ev)
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
	}
}

func (h Handlers) startMigration(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()
	if !h.requireManager(w, r) {
		return
	}

	var body startMigrationRequest
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	scopeKind := strings.TrimSpace(body.ScopeKind)
	target := strings.TrimSpace(body.Target)
	targetStoreID := strings.TrimSpace(body.TargetStoreID)

	var fieldErrs []transport.FieldError
	switch scopeKind {
	case "extension", "group", "role", "domain_blob":
	default:
		fieldErrs = append(fieldErrs, transport.FieldError{
			Field:   "scopeKind",
			Code:    "validation.invalid_enum",
			Params:  map[string]any{"allowed": []string{"extension", "group", "role", "domain_blob"}},
			Message: "scopeKind must be extension, group, role, or domain_blob",
		})
	}
	if !migrationTargetRe.MatchString(target) {
		fieldErrs = append(fieldErrs, transport.FieldError{
			Field:   "target",
			Code:    "validation.invalid_format",
			Message: "target must be a valid lowercase scope identifier",
		})
	}
	if !storeIDRe.MatchString(targetStoreID) {
		fieldErrs = append(fieldErrs, transport.FieldError{
			Field:   "targetStoreId",
			Code:    "validation.invalid_format",
			Message: "targetStoreId must match ^[a-z][a-z0-9_-]{1,47}$",
		})
	}
	if len(fieldErrs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_migration", nil, fieldErrs...)
		return
	}

	req := storageport.MigrationRequest{
		ScopeKind:           scopeKind,
		Target:              target,
		TargetStoreID:       targetStoreID,
		CopyOnly:            body.CopyOnly,
		ShadowVerify:        body.ShadowVerify,
		IncludeBlobs:        body.IncludeBlobs,
		ThrottleBytesPerSec: body.ThrottleBytesPerSec,
	}
	status, err := h.Manager.StartMigration(r.Context(), req, p.AccountID)
	ev := audit.Event{
		Action:  audit.Define("admin.infrastructure.migration.start"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("storage_migration", scopeKind+":"+target+"->"+targetStoreID),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		if status.ID != "" {
			ev.Object = audit.Ref("storage_migration", status.ID)
		}
		_ = audit.Emit(r.Context(), h.Audit, ev)
		transport.ReportResult(r.Context(), transport.Succeeded)
		h.Responder.OK(w, r, status)
	case errors.Is(err, storageport.ErrMigrationClusterUnsafe):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusConflict, "runtimeconfig.migration_cluster_unsafe", nil)
	case errors.Is(err, runtimecfg.ErrVersionConflict):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusConflict, "runtimeconfig.version_conflict", nil)
	case errors.Is(err, storageport.ErrMigrationConflict):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusConflict, "runtimeconfig.migration_conflict", nil)
	case errors.Is(err, storageport.ErrBootstrapStoreLock):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusForbidden, "runtimeconfig.bootstrap_store_locked", nil)
	case errors.Is(err, storageport.ErrClusterLocalStore):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.cluster_local_store_forbidden", nil)
	case errors.Is(err, storageport.ErrStoreNotFound):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.store_not_found", nil)
	case errors.Is(err, storageport.ErrInvalidStorageState), errors.Is(err, storageport.ErrEngineIncompatible), errors.Is(err, storageport.ErrSlotUnbound):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil)
	default:
		ev.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, ev)
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
	}
}

func (h Handlers) listMigrations(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.requireManager(w, r) {
		return
	}

	limit, limitErr := parseMigrationLimit(r.URL.Query().Get("limit"))
	if limitErr != nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_migration", nil, *limitErr)
		return
	}

	items, err := h.Manager.ListMigrations(r.Context(), limit)
	if err != nil {
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
		return
	}
	if items == nil {
		items = []storageport.MigrationStatus{}
	}
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, items)
}

func (h Handlers) getMigration(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.requireManager(w, r) {
		return
	}

	migrationID := strings.TrimSpace(r.PathValue("migrationId"))
	if !migrationIDRe.MatchString(migrationID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_migration", nil, transport.FieldError{
			Field:   "migrationId",
			Code:    "validation.invalid_format",
			Message: "migrationId format is invalid",
		})
		return
	}

	status, found, err := h.Manager.GetMigration(r.Context(), migrationID)
	switch {
	case errors.Is(err, storageport.ErrMigrationNotFound), err == nil && !found:
		h.writeErr(w, r, http.StatusNotFound, "runtimeconfig.migration_not_found", nil)
	case err != nil:
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
	default:
		transport.ReportResult(r.Context(), transport.Succeeded)
		h.Responder.OK(w, r, status)
	}
}

func validateEndpointInput(in endpointInput, fieldPrefix string, skipIDCheck bool) (storageport.Endpoint, []transport.FieldError) {
	var errs []transport.FieldError
	id := strings.TrimSpace(in.ID)
	if !skipIDCheck && id != "" && !storeIDRe.MatchString(id) {
		errs = append(errs, transport.FieldError{
			Field:   fieldPrefix + "id",
			Code:    "validation.invalid_format",
			Message: "id must match ^[a-z][a-z0-9_-]{1,47}$",
		})
	}

	driver := strings.ToLower(strings.TrimSpace(in.Driver))
	if driver == "" {
		errs = append(errs, transport.FieldError{
			Field:   fieldPrefix + "driver",
			Code:    "validation.required",
			Message: "driver is required",
		})
	} else if !driverNameRe.MatchString(driver) {
		errs = append(errs, transport.FieldError{
			Field:   fieldPrefix + "driver",
			Code:    "validation.invalid_format",
			Message: "driver must be a lowercase identifier",
		})
	}

	kind := storageport.EngineKind(strings.ToLower(strings.TrimSpace(string(in.Kind))))
	if kind != "" {
		switch kind {
		case storageport.KindRelational, storageport.KindDocument, storageport.KindBlob, storageport.KindEphemeral, storageport.KindSearch:
		default:
			errs = append(errs, transport.FieldError{
				Field:   fieldPrefix + "kind",
				Code:    "validation.invalid_enum",
				Params:  map[string]any{"allowed": []string{"relational", "document", "blob", "ephemeral", "search"}},
				Message: "unsupported storage engine kind",
			})
		}
	}

	locality := storageport.Locality(strings.ToLower(strings.TrimSpace(string(in.Locality))))
	if locality != "" {
		switch locality {
		case storageport.LocalityEmbeddedLocal, storageport.LocalityNetworkShared:
		default:
			errs = append(errs, transport.FieldError{
				Field:   fieldPrefix + "locality",
				Code:    "validation.invalid_enum",
				Params:  map[string]any{"allowed": []string{"embedded_local", "network_shared"}},
				Message: "unsupported storage locality",
			})
		}
	}

	uri := strings.TrimSpace(in.URI)
	pathVal := strings.TrimSpace(in.Path)
	var opts map[string]string
	if len(in.Options) > 0 {
		opts = make(map[string]string, len(in.Options))
		for k, v := range in.Options {
			tk := strings.TrimSpace(k)
			if tk == "" {
				errs = append(errs, transport.FieldError{
					Field:   fieldPrefix + "options",
					Code:    "validation.invalid_format",
					Message: "option keys must not be blank",
				})
				continue
			}
			opts[tk] = v
		}
	}

	if driver != "" && driver != "memory" && driver != "inmemory" && driver != "embedded" && uri == "" && pathVal == "" && len(opts) == 0 {
		errs = append(errs, transport.FieldError{
			Field:   fieldPrefix + "uri",
			Code:    "validation.required",
			Message: "uri or path is required for this driver",
		})
	}

	timeout := strings.TrimSpace(in.Timeout)
	if timeout != "" {
		d, err := time.ParseDuration(timeout)
		if err != nil || d <= 0 {
			errs = append(errs, transport.FieldError{
				Field:   fieldPrefix + "timeout",
				Code:    "validation.invalid_format",
				Message: "timeout must be a positive duration",
			})
		}
	}

	ep := storageport.Endpoint{
		ID:          id,
		Driver:      driver,
		Kind:        kind,
		Locality:    locality,
		URI:         uri,
		Path:        pathVal,
		Database:    strings.TrimSpace(in.Database),
		Username:    strings.TrimSpace(in.Username),
		Password:    in.Password,
		TLSCA:       strings.TrimSpace(in.TLSCA),
		TLSCert:     strings.TrimSpace(in.TLSCert),
		TLSKey:      strings.TrimSpace(in.TLSKey),
		MaxPoolSize: in.MaxPoolSize,
		Timeout:     timeout,
		Options:     opts,
	}
	return ep, errs
}

func normalizeBindings(in storageport.Bindings) (storageport.Bindings, []transport.FieldError) {
	var errs []transport.FieldError
	cleanMap := func(field string, src map[string]string) map[string]string {
		if len(src) == 0 {
			return nil
		}
		out := make(map[string]string, len(src))
		for k, v := range src {
			tk := strings.TrimSpace(k)
			if tk == "" {
				errs = append(errs, transport.FieldError{
					Field:   field,
					Code:    "validation.invalid_format",
					Message: "binding keys must not be blank",
				})
				continue
			}
			out[tk] = strings.TrimSpace(v)
		}
		return out
	}

	out := storageport.Bindings{
		Config:       strings.TrimSpace(in.Config),
		Audit:        strings.TrimSpace(in.Audit),
		Jobs:         strings.TrimSpace(in.Jobs),
		Blob:         strings.TrimSpace(in.Blob),
		Cache:        strings.TrimSpace(in.Cache),
		RateLimit:    strings.TrimSpace(in.RateLimit),
		PubSub:       strings.TrimSpace(in.PubSub),
		Search:       strings.TrimSpace(in.Search),
		Default:      strings.TrimSpace(in.Default),
		Groups:       cleanMap("bindings.groups", in.Groups),
		Extensions:   cleanMap("bindings.extensions", in.Extensions),
		DomainBlobs:  cleanMap("bindings.domainBlobs", in.DomainBlobs),
		DomainSearch: cleanMap("bindings.domainSearch", in.DomainSearch),
	}
	return out, errs
}

func parseOptionalExpectedVersion(raw string) (*int64, *transport.FieldError) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	v, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil {
		return nil, &transport.FieldError{
			Field:   "expectedVersion",
			Code:    "validation.invalid_integer",
			Message: "expectedVersion must be an integer",
		}
	}
	if v < 0 {
		return nil, &transport.FieldError{
			Field:   "expectedVersion",
			Code:    "validation.out_of_range",
			Params:  map[string]any{"min": 0},
			Message: "expectedVersion must be non-negative",
		}
	}
	return &v, nil
}

func parseMigrationLimit(raw string) (int, *transport.FieldError) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return defaultMigrationLimit, nil
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, &transport.FieldError{
			Field:   "limit",
			Code:    "validation.invalid_integer",
			Message: "limit must be an integer",
		}
	}
	if n < 1 || n > maxMigrationLimit {
		return 0, &transport.FieldError{
			Field:   "limit",
			Code:    "validation.out_of_range",
			Params:  map[string]any{"min": 1, "max": maxMigrationLimit},
			Message: "limit is out of range",
		}
	}
	return n, nil
}

func redactEndpointTarget(ep storageport.Endpoint) string {
	if ep.Path != "" {
		return ep.Path
	}
	if ep.URI == "" {
		return ep.Driver
	}
	u, err := url.Parse(ep.URI)
	if err != nil {
		return "<redacted>"
	}
	u.User = nil
	u.RawQuery = ""
	return u.String()
}

func redactedAuditTarget(storeID string, ep storageport.Endpoint) string {
	target := redactEndpointTarget(ep)
	if target == "" {
		return storeID
	}
	return storeID + "@" + target
}

func isSecretKeyName(key string) bool {
	return storageport.IsSensitiveStorageOptionKey(key)
}

func collectEndpointSecrets(ep storageport.Endpoint) []string {
	var raw []string
	add := func(s string) {
		if len(s) >= 2 && s != redactedMask && !slices.Contains(raw, s) {
			raw = append(raw, s)
		}
	}
	add(ep.Password)
	add(ep.TLSKey)
	if ep.URI != "" {
		if u, err := url.Parse(ep.URI); err == nil && u.User != nil {
			if pw, hasPw := u.User.Password(); hasPw {
				add(pw)
				add(url.QueryEscape(pw))
			}
			add(u.User.String())
		}
	}
	for k, v := range ep.Options {
		if isSecretKeyName(k) {
			add(v)
		}
	}
	slices.SortFunc(raw, func(a, b string) int {
		return cmp.Compare(len(b), len(a))
	})
	return raw
}

func scrubSecretText(text string, secrets []string) string {
	if text == "" {
		return ""
	}
	out := uriCredsRe.ReplaceAllString(text, "${1}"+redactedMask+"@")
	for _, s := range secrets {
		if strings.Contains(out, s) {
			out = strings.ReplaceAll(out, s, redactedMask)
		}
	}
	return out
}

func sanitizeProbeResult(res storageport.ProbeResult, ep storageport.Endpoint) storageport.ProbeResult {
	secrets := collectEndpointSecrets(ep)
	out := res
	out.Error = scrubSecretText(res.Error, secrets)
	out.Hint = scrubSecretText(res.Hint, secrets)
	if len(res.EffectiveOptions) > 0 {
		eff := make(map[string]string, len(res.EffectiveOptions))
		for k, v := range res.EffectiveOptions {
			if isSecretKeyName(k) && v != "" {
				eff[k] = redactedMask
			} else {
				eff[k] = scrubSecretText(v, secrets)
			}
		}
		out.EffectiveOptions = eff
	}
	if len(res.Details) > 0 {
		clean := make(map[string]string, len(res.Details))
		for k, v := range res.Details {
			if isSecretKeyName(k) && v != "" {
				clean[k] = redactedMask
			} else {
				clean[k] = scrubSecretText(v, secrets)
			}
		}
		out.Details = clean
	} else {
		out.Details = nil
	}
	return out
}
