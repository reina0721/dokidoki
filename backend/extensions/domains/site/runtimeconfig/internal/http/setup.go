package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

// SetupState structurally matches accounts.setup-state@1.
type SetupState interface {
	HasAnyAccount(context.Context) (bool, error)
}

type setupApplyTopologyRequest struct {
	Stores        []endpointInput      `json:"stores,omitempty"`
	Bindings      storageport.Bindings `json:"bindings"`
	ForceNonEmpty bool                 `json:"forceNonEmpty,omitempty"`
	ChangeNote    string               `json:"changeNote,omitempty"`
}

func (h Handlers) ensureUninitialized(w http.ResponseWriter, r *http.Request) bool {
	if h.SetupState == nil {
		h.writeErr(w, r, http.StatusConflict, "runtimeconfig.setup_already_initialized", nil)
		return false
	}
	initialized, err := h.SetupState.HasAnyAccount(r.Context())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
		return false
	}
	if initialized {
		h.writeErr(w, r, http.StatusConflict, "runtimeconfig.setup_already_initialized", nil)
		return false
	}
	return true
}

func (h Handlers) setupGetTopology(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.ensureUninitialized(w, r) {
		return
	}
	release, ok := h.admit(w, r, admission.Lookup, admission.Subject{})
	if !ok {
		return
	}
	defer release()

	resp := topologyResponseDTO{
		Cluster: h.Admin.ClusterStatus(),
	}
	if h.Manager != nil {
		view := h.enrichTopologyView(h.Manager.RedactedView())
		resp.Topology = &view
	} else if h.Topology != nil {
		view := h.Topology.RedactedView()
		resp.Topology = &view
	}
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, resp)
}

