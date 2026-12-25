// Package httpapi implements the pure Console HTTP management facade for domains.runtimeconfig.
package httpapi

import (
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/runtimeconfig/internal/locales"
)

const (
	PermConfigRead  = "admin.runtimeconfig.read"
	PermConfigWrite = "admin.runtimeconfig.write"
	PermFlagsRead   = "admin.featureflags.read"
	PermFlagsWrite  = "admin.featureflags.write"

	maxEvaluateKeys = 50
	maxNoteRunes    = 300
	maxDescRunes    = 500
	maxVariantRunes = 64
	redactedMask    = "********"
)

var (
	namespaceRe = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*){0,3}$`)
	flagKeyRe   = regexp.MustCompile(`^[a-z][a-z0-9_.-]{1,63}$`)
)

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireBearerOnly(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// Handlers binds all HTTP routes owned by domains.runtimeconfig.
type Handlers struct {
	Admin      runtimecfg.AdminStore
	Topology   storageport.Router
	Manager    storageport.Manager
	Governance storageport.GovernanceManager
	SetupState SetupState
	Guard      Guard
	Responder  transport.Responder
	Audit      audit.Recorder
	Admission  admission.Policy
	Clock      clock.Source
}

type namespaceViewDTO struct {
	Namespace  string                `json:"namespace"`
	Version    int64                 `json:"version"`
	Values     map[string]any        `json:"values"`
	Defaults   map[string]any        `json:"defaults"`
	Schema     runtimecfg.SchemaSpec `json:"schema"`
	UpdatedBy  string                `json:"updatedBy,omitempty"`
	ChangeNote string                `json:"changeNote,omitempty"`
	UpdatedAt  string                `json:"updatedAt,omitempty"`
}

type namespaceRevisionDTO struct {
	Namespace      string         `json:"namespace"`
	Version        int64          `json:"version"`
	Values         map[string]any `json:"values"`
	ActorAccountID string         `json:"actorAccountId,omitempty"`
	ChangeNote     string         `json:"changeNote,omitempty"`
	Action         string         `json:"action"`
	RestoredFrom   int64          `json:"restoredFrom,omitempty"`
	CreatedAt      string         `json:"createdAt"`
}

type putNamespaceRequest struct {
	ExpectedVersion *int64         `json:"expectedVersion,omitempty"`
	Values          map[string]any `json:"values"`
	ChangeNote      string         `json:"changeNote"`
}

type rollbackNamespaceRequest struct {
	TargetVersion int64  `json:"targetVersion"`
	ChangeNote    string `json:"changeNote"`
}

type topologyResponseDTO struct {
	Topology *storageport.TopologyView `json:"topology,omitempty"`
	Cluster  runtimecfg.ClusterStatus  `json:"cluster"`
}

type createFlagRequest struct {
	Key            string   `json:"key"`
	Description    string   `json:"description"`
	Enabled        bool     `json:"enabled"`
	KillSwitch     bool     `json:"killSwitch"`
	RolloutPercent int      `json:"rolloutPercent"`
	AllowRoles     []string `json:"allowRoles"`
	AllowUIDs      []int64  `json:"allowUids"`
	DenyUIDs       []int64  `json:"denyUids"`
	Variant        string   `json:"variant"`
	Reason         string   `json:"reason"`
}

type patchFlagRequest struct {
	Description    *string   `json:"description"`
	Enabled        *bool     `json:"enabled"`
	KillSwitch     *bool     `json:"killSwitch"`
	RolloutPercent *int      `json:"rolloutPercent"`
	AllowRoles     *[]string `json:"allowRoles"`
	AllowUIDs      *[]int64  `json:"allowUids"`
	DenyUIDs       *[]int64  `json:"denyUids"`
	Variant        *string   `json:"variant"`
	Reason         string    `json:"reason"`
}

type killSwitchRequest struct {
	Active bool   `json:"active"`
	Reason string `json:"reason"`
}

type flagDTO struct {
	Key            string   `json:"key"`
	Description    string   `json:"description,omitempty"`
	Enabled        bool     `json:"enabled"`
	KillSwitch     bool     `json:"killSwitch"`
	RolloutPercent int      `json:"rolloutPercent"`
	AllowRoles     []string `json:"allowRoles,omitempty"`
	AllowUIDs      []int64  `json:"allowUids,omitempty"`
	DenyUIDs       []int64  `json:"denyUids,omitempty"`
	Variant        string   `json:"variant,omitempty"`
	Version        int64    `json:"version"`
	UpdatedBy      string   `json:"updatedBy,omitempty"`
	CreatedAt      string   `json:"createdAt"`
	UpdatedAt      string   `json:"updatedAt"`
}

type evaluateFlagsPayload struct {
	Flags map[string]runtimecfg.FlagResult `json:"flags"`
}

// Register contributes all 20 Console runtime-config, dynamic infrastructure,
// and feature-flag HTTP routes.
func (h Handlers) Register(routes transport.Routes) error {
	defs := []transport.Route{
		{
			ID:             "GET /api/v1/admin/runtime-config/schemas",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/runtime-config/schemas",
			OperationOwner: "runtimeconfig",
			OperationName:  "GET /api/v1/admin/runtime-config/schemas",
			Permission:     PermConfigRead,
			Handle:         h.Guard.RequirePermission(PermConfigRead, h.listSchemas),
		},
		{
			ID:             "GET /api/v1/admin/runtime-config/topology",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/runtime-config/topology",
			OperationOwner: "runtimeconfig",
			OperationName:  "GET /api/v1/admin/runtime-config/topology",
			Permission:     PermConfigRead,
			Handle:         h.Guard.RequirePermission(PermConfigRead, h.getTopology),
		},
		{
			ID:             "POST /api/v1/admin/runtime-config/stores/probe",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/runtime-config/stores/probe",
			OperationOwner: "runtimeconfig",
			OperationName:  "POST /api/v1/admin/runtime-config/stores/probe",
			Permission:     PermConfigWrite,
			Handle:         h.Guard.RequireBearerOnly(PermConfigWrite, h.probeStore),
		},
		{
			ID:             "PUT /api/v1/admin/runtime-config/stores/{storeId}",
			Method:         http.MethodPut,
			Path:           "/api/v1/admin/runtime-config/stores/{storeId}",
			OperationOwner: "runtimeconfig",
			OperationName:  "PUT /api/v1/admin/runtime-config/stores/{storeId}",
			Permission:     PermConfigWrite,
			Handle:         h.Guard.RequireBearerOnly(PermConfigWrite, h.upsertStore),
		},
		{
			ID:             "DELETE /api/v1/admin/runtime-config/stores/{storeId}",
			Method:         http.MethodDelete,
			Path:           "/api/v1/admin/runtime-config/stores/{storeId}",
			OperationOwner: "runtimeconfig",
			OperationName:  "DELETE /api/v1/admin/runtime-config/stores/{storeId}",
			Permission:     PermConfigWrite,
			Handle:         h.Guard.RequireBearerOnly(PermConfigWrite, h.deleteStore),
		},
		{
			ID:             "POST /api/v1/admin/runtime-config/stores/{storeId}/cordon",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/runtime-config/stores/{storeId}/cordon",
			OperationOwner: "runtimeconfig",
			OperationName:  "POST /api/v1/admin/runtime-config/stores/{storeId}/cordon",
			Permission:     PermConfigWrite,
			Handle:         h.Guard.RequireBearerOnly(PermConfigWrite, h.cordonStore),
		},
		{
			ID:             "PUT /api/v1/admin/runtime-config/pools/{poolId}",
			Method:         http.MethodPut,
			Path:           "/api/v1/admin/runtime-config/pools/{poolId}",
			OperationOwner: "runtimeconfig",
			OperationName:  "PUT /api/v1/admin/runtime-config/pools/{poolId}",
			Permission:     PermConfigWrite,
			Handle:         h.Guard.RequireBearerOnly(PermConfigWrite, h.upsertPool),
		},
		{
			ID:             "DELETE /api/v1/admin/runtime-config/pools/{poolId}",
			Method:         http.MethodDelete,
			Path:           "/api/v1/admin/runtime-config/pools/{poolId}",
			OperationOwner: "runtimeconfig",
			OperationName:  "DELETE /api/v1/admin/runtime-config/pools/{poolId}",
			Permission:     PermConfigWrite,
			Handle:         h.Guard.RequireBearerOnly(PermConfigWrite, h.deletePool),
		},
		{
			ID:             "PUT /api/v1/admin/runtime-config/bindings",
			Method:         http.MethodPut,
			Path:           "/api/v1/admin/runtime-config/bindings",
			OperationOwner: "runtimeconfig",
			OperationName:  "PUT /api/v1/admin/runtime-config/bindings",
			Permission:     PermConfigWrite,
			Handle:         h.Guard.RequireBearerOnly(PermConfigWrite, h.updateBindings),
		},
		{
			ID:             "POST /api/v1/admin/runtime-config/control-store/migrate",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/runtime-config/control-store/migrate",
			OperationOwner: "runtimeconfig",
			OperationName:  "POST /api/v1/admin/runtime-config/control-store/migrate",
			Permission:     PermConfigWrite,
			Handle:         h.Guard.RequireBearerOnly(PermConfigWrite, h.migrateControlStore),
		},
		{
			ID:             "GET /api/v1/admin/runtime-config/keyring",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/runtime-config/keyring",
			OperationOwner: "runtimeconfig",
			OperationName:  "GET /api/v1/admin/runtime-config/keyring",
			Permission:     PermConfigRead,
			Handle:         h.Guard.RequirePermission(PermConfigRead, h.getKeyringStatus),
		},
		{
			ID:             "POST /api/v1/admin/runtime-config/keyring/rotate",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/runtime-config/keyring/rotate",
			OperationOwner: "runtimeconfig",
			OperationName:  "POST /api/v1/admin/runtime-config/keyring/rotate",
			Permission:     PermConfigWrite,
			Handle:         h.Guard.RequireBearerOnly(PermConfigWrite, h.rotateMasterKey),
		},
		{
			ID:             "POST /api/v1/admin/runtime-config/migrations",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/runtime-config/migrations",
			OperationOwner: "runtimeconfig",
			OperationName:  "POST /api/v1/admin/runtime-config/migrations",
			Permission:     PermConfigWrite,
			Handle:         h.Guard.RequireBearerOnly(PermConfigWrite, h.startMigration),
		},
		{
			ID:             "GET /api/v1/admin/runtime-config/migrations",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/runtime-config/migrations",
			OperationOwner: "runtimeconfig",
			OperationName:  "GET /api/v1/admin/runtime-config/migrations",
			Permission:     PermConfigRead,
			Handle:         h.Guard.RequirePermission(PermConfigRead, h.listMigrations),
		},
		{
			ID:             "GET /api/v1/admin/runtime-config/migrations/{migrationId}",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/runtime-config/migrations/{migrationId}",
			OperationOwner: "runtimeconfig",
			OperationName:  "GET /api/v1/admin/runtime-config/migrations/{migrationId}",
			Permission:     PermConfigRead,
			Handle:         h.Guard.RequirePermission(PermConfigRead, h.getMigration),
		},
		{
			ID:             "POST /api/v1/admin/runtime-config/migrations/{migrationId}/control",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/runtime-config/migrations/{migrationId}/control",
			OperationOwner: "runtimeconfig",
			OperationName:  "POST /api/v1/admin/runtime-config/migrations/{migrationId}/control",
			Permission:     PermConfigWrite,
			Handle:         h.Guard.RequireBearerOnly(PermConfigWrite, h.controlMigration),
		},
		{
			ID:             "GET /api/v1/admin/runtime-config/backups/policy",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/runtime-config/backups/policy",
			OperationOwner: "runtimeconfig",
			OperationName:  "GET /api/v1/admin/runtime-config/backups/policy",
			Permission:     PermConfigRead,
			Handle:         h.Guard.RequirePermission(PermConfigRead, h.getBackupPolicy),
		},
		{
			ID:             "PUT /api/v1/admin/runtime-config/backups/policy",
			Method:         http.MethodPut,
			Path:           "/api/v1/admin/runtime-config/backups/policy",
			OperationOwner: "runtimeconfig",
			OperationName:  "PUT /api/v1/admin/runtime-config/backups/policy",
			Permission:     PermConfigWrite,
			Handle:         h.Guard.RequireBearerOnly(PermConfigWrite, h.updateBackupPolicy),
		},
		{
			ID:             "POST /api/v1/admin/runtime-config/backups",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/runtime-config/backups",
			OperationOwner: "runtimeconfig",
			OperationName:  "POST /api/v1/admin/runtime-config/backups",
			Permission:     PermConfigWrite,
			Handle:         h.Guard.RequireBearerOnly(PermConfigWrite, h.createBackup),
		},
		{
			ID:             "GET /api/v1/admin/runtime-config/backups",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/runtime-config/backups",
			OperationOwner: "runtimeconfig",
			OperationName:  "GET /api/v1/admin/runtime-config/backups",
			Permission:     PermConfigRead,
			Handle:         h.Guard.RequirePermission(PermConfigRead, h.listBackups),
		},
		{
			ID:             "POST /api/v1/admin/runtime-config/backups/{backupId}/restore",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/runtime-config/backups/{backupId}/restore",
			OperationOwner: "runtimeconfig",
			OperationName:  "POST /api/v1/admin/runtime-config/backups/{backupId}/restore",
			Permission:     PermConfigWrite,
			Handle:         h.Guard.RequireBearerOnly(PermConfigWrite, h.restoreBackup),
		},
		{
			ID:             "POST /api/v1/admin/runtime-config/clones",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/runtime-config/clones",
			OperationOwner: "runtimeconfig",
			OperationName:  "POST /api/v1/admin/runtime-config/clones",
			Permission:     PermConfigWrite,
			Handle:         h.Guard.RequireBearerOnly(PermConfigWrite, h.startClone),
		},
		{
			ID:             "GET /api/v1/admin/runtime-config/clones",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/runtime-config/clones",
			OperationOwner: "runtimeconfig",
			OperationName:  "GET /api/v1/admin/runtime-config/clones",
			Permission:     PermConfigRead,
			Handle:         h.Guard.RequirePermission(PermConfigRead, h.listClones),
		},
		{
			ID:             "GET /api/v1/admin/runtime-config/explorer/collections",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/runtime-config/explorer/collections",
			OperationOwner: "runtimeconfig",
			OperationName:  "GET /api/v1/admin/runtime-config/explorer/collections",
			Permission:     PermConfigRead,
			Handle:         h.Guard.RequireBearerOnly(PermConfigRead, h.listExplorerCollections),
		},
		{
			ID:             "POST /api/v1/admin/runtime-config/explorer/query",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/runtime-config/explorer/query",
			OperationOwner: "runtimeconfig",
			OperationName:  "POST /api/v1/admin/runtime-config/explorer/query",
			Permission:     PermConfigRead,
			Handle:         h.Guard.RequireBearerOnly(PermConfigRead, h.queryExplorerRecords),
		},
		{
			ID:             "POST /api/v1/admin/runtime-config/reload",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/runtime-config/reload",
			OperationOwner: "runtimeconfig",
			OperationName:  "POST /api/v1/admin/runtime-config/reload",
			Permission:     PermConfigWrite,
			Handle:         h.Guard.RequirePermission(PermConfigWrite, h.reloadCluster),
		},
		{
			ID:             "GET /api/v1/admin/runtime-config/{namespace}",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/runtime-config/{namespace}",
			OperationOwner: "runtimeconfig",
			OperationName:  "GET /api/v1/admin/runtime-config/{namespace}",
			Permission:     PermConfigRead,
			Handle:         h.Guard.RequirePermission(PermConfigRead, h.getNamespace),
		},
		{
			ID:             "PUT /api/v1/admin/runtime-config/{namespace}",
			Method:         http.MethodPut,
			Path:           "/api/v1/admin/runtime-config/{namespace}",
			OperationOwner: "runtimeconfig",
			OperationName:  "PUT /api/v1/admin/runtime-config/{namespace}",
			Permission:     PermConfigWrite,
			Handle:         h.Guard.RequireBearerOnly(PermConfigWrite, h.putNamespace),
		},
		{
			ID:             "GET /api/v1/admin/runtime-config/{namespace}/revisions",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/runtime-config/{namespace}/revisions",
			OperationOwner: "runtimeconfig",
			OperationName:  "GET /api/v1/admin/runtime-config/{namespace}/revisions",
			Permission:     PermConfigRead,
			Handle:         h.Guard.RequirePermission(PermConfigRead, h.listRevisions),
		},
		{
			ID:             "POST /api/v1/admin/runtime-config/{namespace}/rollback",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/runtime-config/{namespace}/rollback",
			OperationOwner: "runtimeconfig",
			OperationName:  "POST /api/v1/admin/runtime-config/{namespace}/rollback",
			Permission:     PermConfigWrite,
			Handle:         h.Guard.RequireBearerOnly(PermConfigWrite, h.rollbackNamespace),
		},
		{
			ID:             "GET /api/v1/admin/feature-flags",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/feature-flags",
			OperationOwner: "runtimeconfig",
			OperationName:  "GET /api/v1/admin/feature-flags",
			Permission:     PermFlagsRead,
			Handle:         h.Guard.RequirePermission(PermFlagsRead, h.listFlags),
		},
		{
			ID:             "POST /api/v1/admin/feature-flags",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/feature-flags",
			OperationOwner: "runtimeconfig",
			OperationName:  "POST /api/v1/admin/feature-flags",
			Permission:     PermFlagsWrite,
			Handle:         h.Guard.RequirePermission(PermFlagsWrite, h.createFlag),
		},
		{
			ID:             "PATCH /api/v1/admin/feature-flags/{key}",
			Method:         http.MethodPatch,
			Path:           "/api/v1/admin/feature-flags/{key}",
			OperationOwner: "runtimeconfig",
			OperationName:  "PATCH /api/v1/admin/feature-flags/{key}",
			Permission:     PermFlagsWrite,
			Handle:         h.Guard.RequirePermission(PermFlagsWrite, h.patchFlag),
		},
		{
			ID:             "DELETE /api/v1/admin/feature-flags/{key}",
			Method:         http.MethodDelete,
			Path:           "/api/v1/admin/feature-flags/{key}",
			OperationOwner: "runtimeconfig",
			OperationName:  "DELETE /api/v1/admin/feature-flags/{key}",
			Permission:     PermFlagsWrite,
			Handle:         h.Guard.RequirePermission(PermFlagsWrite, h.deleteFlag),
		},
		{
			ID:             "POST /api/v1/admin/feature-flags/{key}/kill-switch",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/feature-flags/{key}/kill-switch",
			OperationOwner: "runtimeconfig",
			OperationName:  "POST /api/v1/admin/feature-flags/{key}/kill-switch",
			Permission:     PermFlagsWrite,
			Handle:         h.Guard.RequirePermission(PermFlagsWrite, h.setKillSwitch),
		},
		{
			ID:             "GET /api/v1/feature-flags/evaluate",
			Method:         http.MethodGet,
			Path:           "/api/v1/feature-flags/evaluate",
			OperationOwner: "runtimeconfig",
			OperationName:  "GET /api/v1/feature-flags/evaluate",
			Handle:         h.Guard.Optional(h.evaluateFlags),
		},
		{
			ID:             "GET /api/v1/setup/topology",
			Method:         http.MethodGet,
			Path:           "/api/v1/setup/topology",
			OperationOwner: "runtimeconfig",
			OperationName:  "GET /api/v1/setup/topology",
			Handle:         http.HandlerFunc(h.setupGetTopology),
		},
		{
			ID:             "POST /api/v1/setup/probe",
			Method:         http.MethodPost,
			Path:           "/api/v1/setup/probe",
			OperationOwner: "runtimeconfig",
			OperationName:  "POST /api/v1/setup/probe",
			Handle:         http.HandlerFunc(h.setupProbeStore),
		},
		{
			ID:             "POST /api/v1/setup/topology",
			Method:         http.MethodPost,
			Path:           "/api/v1/setup/topology",
			OperationOwner: "runtimeconfig",
			OperationName:  "POST /api/v1/setup/topology",
			Handle:         http.HandlerFunc(h.setupApplyTopology),
		},
	}

	for _, rt := range defs {
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, params map[string]any, details ...transport.FieldError) {
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, params, details...)
}

func (h Handlers) admit(w http.ResponseWriter, r *http.Request, class admission.Class, subject admission.Subject) (func(), bool) {
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, class, subject)
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "runtimeconfig.rate_limited", nil)
		return nil, false
	}
	return release, true
}

func (h Handlers) listSchemas(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	list := h.Admin.ListSchemas()
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, list)
}

func (h Handlers) getTopology(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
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

func (h Handlers) reloadCluster(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()

	status, err := h.Admin.Reload(r.Context())
	ev := audit.Event{
		Action:  audit.Define("runtimeconfig.cluster.reload"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("runtimeconfig_cluster", status.StoreID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		ev.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, ev)
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, ev)
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, status)
}

func (h Handlers) getNamespace(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ns := strings.TrimSpace(r.PathValue("namespace"))
	if !namespaceRe.MatchString(ns) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_namespace", nil)
		return
	}
	spec, ok := h.Admin.LookupSchema(ns)
	if !ok {
		h.writeErr(w, r, http.StatusNotFound, "runtimeconfig.namespace_not_found", nil)
		return
	}
	rec, found, err := h.Admin.GetNamespace(r.Context(), ns)
	if err != nil {
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
		return
	}
	defaults := defaultValues(spec)
	effective := runtimecfg.CloneValues(defaults)
	if found {
		for k, v := range rec.Values {
			effective[k] = v
		}
	}
	view := namespaceViewDTO{
		Namespace:  ns,
		Version:    rec.Version,
		Values:     redactSensitive(spec, effective),
		Defaults:   redactSensitive(spec, defaults),
		Schema:     spec,
		UpdatedBy:  rec.UpdatedBy,
		ChangeNote: rec.ChangeNote,
	}
	if rec.UpdatedAtMilli > 0 {
		view.UpdatedAt = time.UnixMilli(rec.UpdatedAtMilli).UTC().Format(time.RFC3339)
	}
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, view)
}

func (h Handlers) putNamespace(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()

	ns := strings.TrimSpace(r.PathValue("namespace"))
	if !namespaceRe.MatchString(ns) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_namespace", nil)
		return
	}
	if ns == "system.topology" {
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{Action: audit.Define("runtimeconfig.namespace.update"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("runtimeconfig_namespace", ns), Outcome: audit.Denied})
		h.writeErr(w, r, http.StatusConflict, "runtimeconfig.topology_managed", nil)
		return
	}
	spec, foundSpec := h.Admin.LookupSchema(ns)
	if !foundSpec {
		h.writeErr(w, r, http.StatusNotFound, "runtimeconfig.namespace_not_found", nil)
		return
	}
	var body putNamespaceRequest
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	if utf8.RuneCountInString(strings.TrimSpace(body.ChangeNote)) > maxNoteRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_values", nil, transport.FieldError{
			Field:   "changeNote",
			Code:    "validation.max_length",
			Params:  map[string]any{"max": maxNoteRunes},
			Message: "changeNote exceeds maximum length",
		})
		return
	}

	saved, err := h.Admin.PutNamespace(r.Context(), ns, body.Values, runtimecfg.PutNamespaceOptions{
		ExpectedVersion: body.ExpectedVersion,
		ActorAccountID:  p.AccountID,
		ChangeNote:      body.ChangeNote,
	})
	ev := audit.Event{
		Action:  audit.Define("runtimeconfig.namespace.update"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("runtimeconfig_namespace", ns),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		var valErr *runtimecfg.ValidationError
		switch {
		case errors.As(err, &valErr):
			ev.Outcome = audit.Denied
			_ = audit.Emit(r.Context(), h.Audit, ev)
			h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_values", nil, toFieldErrors(valErr.Issues)...)
		case errors.Is(err, runtimecfg.ErrFieldLockedLocal):
			ev.Outcome = audit.Denied
			_ = audit.Emit(r.Context(), h.Audit, ev)
			h.writeErr(w, r, http.StatusConflict, "runtimeconfig.field_locked_local", nil)
		case errors.Is(err, runtimecfg.ErrVersionConflict):
			ev.Outcome = audit.Denied
			_ = audit.Emit(r.Context(), h.Audit, ev)
			h.writeErr(w, r, http.StatusConflict, "runtimeconfig.version_conflict", nil)
		case errors.Is(err, runtimecfg.ErrNotFound):
			ev.Outcome = audit.Denied
			_ = audit.Emit(r.Context(), h.Audit, ev)
			h.writeErr(w, r, http.StatusNotFound, "runtimeconfig.namespace_not_found", nil)
		default:
			ev.Outcome = audit.WriteFailure(err)
			_ = audit.Emit(r.Context(), h.Audit, ev)
			transport.ReportResult(r.Context(), transport.Failure(err))
			h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
		}
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, ev)

	defaults := defaultValues(spec)
	effective := runtimecfg.CloneValues(defaults)
	for k, v := range saved.Values {
		effective[k] = v
	}
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, namespaceViewDTO{
		Namespace:  ns,
		Version:    saved.Version,
		Values:     redactSensitive(spec, effective),
		Defaults:   redactSensitive(spec, defaults),
		Schema:     spec,
		UpdatedBy:  saved.UpdatedBy,
		ChangeNote: saved.ChangeNote,
		UpdatedAt:  time.UnixMilli(saved.UpdatedAtMilli).UTC().Format(time.RFC3339),
	})
}

func (h Handlers) listRevisions(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ns := strings.TrimSpace(r.PathValue("namespace"))
	if !namespaceRe.MatchString(ns) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_namespace", nil)
		return
	}
	spec, foundSpec := h.Admin.LookupSchema(ns)
	if !foundSpec {
		h.writeErr(w, r, http.StatusNotFound, "runtimeconfig.namespace_not_found", nil)
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_pagination", nil, errs...)
		return
	}
	rows, total, err := h.Admin.ListNamespaceRevisions(r.Context(), ns, pg.Page, pg.PageSize)
	if err != nil {
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
		return
	}
	items := make([]namespaceRevisionDTO, 0, len(rows))
	for _, rev := range rows {
		items = append(items, namespaceRevisionDTO{
			Namespace:      rev.Namespace,
			Version:        rev.Version,
			Values:         redactSensitive(spec, rev.Values),
			ActorAccountID: rev.ActorAccountID,
			ChangeNote:     rev.ChangeNote,
			Action:         rev.Action,
			RestoredFrom:   rev.RestoredFrom,
			CreatedAt:      time.UnixMilli(rev.CreatedAtMilli).UTC().Format(time.RFC3339),
		})
	}
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}

func (h Handlers) rollbackNamespace(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()

	ns := strings.TrimSpace(r.PathValue("namespace"))
	if !namespaceRe.MatchString(ns) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_namespace", nil)
		return
	}
	if ns == "system.topology" {
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{Action: audit.Define("runtimeconfig.namespace.rollback"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("runtimeconfig_namespace", ns), Outcome: audit.Denied})
		h.writeErr(w, r, http.StatusConflict, "runtimeconfig.topology_managed", nil)
		return
	}
	spec, foundSpec := h.Admin.LookupSchema(ns)
	if !foundSpec {
		h.writeErr(w, r, http.StatusNotFound, "runtimeconfig.namespace_not_found", nil)
		return
	}
	var body rollbackNamespaceRequest
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	if body.TargetVersion < 1 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_rollback", nil, transport.FieldError{
			Field:   "targetVersion",
			Code:    "validation.out_of_range",
			Params:  map[string]any{"min": 1},
			Message: "targetVersion must be at least 1",
		})
		return
	}
	saved, err := h.Admin.RollbackNamespace(r.Context(), ns, body.TargetVersion, p.AccountID, body.ChangeNote)
	ev := audit.Event{
		Action:  audit.Define("runtimeconfig.namespace.rollback"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("runtimeconfig_namespace", ns),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		_ = audit.Emit(r.Context(), h.Audit, ev)
		defaults := defaultValues(spec)
		effective := runtimecfg.CloneValues(defaults)
		for k, v := range saved.Values {
			effective[k] = v
		}
		transport.ReportResult(r.Context(), transport.Succeeded)
		h.Responder.OK(w, r, namespaceViewDTO{
			Namespace:  ns,
			Version:    saved.Version,
			Values:     redactSensitive(spec, effective),
			Defaults:   redactSensitive(spec, defaults),
			Schema:     spec,
			UpdatedBy:  saved.UpdatedBy,
			ChangeNote: saved.ChangeNote,
			UpdatedAt:  time.UnixMilli(saved.UpdatedAtMilli).UTC().Format(time.RFC3339),
		})
	case errors.Is(err, runtimecfg.ErrRevisionNotFound):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusNotFound, "runtimeconfig.revision_not_found", nil)
	default:
		ev.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, ev)
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
	}
}

func (h Handlers) listFlags(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_pagination", nil, errs...)
		return
	}
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	var (
		rows  []runtimecfg.FeatureFlag
		total int64
		err   error
	)
	if q == "" {
		rows, total, err = h.Admin.ListFlags(r.Context(), pg.Page, pg.PageSize)
		if err != nil {
			transport.ReportResult(r.Context(), transport.Failure(err))
			h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
			return
		}
	} else {
		var matched []runtimecfg.FeatureFlag
		const scanPageSize = 100
		for scanPage := 1; scanPage <= 10; scanPage++ {
			batch, batchTotal, scanErr := h.Admin.ListFlags(r.Context(), scanPage, scanPageSize)
			if scanErr != nil {
				transport.ReportResult(r.Context(), transport.Failure(scanErr))
				h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
				return
			}
			for _, f := range batch {
				if strings.Contains(strings.ToLower(f.Key), q) ||
					strings.Contains(strings.ToLower(f.Description), q) ||
					strings.Contains(strings.ToLower(f.Variant), q) {
					matched = append(matched, f)
				}
			}
			if int64(scanPage*scanPageSize) >= batchTotal || len(batch) < scanPageSize {
				break
			}
		}
		total = int64(len(matched))
		start := (pg.Page - 1) * pg.PageSize
		if start < len(matched) {
			end := min(start+pg.PageSize, len(matched))
			rows = matched[start:end]
		}
	}
	items := make([]flagDTO, 0, len(rows))
	for _, f := range rows {
		items = append(items, projectFlag(f))
	}
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}

func (h Handlers) createFlag(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()

	var body createFlagRequest
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	key := strings.TrimSpace(body.Key)
	if errs := validateFlagFields(key, body.RolloutPercent, body.Description, body.Variant); len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_flag", nil, errs...)
		return
	}

	flag, err := h.Admin.CreateFlag(r.Context(), runtimecfg.CreateFlagInput{
		Key:            key,
		Description:    body.Description,
		Enabled:        body.Enabled,
		KillSwitch:     body.KillSwitch,
		RolloutPercent: body.RolloutPercent,
		AllowRoles:     body.AllowRoles,
		AllowUIDs:      body.AllowUIDs,
		DenyUIDs:       body.DenyUIDs,
		Variant:        body.Variant,
		ActorAccountID: p.AccountID,
		Reason:         body.Reason,
	})
	ev := audit.Event{
		Action:  audit.Define("runtimeconfig.flag.create"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("feature_flag", key),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		_ = audit.Emit(r.Context(), h.Audit, ev)
		transport.ReportResult(r.Context(), transport.Succeeded)
		h.Responder.Created(w, r, projectFlag(flag))
	case errors.Is(err, runtimecfg.ErrAlreadyExists):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusConflict, "runtimeconfig.flag_already_exists", nil)
	case errors.Is(err, runtimecfg.ErrInvalidInput):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_flag", nil)
	default:
		ev.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, ev)
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
	}
}

func (h Handlers) patchFlag(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()

	key := strings.TrimSpace(r.PathValue("key"))
	if !flagKeyRe.MatchString(key) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_flag", nil)
		return
	}
	var body patchFlagRequest
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	if body.RolloutPercent != nil && (*body.RolloutPercent < 0 || *body.RolloutPercent > 100) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_flag", nil, transport.FieldError{
			Field:   "rolloutPercent",
			Code:    "validation.out_of_range",
			Params:  map[string]any{"min": 0, "max": 100},
			Message: "rolloutPercent must be between 0 and 100",
		})
		return
	}
	if body.Description != nil && utf8.RuneCountInString(strings.TrimSpace(*body.Description)) > maxDescRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_flag", nil, transport.FieldError{
			Field:   "description",
			Code:    "validation.max_length",
			Params:  map[string]any{"max": maxDescRunes},
			Message: "description exceeds maximum length",
		})
		return
	}
	if body.Variant != nil && utf8.RuneCountInString(strings.TrimSpace(*body.Variant)) > maxVariantRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_flag", nil, transport.FieldError{
			Field:   "variant",
			Code:    "validation.max_length",
			Params:  map[string]any{"max": maxVariantRunes},
			Message: "variant exceeds maximum length",
		})
		return
	}

	updated, err := h.Admin.UpdateFlag(r.Context(), key, runtimecfg.PatchFlagInput{
		Description:    body.Description,
		Enabled:        body.Enabled,
		KillSwitch:     body.KillSwitch,
		RolloutPercent: body.RolloutPercent,
		AllowRoles:     body.AllowRoles,
		AllowUIDs:      body.AllowUIDs,
		DenyUIDs:       body.DenyUIDs,
		Variant:        body.Variant,
		ActorAccountID: p.AccountID,
		Reason:         body.Reason,
	})
	ev := audit.Event{
		Action:  audit.Define("runtimeconfig.flag.update"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("feature_flag", key),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		_ = audit.Emit(r.Context(), h.Audit, ev)
		transport.ReportResult(r.Context(), transport.Succeeded)
		h.Responder.OK(w, r, projectFlag(updated))
	case errors.Is(err, runtimecfg.ErrNotFound):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusNotFound, "runtimeconfig.flag_not_found", nil)
	case errors.Is(err, runtimecfg.ErrInvalidInput):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_flag", nil)
	default:
		ev.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, ev)
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
	}
}

func (h Handlers) deleteFlag(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()

	key := strings.TrimSpace(r.PathValue("key"))
	if !flagKeyRe.MatchString(key) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_flag", nil)
		return
	}
	err := h.Admin.DeleteFlag(r.Context(), key, p.AccountID, "")
	ev := audit.Event{
		Action:  audit.Define("runtimeconfig.flag.delete"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("feature_flag", key),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		_ = audit.Emit(r.Context(), h.Audit, ev)
		transport.ReportResult(r.Context(), transport.Succeeded)
		h.Responder.NoContent(w, r)
	case errors.Is(err, runtimecfg.ErrNotFound):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusNotFound, "runtimeconfig.flag_not_found", nil)
	default:
		ev.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, ev)
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
	}
}

func (h Handlers) setKillSwitch(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer release()

	key := strings.TrimSpace(r.PathValue("key"))
	if !flagKeyRe.MatchString(key) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.invalid_flag", nil)
		return
	}
	var body killSwitchRequest
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	updated, err := h.Admin.SetKillSwitch(r.Context(), key, body.Active, p.AccountID, body.Reason)
	ev := audit.Event{
		Action:  audit.Define("runtimeconfig.flag.kill_switch"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("feature_flag", key),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		_ = audit.Emit(r.Context(), h.Audit, ev)
		transport.ReportResult(r.Context(), transport.Succeeded)
		h.Responder.OK(w, r, projectFlag(updated))
	case errors.Is(err, runtimecfg.ErrNotFound):
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusNotFound, "runtimeconfig.flag_not_found", nil)
	default:
		ev.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, ev)
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
	}
}

func (h Handlers) evaluateFlags(w http.ResponseWriter, r *http.Request, principal *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var subj admission.Subject
	if principal != nil && principal.AccountID != "" {
		subj = admission.VerifiedUUID(principal.AccountID)
	}
	release, ok := h.admit(w, r, admission.Lookup, subj)
	if !ok {
		return
	}
	defer release()

	rawKeys := strings.TrimSpace(r.URL.Query().Get("keys"))
	keys := parseKeyList(rawKeys)
	if len(keys) > maxEvaluateKeys {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "runtimeconfig.too_many_keys", map[string]any{"max": maxEvaluateKeys})
		return
	}

	flagSubj := runtimecfg.FlagSubject{Anonymous: true}
	if principal != nil {
		flagSubj = runtimecfg.FlagSubject{
			AccountID: principal.AccountID,
			UID:       principal.UID,
			Anonymous: principal.AccountID == "" && principal.UID <= 0,
		}
	}

	results := make(map[string]runtimecfg.FlagResult, len(keys))
	for _, key := range keys {
		res, err := h.Admin.Evaluate(r.Context(), key, flagSubj)
		if err != nil {
			transport.ReportResult(r.Context(), transport.Failure(err))
			h.writeErr(w, r, http.StatusServiceUnavailable, "runtimeconfig.service_unavailable", nil)
			return
		}
		results[key] = res
	}
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, evaluateFlagsPayload{Flags: results})
}

func defaultValues(spec runtimecfg.SchemaSpec) map[string]any {
	out := make(map[string]any, len(spec.Fields))
	for _, f := range spec.Fields {
		out[f.Key] = f.Default
	}
	return out
}

func redactSensitive(spec runtimecfg.SchemaSpec, values map[string]any) map[string]any {
	out := runtimecfg.CloneValues(values)
	for _, f := range spec.Fields {
		if !f.Sensitive {
			continue
		}
		v, ok := out[f.Key]
		if !ok || v == nil {
			continue
		}
		if s, isStr := v.(string); isStr && s == "" {
			continue
		}
		out[f.Key] = redactedMask
	}
	return out
}

func parseKeyList(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		k := strings.TrimSpace(part)
		if k == "" || slices.Contains(out, k) {
			continue
		}
		out = append(out, k)
	}
	return out
}

func validateFlagFields(key string, rollout int, desc, variant string) []transport.FieldError {
	var errs []transport.FieldError
	if !flagKeyRe.MatchString(key) {
		errs = append(errs, transport.FieldError{
			Field:   "key",
			Code:    "validation.invalid_format",
			Message: "flag key must be a lowercase identifier",
		})
	}
	if rollout < 0 || rollout > 100 {
		errs = append(errs, transport.FieldError{
			Field:   "rolloutPercent",
			Code:    "validation.out_of_range",
			Params:  map[string]any{"min": 0, "max": 100},
			Message: "rolloutPercent must be between 0 and 100",
		})
	}
	if utf8.RuneCountInString(strings.TrimSpace(desc)) > maxDescRunes {
		errs = append(errs, transport.FieldError{
			Field:   "description",
			Code:    "validation.max_length",
			Params:  map[string]any{"max": maxDescRunes},
			Message: "description exceeds maximum length",
		})
	}
	if utf8.RuneCountInString(strings.TrimSpace(variant)) > maxVariantRunes {
		errs = append(errs, transport.FieldError{
			Field:   "variant",
			Code:    "validation.max_length",
			Params:  map[string]any{"max": maxVariantRunes},
			Message: "variant exceeds maximum length",
		})
	}
	return errs
}

func toFieldErrors(issues []runtimecfg.ValidationIssue) []transport.FieldError {
	out := make([]transport.FieldError, 0, len(issues))
	for _, issue := range issues {
		out = append(out, transport.FieldError{
			Field:   issue.Field,
			Code:    issue.Code,
			Params:  issue.Params,
			Message: issue.Code,
		})
	}
	return out
}

func projectFlag(f runtimecfg.FeatureFlag) flagDTO {
	return flagDTO{
		Key:            f.Key,
		Description:    f.Description,
		Enabled:        f.Enabled,
		KillSwitch:     f.KillSwitch,
		RolloutPercent: f.RolloutPercent,
		AllowRoles:     f.AllowRoles,
		AllowUIDs:      f.AllowUIDs,
		DenyUIDs:       f.DenyUIDs,
		Variant:        f.Variant,
		Version:        f.Version,
		UpdatedBy:      f.UpdatedBy,
		CreatedAt:      time.UnixMilli(f.CreatedAtMilli).UTC().Format(time.RFC3339),
		UpdatedAt:      time.UnixMilli(f.UpdatedAtMilli).UTC().Format(time.RFC3339),
	}
}