func (h Handlers) setupProbeStore(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !admission.AllowOrigin(r.Context(), h.Admission, admission.Register) {
		h.writeErr(w, r, http.StatusForbidden, "runtimeconfig.origin_denied", nil)
		return
	}
	if !h.ensureUninitialized(w, r) {
		return
	}
	release, ok := h.admit(w, r, admission.Register, admission.Subject{})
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

func (h Handlers) setupApplyTopology(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !admission.AllowOrigin(r.Context(), h.Admission, admission.Register) {
		h.writeErr(w, r, http.StatusForbidden, "runtimeconfig.origin_denied", nil)
		return
	}
	if !h.ensureUninitialized(w, r) {
		return
	}
	release, ok := h.admit(w, r, admission.Register, admission.Subject{})
	if !ok {
		return
	}
	defer release()
	if !h.requireManager(w, r) {
		return
	}

	var body setupApplyTopologyRequest
	if !h.Responder.Decode(w, r, &body) {
		return
	}

	// Validate all store endpoints before mutating anything.
	endpoints := make([]storageport.Endpoint, 0, len(body.Stores))
	var fieldErrs []transport.FieldError
	for idx, raw := range body.Stores {
		storeID := strings.TrimSpace(raw.ID)
		if !storeIDRe.MatchString(storeID) {
			fieldErrs = append(fieldErrs, transport.FieldError{
				Field:   "stores.id",
				Code:    "validation.invalid_format",
				Message: "store id must match ^[a-z][a-z0-9_-]{1,47}$",
			})
			continue
		}
		ep, epErrs := validateEndpointInput(raw, "stores.", true)
		if len(epErrs) > 0 {
			fieldErrs = append(fieldErrs, epErrs...)
			continue
		}
		ep.ID = storeID
		_ = idx
		endpoints = append(endpoints, ep)
	}
	if len(fieldErrs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil, fieldErrs...)
		return
	}

	note := strings.TrimSpace(body.ChangeNote)
	if note == "" {
		note = "first-run setup wizard topology"
	}

	var view storageport.TopologyView
	currentConfigID := strings.TrimSpace(h.Manager.RedactedView().Bindings.Config)
	targetConfigID := strings.TrimSpace(body.Bindings.Config)
	if targetConfigID == "" {
		targetConfigID = currentConfigID
	}

	// If First-Run Setup Wizard specifies a custom/remote Control DB endpoint, migrate ConfigStore
	// and write <DATA_DIR>/bootstrap.json before registering the remaining runtime slots.
	var migratedConfigID string
	for _, ep := range endpoints {
		if ep.ID != targetConfigID {
			continue
		}
		if gov := h.governance(); gov != nil {
			if _, err := gov.MigrateControlStore(r.Context(), storageport.ControlMigrationRequest{
				TargetEndpoint: ep,
				ChangeNote:     note,
			}, "setup-wizard"); err != nil {
				h.writeSetupTopologyErr(w, r, err)
				return
			}
			migratedConfigID = ep.ID
			view = h.Manager.RedactedView()
		}
		break
	}

	for _, ep := range endpoints {
		if ep.ID == migratedConfigID {
			continue
		}
		next, err := h.Manager.UpsertEndpoint(r.Context(), ep, nil, "setup-wizard", note)
		if err != nil {
			h.writeSetupTopologyErr(w, r, err)
			return
		}
		view = next
	}

	hasBindings := body.Bindings.Default != "" ||
		body.Bindings.Jobs != "" ||
		body.Bindings.Audit != "" ||
		body.Bindings.Cache != "" ||
		body.Bindings.RateLimit != "" ||
		body.Bindings.Blob != "" ||
		body.Bindings.PubSub != "" ||
		body.Bindings.Search != "" ||
		len(body.Bindings.Groups) > 0 ||
		len(body.Bindings.Extensions) > 0
	if hasBindings {
		// Merge partial role bindings with existing topology bindings so untouched roles stay valid.
		current := h.Manager.RedactedView().Bindings
		merged := current
		if body.Bindings.Default != "" {
			merged.Default = body.Bindings.Default
		}
		if body.Bindings.Jobs != "" {
			merged.Jobs = body.Bindings.Jobs
		}
		if body.Bindings.Audit != "" {
			merged.Audit = body.Bindings.Audit
		}
		if body.Bindings.Cache != "" {
			merged.Cache = body.Bindings.Cache
		}
		if body.Bindings.RateLimit != "" {
			merged.RateLimit = body.Bindings.RateLimit
		}
		if body.Bindings.Blob != "" {
			merged.Blob = body.Bindings.Blob
		}
		if body.Bindings.PubSub != "" {
			merged.PubSub = body.Bindings.PubSub
		}
		if body.Bindings.Search != "" {
			merged.Search = body.Bindings.Search
		}
		if len(body.Bindings.Groups) > 0 {
			merged.Groups = body.Bindings.Groups
		}
		if len(body.Bindings.Extensions) > 0 {
			merged.Extensions = body.Bindings.Extensions
		}
		next, err := h.Manager.UpdateBindings(r.Context(), merged, body.ForceNonEmpty, nil, "setup-wizard", note)
		if err != nil {
			h.writeSetupTopologyErr(w, r, err)
			return
		}
		view = next
	} else if len(endpoints) == 0 {
		view = h.Manager.RedactedView()
	}

	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  audit.Define("setup.infrastructure.topology.apply"),
		Object:  audit.Ref("storage_topology", "setup"),
		Outcome: audit.Succeeded,
	})
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, h.enrichTopologyView(view))
}

func (h Handlers) writeSetupTopologyErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, storageport.ErrBootstrapStoreLock):
		h.writeErr(w, r, http.StatusForbidden, "runtimeconfig.bootstrap_store_locked", nil)
	case errors.Is(err, storageport.ErrClusterLocalStore):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.cluster_local_store_forbidden", nil)
	case errors.Is(err, storageport.ErrMigrationRequired):
		h.writeErr(w, r, http.StatusConflict, "runtimeconfig.migration_required", nil)
	case errors.Is(err, storageport.ErrStoreNotFound):
		h.writeErr(w, r, http.StatusNotFound, "runtimeconfig.store_not_found", nil)
	case errors.Is(err, storageport.ErrInvalidStorageState), errors.Is(err, storageport.ErrEngineIncompatible):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_topology", nil)
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
	}
}
