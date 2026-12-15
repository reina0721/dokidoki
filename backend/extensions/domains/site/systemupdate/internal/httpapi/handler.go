package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/internal/control"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/internal/locales"
)

const (
	PermRead           = "admin.system_update.read"
	PermManage         = "admin.system_update.manage"
	maxFeedbackBodyCap = 32 << 10
)

type Guard interface {
	RequirePermission(permission string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireBearerOnly(permission string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type Controller interface {
	GetStatus(ctx context.Context) control.Result[release.HostStatus]
	GetPublicLifecycle(ctx context.Context) control.Result[control.PublicLifecycleView]
	GetSource(ctx context.Context) control.Result[control.SourceView]
	SaveSource(ctx context.Context, actorAccountID string, in control.SaveSourceInput) control.Result[control.SourceView]
	VerifySource(ctx context.Context, actorAccountID string, in control.SaveSourceInput) control.Result[control.VerifySourceResult]
	ListTargets(ctx context.Context) control.Result[[]control.TargetView]
	UpsertTarget(ctx context.Context, actorAccountID, targetID string, in control.SaveTargetInput) control.Result[control.TargetView]
	DeleteTarget(ctx context.Context, actorAccountID, targetID string) control.Result[struct{}]
	ListScripts(ctx context.Context) control.Result[[]release.ScriptDescriptor]
	CheckUpdates(ctx context.Context, preferredLocales []string) control.Result[control.CheckResult]
	StageRelease(ctx context.Context, actorAccountID, targetVersion string) control.Result[control.StageResult]
	ApplyRelease(ctx context.Context, actorAccountID string, in control.ApplyInput) control.Result[control.OperationRecord]
	GetOperation(ctx context.Context, operationID string) control.Result[control.OperationRecord]
	ListOperations(ctx context.Context, page, pageSize int) control.Result[struct {
		Items []control.OperationRecord
		Total int64
	}]
	CancelOperation(ctx context.Context, actorAccountID, operationID string) control.Result[control.OperationRecord]
	SubscribeOperationEvents(ctx context.Context, operationID string, afterSeq uint64) control.Result[struct {
		Operation   control.OperationRecord
		Replay      []control.OperationStreamEvent
		Stream      <-chan control.OperationStreamEvent
		Shutdown    <-chan struct{}
		Unsubscribe func()
	}]
	ReceiveRemoteFeedback(ctx context.Context, operationID, timestampHeader, signatureHeader string, rawBody []byte, in control.RemoteFeedbackInput) control.Result[release.PhaseReceipt]
	ServeHostedBundleFile(ctx context.Context, targetID, requestedPath string) control.Result[control.HostedFileResult]
}

type publicTargetPayload struct {
	TargetID   string `json:"targetId"`
	Component  string `json:"component"`
	Version    string `json:"version,omitempty"`
	ReloadHint string `json:"reloadHint"`
}

type publicLifecyclePayload struct {
	State         string                `json:"state"`
	ServerVersion string                `json:"serverVersion"`
	ReloadHint    string                `json:"reloadHint"`
	Targets       []publicTargetPayload `json:"targets"`
	UpdatedAt     string                `json:"updatedAt"`
}

type sourcePayload struct {
	NodeID         string   `json:"nodeId,omitempty"`
	Mode           string   `json:"mode"`
	EffectiveURL   string   `json:"effectiveUrl,omitempty"`
	CustomFeedURL  string   `json:"customFeedUrl,omitempty"`
	Channel        string   `json:"channel"`
	AuthMode       string   `json:"authMode"`
	SecretResource string   `json:"secretResource,omitempty"`
	HasCredentials bool     `json:"hasCredentials"`
	TrustedKeyIDs  []string `json:"trustedKeyIds"`
	LastSequence   uint64   `json:"lastSequence"`
	UpdatedAt      string   `json:"updatedAt,omitempty"`
}

type saveSourceRequest struct {
	Mode           string `json:"mode"`
	CustomFeedURL  string `json:"customFeedUrl"`
	Channel        string `json:"channel"`
	AuthMode       string `json:"authMode"`
	BearerToken    string `json:"bearerToken"`
	SecretResource string `json:"secretResource"`
}

type verifySourcePayload struct {
	Channel            string `json:"channel"`
	Sequence           uint64 `json:"sequence"`
	LatestVersion      string `json:"latestVersion"`
	MatchedKeyID       string `json:"matchedKeyId"`
	EffectiveBaseURL   string `json:"effectiveBaseUrl,omitempty"`
	TargetPlatform     string `json:"targetPlatform"`
	TargetPresent      bool   `json:"targetPresent"`
	MatchedTargetCount int    `json:"matchedTargetCount"`
	ActiveTargetCount  int    `json:"activeTargetCount"`
	ReleaseCount       int    `json:"releaseCount"`
}

type remoteWebhookRequest struct {
	ApplyWebhookURL    string `json:"applyWebhookUrl"`
	RollbackWebhookURL string `json:"rollbackWebhookUrl"`
	StatusProbeURL     string `json:"statusProbeUrl"`
	VersionProbeURL    string `json:"versionProbeUrl"`
	VersionJSONPath    string `json:"versionJsonPath"`
	AuthMode           string `json:"authMode"`
	HMACSecret         string `json:"hmacSecret"`
	SecretResource     string `json:"secretResource"`
}

type remoteWebhookPayload struct {
	ApplyWebhookURL    string `json:"applyWebhookUrl,omitempty"`
	RollbackWebhookURL string `json:"rollbackWebhookUrl,omitempty"`
	StatusProbeURL     string `json:"statusProbeUrl,omitempty"`
	VersionProbeURL    string `json:"versionProbeUrl,omitempty"`
	VersionJSONPath    string `json:"versionJsonPath,omitempty"`
	AuthMode           string `json:"authMode,omitempty"`
	SecretResource     string `json:"secretResource,omitempty"`
	HasHMACSecret      bool   `json:"hasHmacSecret"`
}

type saveTargetRequest struct {
	DisplayName       string                  `json:"displayName"`
	Component         string                  `json:"component"`
	Driver            string                  `json:"driver"`
	BatchOrder        int                     `json:"batchOrder"`
	CurrentVersion    string                  `json:"currentVersion"`
	MatchProfile      string                  `json:"matchProfile"`
	MatchOS           string                  `json:"matchOs"`
	MatchArch         string                  `json:"matchArch"`
	MatchLabels       map[string]string       `json:"matchLabels"`
	ManagedDaemons    []string                `json:"managedDaemons"`
	ServeStatic       bool                    `json:"serveStatic"`
	SpaFallback       bool                    `json:"spaFallback"`
	ReloadHint        string                  `json:"reloadHint"`
	RetainGenerations int                     `json:"retainGenerations"`
	Remote            *remoteWebhookRequest   `json:"remote"`
	Hooks             *release.LifecycleHooks `json:"hooks"`
}

type targetPayload struct {
	TargetID           string                  `json:"targetId"`
	DisplayName        string                  `json:"displayName"`
	Component          string                  `json:"component"`
	Driver             string                  `json:"driver"`
	BatchOrder         int                     `json:"batchOrder"`
	CurrentVersion     string                  `json:"currentVersion,omitempty"`
	PreviousVersion    string                  `json:"previousVersion,omitempty"`
	CachedVersions     []string                `json:"cachedVersions"`
	Persisted          bool                    `json:"persisted"`
	MatchProfile       string                  `json:"matchProfile,omitempty"`
	MatchOS            string                  `json:"matchOs,omitempty"`
	MatchArch          string                  `json:"matchArch,omitempty"`
	MatchLabels        map[string]string       `json:"matchLabels,omitempty"`
	ManagedDaemons     []string                `json:"managedDaemons,omitempty"`
	ServeStatic        bool                    `json:"serveStatic"`
	SpaFallback        bool                    `json:"spaFallback"`
	ReloadHint         string                  `json:"reloadHint"`
	RetainGenerations  int                     `json:"retainGenerations,omitempty"`
	Remote             *remoteWebhookPayload   `json:"remote,omitempty"`
	Hooks              *release.LifecycleHooks `json:"hooks,omitempty"`
	UpdatedByAccountID string                  `json:"updatedByAccountId,omitempty"`
	UpdatedAt          string                  `json:"updatedAt,omitempty"`
}

type scriptDescriptorPayload struct {
	ID        string `json:"id"`
	Filename  string `json:"filename"`
	SizeBytes int64  `json:"sizeBytes"`
	UpdatedAt string `json:"updatedAt"`
}

type targetMatchPayload struct {
	TargetID        string `json:"targetId"`
	Component       string `json:"component"`
	Driver          string `json:"driver"`
	Matched         bool   `json:"matched"`
	ResourceID      string `json:"resourceId,omitempty"`
	ResourceVersion string `json:"resourceVersion,omitempty"`
	Format          string `json:"format,omitempty"`
	SizeBytes       int64  `json:"sizeBytes,omitempty"`
	LocallyCached   bool   `json:"locallyCached"`
}

type candidatePayload struct {
	Version                string               `json:"version"`
	PublishedAt            string               `json:"publishedAt"`
	Action                 string               `json:"action"`
	Allowed                bool                 `json:"allowed"`
	BlockReason            string               `json:"blockReason,omitempty"`
	Urgency                string               `json:"urgency,omitempty"`
	Breaking               bool                 `json:"breaking"`
	RequiresManualApproval bool                 `json:"requiresManualApproval"`
	RolloutPercentage      int                  `json:"rolloutPercentage"`
	RolloutEligible        bool                 `json:"rolloutEligible"`
	AllowManualBypass      bool                 `json:"allowManualBypass"`
	Retracted              bool                 `json:"retracted"`
	RetractReason          string               `json:"retractReason,omitempty"`
	RedirectVersion        string               `json:"redirectVersion,omitempty"`
	SteppingStone          string               `json:"steppingStone,omitempty"`
	MinUpgradeFrom         string               `json:"minUpgradeFrom,omitempty"`
	MinRollbackVersion     string               `json:"minRollbackVersion,omitempty"`
	MigrationNotice        string               `json:"migrationNotice,omitempty"`
	ReleaseNote            string               `json:"releaseNote,omitempty"`
	TargetAvailable        bool                 `json:"targetAvailable"`
	LocallyCached          bool                 `json:"locallyCached"`
	MatchedTargets         []targetMatchPayload `json:"matchedTargets"`
}

type checkPayload struct {
	Channel        string             `json:"channel"`
	Sequence       uint64             `json:"sequence"`
	LatestVersion  string             `json:"latestVersion"`
	ActiveVersion  string             `json:"activeVersion"`
	TargetPlatform string             `json:"targetPlatform"`
	Releases       []candidatePayload `json:"releases"`
}

type stageRequest struct {
	Version string `json:"version"`
}

type stagedTargetPayload struct {
	TargetID      string `json:"targetId"`
	Component     string `json:"component"`
	Driver        string `json:"driver"`
	ResourceID    string `json:"resourceId,omitempty"`
	Format        string `json:"format,omitempty"`
	SHA256        string `json:"sha256,omitempty"`
	SizeBytes     int64  `json:"sizeBytes"`
	BinaryCount   int    `json:"binaryCount"`
	UsedURL       string `json:"usedUrl,omitempty"`
	AlreadyCached bool   `json:"alreadyCached"`
}

type stagePayload struct {
	Version        string                `json:"version"`
	Channel        string                `json:"channel"`
	TargetPlatform string                `json:"targetPlatform"`
	ArchiveSHA256  string                `json:"archiveSha256"`
	ArchiveBytes   int64                 `json:"archiveBytes"`
	BinaryCount    int                   `json:"binaryCount"`
	Targets        []stagedTargetPayload `json:"targets"`
}

type applyRequest struct {
	Action              string   `json:"action"`
	Version             string   `json:"version"`
	TargetIDs           []string `json:"targetIds"`
	BypassRollout       bool     `json:"bypassRollout"`
	SkipPreUpdateBackup bool     `json:"skipPreUpdateBackup"`
}

type targetProgressPayload struct {
	TargetID         string `json:"targetId"`
	Component        string `json:"component"`
	Driver           string `json:"driver"`
	BatchIndex       int    `json:"batchIndex"`
	FromVersion      string `json:"fromVersion,omitempty"`
	TargetVersion    string `json:"targetVersion,omitempty"`
	ResourceID       string `json:"resourceId,omitempty"`
	Phase            string `json:"phase"`
	Status           string `json:"status"`
	Percent          int    `json:"percent"`
	DownloadedBytes  int64  `json:"downloadedBytes,omitempty"`
	TotalBytes       int64  `json:"totalBytes,omitempty"`
	SpeedBytesPerSec int64  `json:"speedBytesPerSec,omitempty"`
	ActiveURL        string `json:"activeUrl,omitempty"`
	ObservedVersion  string `json:"observedVersion,omitempty"`
	ReasonCode       string `json:"reasonCode,omitempty"`
	Summary          string `json:"summary,omitempty"`
	LeaseExpiresAt   string `json:"leaseExpiresAt,omitempty"`
	UpdatedAt        string `json:"updatedAt"`
}

type phaseReceiptPayload struct {
	OperationID      string `json:"operationId"`
	TargetID         string `json:"targetId"`
	Component        string `json:"component"`
	Driver           string `json:"driver,omitempty"`
	Seq              uint64 `json:"seq"`
	Phase            string `json:"phase"`
	Status           string `json:"status"`
	Percent          int    `json:"percent,omitempty"`
	DownloadedBytes  int64  `json:"downloadedBytes,omitempty"`
	TotalBytes       int64  `json:"totalBytes,omitempty"`
	SpeedBytesPerSec int64  `json:"speedBytesPerSec,omitempty"`
	StepCurrent      int    `json:"stepCurrent,omitempty"`
	StepTotal        int    `json:"stepTotal,omitempty"`
	ActiveURL        string `json:"activeUrl,omitempty"`
	ExitCode         *int   `json:"exitCode,omitempty"`
	ProbeStreak      string `json:"probeStreak,omitempty"`
	ObservedVersion  string `json:"observedVersion,omitempty"`
	ReasonCode       string `json:"reasonCode,omitempty"`
	Summary          string `json:"summary,omitempty"`
	LeaseSeconds     int    `json:"leaseSeconds,omitempty"`
	Timestamp        string `json:"timestamp"`
	DurationMs       int64  `json:"durationMs,omitempty"`
}

type operationPayload struct {
	OperationID     string                  `json:"operationId"`
	Action          string                  `json:"action"`
	Channel         string                  `json:"channel,omitempty"`
	FromVersion     string                  `json:"fromVersion"`
	TargetVersion   string                  `json:"targetVersion"`
	Status          string                  `json:"status"`
	CurrentBatch    int                     `json:"currentBatch"`
	TotalBatches    int                     `json:"totalBatches"`
	Percent         int                     `json:"percent"`
	CancelRequested bool                    `json:"cancelRequested"`
	LastReceiptSeq  uint64                  `json:"lastReceiptSeq"`
	FailureReason   string                  `json:"failureReason,omitempty"`
	ActorAccountID  string                  `json:"actorAccountId"`
	Targets         []targetProgressPayload `json:"targets"`
	Receipts        []phaseReceiptPayload   `json:"receipts"`
	CreatedAt       string                  `json:"createdAt"`
	CompletedAt     string                  `json:"completedAt,omitempty"`
}

type streamFramePayload struct {
	Seq       uint64               `json:"seq"`
	Event     string               `json:"event"`
	Operation operationPayload     `json:"operation"`
	Receipt   *phaseReceiptPayload `json:"receipt,omitempty"`
}

type remoteFeedbackRequest struct {
	TargetID         string `json:"targetId"`
	Seq              uint64 `json:"seq"`
	Phase            string `json:"phase"`
	Status           string `json:"status"`
	Percent          int    `json:"percent"`
	DownloadedBytes  int64  `json:"downloadedBytes"`
	TotalBytes       int64  `json:"totalBytes"`
	SpeedBytesPerSec int64  `json:"speedBytesPerSec"`
	StepCurrent      int    `json:"stepCurrent"`
	StepTotal        int    `json:"stepTotal"`
	ObservedVersion  string `json:"observedVersion"`
	ReasonCode       string `json:"reasonCode"`
	Summary          string `json:"summary"`
	LeaseSeconds     int    `json:"leaseSeconds"`
}

func Register(routes transport.Routes, svc Controller, guard Guard, resp transport.Responder) error {
	defs := []transport.Route{
		{
			ID:             "GET /api/v1/system-update/lifecycle",
			Method:         http.MethodGet,
			Path:           "/api/v1/system-update/lifecycle",
			OperationOwner: "systemupdate",
			OperationName:  "GET /api/v1/system-update/lifecycle",
			Handle: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "no-store")
				res := svc.GetPublicLifecycle(r.Context())
				if res.Outcome != control.OutcomeOK {
					writeOutcomeError(resp, w, r, res)
					return
				}
				v := res.Value
				tList := make([]publicTargetPayload, 0, len(v.Targets))
				for _, t := range v.Targets {
					tList = append(tList, publicTargetPayload{
						TargetID:   t.TargetID,
						Component:  t.Component,
						Version:    t.Version,
						ReloadHint: t.ReloadHint,
					})
				}
				transport.ReportResult(r.Context(), transport.Succeeded)
				resp.OK(w, r, publicLifecyclePayload{
					State:         v.State,
					ServerVersion: v.ServerVersion,
					ReloadHint:    v.ReloadHint,
					Targets:       tList,
					UpdatedAt:     v.UpdatedAt.UTC().Format(time.RFC3339),
				})
			}),
		},
		{
			ID:             "POST /api/v1/system-update/hooks/{operationId}/feedback",
			Method:         http.MethodPost,
			Path:           "/api/v1/system-update/hooks/{operationId}/feedback",
			OperationOwner: "systemupdate",
			OperationName:  "POST /api/v1/system-update/hooks/{operationId}/feedback",
			Handle: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "no-store")
				opID := r.PathValue("operationId")
				raw, err := io.ReadAll(io.LimitReader(r.Body, maxFeedbackBodyCap+1))
				if err != nil || len(raw) == 0 || len(raw) > maxFeedbackBodyCap {
					transport.WriteError(resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "systemupdate.invalid_feedback", nil)
					return
				}
				dec := json.NewDecoder(bytes.NewReader(raw))
				dec.DisallowUnknownFields()
				var body remoteFeedbackRequest
				if err := dec.Decode(&body); err != nil || dec.More() {
					transport.WriteError(resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "systemupdate.invalid_feedback", nil)
					return
				}
				res := svc.ReceiveRemoteFeedback(
					r.Context(),
					opID,
					r.Header.Get("X-DokiDoki-Timestamp"),
					r.Header.Get("X-DokiDoki-Signature"),
					raw,
					control.RemoteFeedbackInput{
						TargetID:         body.TargetID,
						Seq:              body.Seq,
						Phase:            release.ExecutionPhase(strings.TrimSpace(body.Phase)),
						Status:           release.PhaseStatus(strings.TrimSpace(body.Status)),
						Percent:          body.Percent,
						DownloadedBytes:  body.DownloadedBytes,
						TotalBytes:       body.TotalBytes,
						SpeedBytesPerSec: body.SpeedBytesPerSec,
						StepCurrent:      body.StepCurrent,
						StepTotal:        body.StepTotal,
						ObservedVersion:  body.ObservedVersion,
						ReasonCode:       body.ReasonCode,
						Summary:          body.Summary,
						LeaseSeconds:     body.LeaseSeconds,
					},
				)
				if res.Outcome != control.OutcomeOK {
					writeOutcomeError(resp, w, r, res)
					return
				}
				transport.ReportResult(r.Context(), transport.Succeeded)
				resp.OK(w, r, projectReceipt(res.Value))
			}),
		},
		{
			ID:             "GET /hosted-ui/{targetId}",
			Method:         http.MethodGet,
			Path:           "/hosted-ui/{targetId}",
			OperationOwner: "systemupdate",
			OperationName:  "GET /hosted-ui/{targetId}",
			Handle: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				targetID := r.PathValue("targetId")
				assetPath := r.URL.Query().Get("path")
				res := svc.ServeHostedBundleFile(r.Context(), targetID, assetPath)
				if res.Outcome != control.OutcomeOK {
					writeOutcomeError(resp, w, r, res)
					return
				}
				f, err := os.Open(res.Value.FilePath)
				if err != nil {
					transport.WriteError(resp, w, r, locales.Catalog(), http.StatusNotFound, "systemupdate.bundle_not_hosted", nil)
					return
				}
				defer func() {
					// Closing read-only static asset handle requires no extra recovery.
					_ = f.Close()
				}()
				fi, err := f.Stat()
				if err != nil || !fi.Mode().IsRegular() {
					transport.WriteError(resp, w, r, locales.Catalog(), http.StatusNotFound, "systemupdate.bundle_not_hosted", nil)
					return
				}
				w.Header().Set("X-DokiDoki-Bundle-Version", res.Value.BundleVersion)
				w.Header().Set("Content-Type", res.Value.ContentType)
				if strings.HasSuffix(res.Value.FilePath, "index.html") {
					w.Header().Set("Cache-Control", "no-cache")
				} else {
					w.Header().Set("Cache-Control", "public, max-age=3600")
				}
				transport.ReportResult(r.Context(), transport.Succeeded)
				http.ServeContent(w, r, fi.Name(), fi.ModTime(), f)
			}),
		},
		{
			ID:             "GET /api/v1/admin/system-update/status",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/system-update/status",
			OperationOwner: "systemupdate",
			OperationName:  "GET /api/v1/admin/system-update/status",
			Permission:     PermRead,
			Handle: guard.RequirePermission(PermRead, func(w http.ResponseWriter, r *http.Request, _ access.Principal) {
				w.Header().Set("Cache-Control", "no-store")
				res := svc.GetStatus(r.Context())
				if res.Outcome != control.OutcomeOK {
					writeOutcomeError(resp, w, r, res)
					return
				}
				transport.ReportResult(r.Context(), transport.Succeeded)
				resp.OK(w, r, res.Value)
			}),
		},
		{
			ID:             "GET /api/v1/admin/system-update/source",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/system-update/source",
			OperationOwner: "systemupdate",
			OperationName:  "GET /api/v1/admin/system-update/source",
			Permission:     PermRead,
			Handle: guard.RequirePermission(PermRead, func(w http.ResponseWriter, r *http.Request, _ access.Principal) {
				w.Header().Set("Cache-Control", "no-store")
				res := svc.GetSource(r.Context())
				if res.Outcome != control.OutcomeOK {
					writeOutcomeError(resp, w, r, res)
					return
				}
				transport.ReportResult(r.Context(), transport.Succeeded)
				resp.OK(w, r, projectSource(res.Value))
			}),
		},
		{
			ID:             "PUT /api/v1/admin/system-update/source",
			Method:         http.MethodPut,
			Path:           "/api/v1/admin/system-update/source",
			OperationOwner: "systemupdate",
			OperationName:  "PUT /api/v1/admin/system-update/source",
			Permission:     PermManage,
			Handle: guard.RequireBearerOnly(PermManage, func(w http.ResponseWriter, r *http.Request, p access.Principal) {
				w.Header().Set("Cache-Control", "no-store")
				var body saveSourceRequest
				if !resp.Decode(w, r, &body) {
					return
				}
				res := svc.SaveSource(r.Context(), p.AccountID, control.SaveSourceInput{
					Mode:           body.Mode,
					CustomFeedURL:  body.CustomFeedURL,
					Channel:        body.Channel,
					AuthMode:       body.AuthMode,
					BearerToken:    body.BearerToken,
					SecretResource: body.SecretResource,
				})
				if res.Outcome != control.OutcomeOK {
					writeOutcomeError(resp, w, r, res)
					return
				}
				transport.ReportResult(r.Context(), transport.Succeeded)
				resp.OK(w, r, projectSource(res.Value))
			}),
		},
		{
			ID:             "POST /api/v1/admin/system-update/source/verify",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/system-update/source/verify",
			OperationOwner: "systemupdate",
			OperationName:  "POST /api/v1/admin/system-update/source/verify",
			Permission:     PermManage,
			Handle: guard.RequireBearerOnly(PermManage, func(w http.ResponseWriter, r *http.Request, p access.Principal) {
				w.Header().Set("Cache-Control", "no-store")
				var body saveSourceRequest
				if !resp.Decode(w, r, &body) {
					return
				}
				res := svc.VerifySource(r.Context(), p.AccountID, control.SaveSourceInput{
					Mode:           body.Mode,
					CustomFeedURL:  body.CustomFeedURL,
					Channel:        body.Channel,
					AuthMode:       body.AuthMode,
					BearerToken:    body.BearerToken,
					SecretResource: body.SecretResource,
				})
				if res.Outcome != control.OutcomeOK {
					writeOutcomeError(resp, w, r, res)
					return
				}
				transport.ReportResult(r.Context(), transport.Succeeded)
				v := res.Value
				resp.OK(w, r, verifySourcePayload{
					Channel:            v.Channel,
					Sequence:           v.Sequence,
					LatestVersion:      v.LatestVersion,
					MatchedKeyID:       v.MatchedKeyID,
					EffectiveBaseURL:   v.EffectiveBaseURL,
					TargetPlatform:     v.TargetPlatform,
					TargetPresent:      v.TargetPresent,
					MatchedTargetCount: v.MatchedTargetCount,
					ActiveTargetCount:  v.ActiveTargetCount,
					ReleaseCount:       v.ReleaseCount,
				})
			}),
		},
		{
			ID:             "GET /api/v1/admin/system-update/targets",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/system-update/targets",
			OperationOwner: "systemupdate",
			OperationName:  "GET /api/v1/admin/system-update/targets",
			Permission:     PermRead,
			Handle: guard.RequirePermission(PermRead, func(w http.ResponseWriter, r *http.Request, _ access.Principal) {
				w.Header().Set("Cache-Control", "no-store")
				res := svc.ListTargets(r.Context())
				if res.Outcome != control.OutcomeOK {
					writeOutcomeError(resp, w, r, res)
					return
				}
				out := make([]targetPayload, 0, len(res.Value))
				for _, tv := range res.Value {
					out = append(out, projectTarget(tv))
				}
				transport.ReportResult(r.Context(), transport.Succeeded)
				resp.OK(w, r, out)
			}),
		},
		{
			ID:             "PUT /api/v1/admin/system-update/targets/{targetId}",
			Method:         http.MethodPut,
			Path:           "/api/v1/admin/system-update/targets/{targetId}",
			OperationOwner: "systemupdate",
			OperationName:  "PUT /api/v1/admin/system-update/targets/{targetId}",
			Permission:     PermManage,
			Handle: guard.RequireBearerOnly(PermManage, func(w http.ResponseWriter, r *http.Request, p access.Principal) {
				w.Header().Set("Cache-Control", "no-store")
				var body saveTargetRequest
				if !resp.Decode(w, r, &body) {
					return
				}
				var remoteIn *control.RemoteWebhookConfig
				if body.Remote != nil {
					remoteIn = &control.RemoteWebhookConfig{
						ApplyWebhookURL:    body.Remote.ApplyWebhookURL,
						RollbackWebhookURL: body.Remote.RollbackWebhookURL,
						StatusProbeURL:     body.Remote.StatusProbeURL,
						VersionProbeURL:    body.Remote.VersionProbeURL,
						VersionJSONPath:    body.Remote.VersionJSONPath,
						AuthMode:           body.Remote.AuthMode,
						HMACSecret:         body.Remote.HMACSecret,
						SecretResource:     body.Remote.SecretResource,
					}
				}
				res := svc.UpsertTarget(r.Context(), p.AccountID, r.PathValue("targetId"), control.SaveTargetInput{
					DisplayName:       body.DisplayName,
					Component:         body.Component,
					Driver:            release.TargetDriver(strings.TrimSpace(body.Driver)),
					BatchOrder:        body.BatchOrder,
					CurrentVersion:    body.CurrentVersion,
					MatchProfile:      body.MatchProfile,
					MatchOS:           body.MatchOS,
					MatchArch:         body.MatchArch,
					MatchLabels:       body.MatchLabels,
					ManagedDaemons:    body.ManagedDaemons,
					ServeStatic:       body.ServeStatic,
					SpaFallback:       body.SpaFallback,
					ReloadHint:        body.ReloadHint,
					RetainGenerations: body.RetainGenerations,
					Remote:            remoteIn,
					Hooks:             body.Hooks,
				})
				if res.Outcome != control.OutcomeOK {
					writeOutcomeError(resp, w, r, res)
					return
				}
				transport.ReportResult(r.Context(), transport.Succeeded)
				resp.OK(w, r, projectTarget(res.Value))
			}),
		},
		{
			ID:             "DELETE /api/v1/admin/system-update/targets/{targetId}",
			Method:         http.MethodDelete,
			Path:           "/api/v1/admin/system-update/targets/{targetId}",
			OperationOwner: "systemupdate",
			OperationName:  "DELETE /api/v1/admin/system-update/targets/{targetId}",
			Permission:     PermManage,
			Handle: guard.RequireBearerOnly(PermManage, func(w http.ResponseWriter, r *http.Request, p access.Principal) {
				w.Header().Set("Cache-Control", "no-store")
				res := svc.DeleteTarget(r.Context(), p.AccountID, r.PathValue("targetId"))
				if res.Outcome != control.OutcomeOK {
					writeOutcomeError(resp, w, r, res)
					return
				}
				transport.ReportResult(r.Context(), transport.Succeeded)
				resp.NoContent(w, r)
			}),
		},
		{
			ID:             "GET /api/v1/admin/system-update/scripts",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/system-update/scripts",
			OperationOwner: "systemupdate",
			OperationName:  "GET /api/v1/admin/system-update/scripts",
			Permission:     PermRead,
			Handle: guard.RequirePermission(PermRead, func(w http.ResponseWriter, r *http.Request, _ access.Principal) {
				w.Header().Set("Cache-Control", "no-store")
				res := svc.ListScripts(r.Context())
				if res.Outcome != control.OutcomeOK {
					writeOutcomeError(resp, w, r, res)
					return
				}
				out := make([]scriptDescriptorPayload, 0, len(res.Value))
				for _, sc := range res.Value {
					out = append(out, scriptDescriptorPayload{
						ID:        sc.ID,
						Filename:  sc.Filename,
						SizeBytes: sc.SizeBytes,
						UpdatedAt: sc.UpdatedAt.UTC().Format(time.RFC3339),
					})
				}
				transport.ReportResult(r.Context(), transport.Succeeded)
				resp.OK(w, r, out)
			}),
		},
		{
			ID:             "POST /api/v1/admin/system-update/check",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/system-update/check",
			OperationOwner: "systemupdate",
			OperationName:  "POST /api/v1/admin/system-update/check",
			Permission:     PermRead,
			Handle: transport.CookieMutation(guard.RequirePermission(PermRead, func(w http.ResponseWriter, r *http.Request, _ access.Principal) {
				w.Header().Set("Cache-Control", "no-store")
				res := svc.CheckUpdates(r.Context(), transport.AcceptedLocales(r.Context()))
				if res.Outcome != control.OutcomeOK {
					writeOutcomeError(resp, w, r, res)
					return
				}
				transport.ReportResult(r.Context(), transport.Succeeded)
				v := res.Value
				list := make([]candidatePayload, 0, len(v.Releases))
				for _, item := range v.Releases {
					tm := make([]targetMatchPayload, 0, len(item.MatchedTargets))
					for _, mt := range item.MatchedTargets {
						tm = append(tm, targetMatchPayload{
							TargetID:        mt.TargetID,
							Component:       mt.Component,
							Driver:          string(mt.Driver),
							Matched:         mt.Matched,
							ResourceID:      mt.ResourceID,
							ResourceVersion: mt.ResourceVersion,
							Format:          mt.Format,
							SizeBytes:       mt.SizeBytes,
							LocallyCached:   mt.LocallyCached,
						})
					}
					list = append(list, candidatePayload{
						Version:                item.Version,
						PublishedAt:            item.PublishedAt.UTC().Format(time.RFC3339),
						Action:                 string(item.Action),
						Allowed:                item.Allowed,
						BlockReason:            item.BlockReason,
						Urgency:                item.Urgency,
						Breaking:               item.Breaking,
						RequiresManualApproval: item.RequiresManualApproval,
						RolloutPercentage:      item.RolloutPercentage,
						RolloutEligible:        item.RolloutEligible,
						AllowManualBypass:      item.AllowManualBypass,
						Retracted:              item.Retracted,
						RetractReason:          item.RetractReason,
						RedirectVersion:        item.RedirectVersion,
						SteppingStone:          item.SteppingStone,
						MinUpgradeFrom:         item.MinUpgradeFrom,
						MinRollbackVersion:     item.MinRollbackVersion,
						MigrationNotice:        item.MigrationNotice,
						ReleaseNote:            item.ReleaseNote,
						TargetAvailable:        item.TargetAvailable,
						LocallyCached:          item.LocallyCached,
						MatchedTargets:         tm,
					})
				}
				resp.OK(w, r, checkPayload{
					Channel:        v.Channel,
					Sequence:       v.Sequence,
					LatestVersion:  v.LatestVersion,
					ActiveVersion:  v.ActiveVersion,
					TargetPlatform: v.TargetPlatform,
					Releases:       list,
				})
			})),
		},
		{
			ID:             "POST /api/v1/admin/system-update/stage",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/system-update/stage",
			OperationOwner: "systemupdate",
			OperationName:  "POST /api/v1/admin/system-update/stage",
			Permission:     PermManage,
			Handle: guard.RequireBearerOnly(PermManage, func(w http.ResponseWriter, r *http.Request, p access.Principal) {
				w.Header().Set("Cache-Control", "no-store")
				var body stageRequest
				if !resp.Decode(w, r, &body) {
					return
				}
				res := svc.StageRelease(r.Context(), p.AccountID, body.Version)
				if res.Outcome != control.OutcomeOK {
					writeOutcomeError(resp, w, r, res)
					return
				}
				transport.ReportResult(r.Context(), transport.Succeeded)
				m := res.Value
				tList := make([]stagedTargetPayload, 0, len(m.Targets))
				for _, t := range m.Targets {
					tList = append(tList, stagedTargetPayload{
						TargetID:      t.TargetID,
						Component:     t.Component,
						Driver:        string(t.Driver),
						ResourceID:    t.ResourceID,
						Format:        t.Format,
						SHA256:        t.SHA256,
						SizeBytes:     t.SizeBytes,
						BinaryCount:   t.BinaryCount,
						UsedURL:       t.UsedURL,
						AlreadyCached: t.AlreadyCached,
					})
				}
				resp.OK(w, r, stagePayload{
					Version:        m.Version,
					Channel:        m.Channel,
					TargetPlatform: m.TargetPlatform,
					ArchiveSHA256:  m.ArchiveSHA256,
					ArchiveBytes:   m.ArchiveBytes,
					BinaryCount:    m.BinaryCount,
					Targets:        tList,
				})
			}),
		},
		{
			ID:             "POST /api/v1/admin/system-update/apply",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/system-update/apply",
			OperationOwner: "systemupdate",
			OperationName:  "POST /api/v1/admin/system-update/apply",
			Permission:     PermManage,
			Handle: guard.RequireBearerOnly(PermManage, func(w http.ResponseWriter, r *http.Request, p access.Principal) {
				w.Header().Set("Cache-Control", "no-store")
				var body applyRequest
				if !resp.Decode(w, r, &body) {
					return
				}
				res := svc.ApplyRelease(r.Context(), p.AccountID, control.ApplyInput{
					Action:              body.Action,
					Version:             body.Version,
					TargetIDs:           body.TargetIDs,
					BypassRollout:       body.BypassRollout,
					SkipPreUpdateBackup: body.SkipPreUpdateBackup,
				})
				if res.Outcome != control.OutcomeOK {
					writeOutcomeError(resp, w, r, res)
					return
				}
				transport.ReportResult(r.Context(), transport.Succeeded)
				resp.Created(w, r, projectOperation(res.Value))
			}),
		},
		{
			ID:             "GET /api/v1/admin/system-update/operations",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/system-update/operations",
			OperationOwner: "systemupdate",
			OperationName:  "GET /api/v1/admin/system-update/operations",
			Permission:     PermRead,
			Handle: guard.RequirePermission(PermRead, func(w http.ResponseWriter, r *http.Request, _ access.Principal) {
				w.Header().Set("Cache-Control", "no-store")
				pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
				if len(errs) > 0 {
					transport.WriteError(resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "systemupdate.invalid_pagination", nil, errs...)
					return
				}
				res := svc.ListOperations(r.Context(), pg.Page, pg.PageSize)
				if res.Outcome != control.OutcomeOK {
					writeOutcomeError(resp, w, r, res)
					return
				}
				transport.ReportResult(r.Context(), transport.Succeeded)
				items := make([]operationPayload, 0, len(res.Value.Items))
				for _, op := range res.Value.Items {
					items = append(items, projectOperation(op))
				}
				hasMore := int64(pg.Page*pg.PageSize) < res.Value.Total
				resp.OK(w, r, items, &transport.Meta{
					Page: &transport.PageMeta{
						Page:     pg.Page,
						PageSize: pg.PageSize,
						Total:    res.Value.Total,
						HasMore:  hasMore,
					},
				})
			}),
		},
		{
			ID:             "GET /api/v1/admin/system-update/operations/{operationId}",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/system-update/operations/{operationId}",
			OperationOwner: "systemupdate",
			OperationName:  "GET /api/v1/admin/system-update/operations/{operationId}",
			Permission:     PermRead,
			Handle: guard.RequirePermission(PermRead, func(w http.ResponseWriter, r *http.Request, _ access.Principal) {
				w.Header().Set("Cache-Control", "no-store")
				res := svc.GetOperation(r.Context(), r.PathValue("operationId"))
				if res.Outcome != control.OutcomeOK {
					writeOutcomeError(resp, w, r, res)
					return
				}
				transport.ReportResult(r.Context(), transport.Succeeded)
				resp.OK(w, r, projectOperation(res.Value))
			}),
		},
		{
			ID:             "GET /api/v1/admin/system-update/operations/{operationId}/events",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/system-update/operations/{operationId}/events",
			OperationOwner: "systemupdate",
			OperationName:  "GET /api/v1/admin/system-update/operations/{operationId}/events",
			Permission:     PermRead,
			Streaming:      true,
			Handle: guard.RequirePermission(PermRead, func(w http.ResponseWriter, r *http.Request, _ access.Principal) {
				afterSeq := parseAfterSeq(r)
				sub := svc.SubscribeOperationEvents(r.Context(), r.PathValue("operationId"), afterSeq)
				if sub.Outcome != control.OutcomeOK {
					writeOutcomeError(resp, w, r, sub)
					return
				}
				defer sub.Value.Unsubscribe()

				flusher, canFlush := w.(http.Flusher)
				rc := http.NewResponseController(w)

				w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
				w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
				w.Header().Set("Connection", "keep-alive")
				w.Header().Set("X-Accel-Buffering", "no")
				w.WriteHeader(http.StatusOK)

				// Refresh write deadline before each SSE frame so standard HTTP listener WriteTimeout never cuts active streams.
				_ = rc.SetWriteDeadline(time.Now().Add(30 * time.Second))
				if !writeSSEFrame(w, flusher, canFlush, control.OperationStreamEvent{
					Seq:       sub.Value.Operation.LastReceiptSeq,
					Type:      control.StreamEventSnapshot,
					Operation: sub.Value.Operation,
				}) {
					return
				}

				for _, ev := range sub.Value.Replay {
					// Extend per-frame write deadline during initial replay burst.
					_ = rc.SetWriteDeadline(time.Now().Add(30 * time.Second))
					if !writeSSEFrame(w, flusher, canFlush, ev) {
						return
					}
				}

				ticker := time.NewTicker(10 * time.Second)
				defer ticker.Stop()

				for {
					select {
					case <-r.Context().Done():
						return
					case <-sub.Value.Shutdown:
						// Host is quiescing; emit retry directive and exit immediately so HTTP server drains without delay.
						_ = rc.SetWriteDeadline(time.Now().Add(5 * time.Second))
						_, _ = io.WriteString(w, "retry: 1500\n\n")
						if canFlush {
							flusher.Flush()
						}
						return
					case ev, ok := <-sub.Value.Stream:
						if !ok {
							return
						}
						// Extend write deadline before delivering live receipt or handover event.
						_ = rc.SetWriteDeadline(time.Now().Add(30 * time.Second))
						if !writeSSEFrame(w, flusher, canFlush, ev) {
							return
						}
						if ev.Type == control.StreamEventHandoverRestarting || ev.Type == control.StreamEventCompleted {
							return
						}
					case <-ticker.C:
						// Extend write deadline before writing periodic keep-alive comment frame.
						_ = rc.SetWriteDeadline(time.Now().Add(30 * time.Second))
						if _, err := io.WriteString(w, ": heartbeat\n\n"); err != nil {
							return
						}
						if canFlush {
							flusher.Flush()
						}
					}
				}
			}),
		},
		{
			ID:             "POST /api/v1/admin/system-update/operations/{operationId}/cancel",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/system-update/operations/{operationId}/cancel",
			OperationOwner: "systemupdate",
			OperationName:  "POST /api/v1/admin/system-update/operations/{operationId}/cancel",
			Permission:     PermManage,
			Handle: guard.RequireBearerOnly(PermManage, func(w http.ResponseWriter, r *http.Request, p access.Principal) {
				w.Header().Set("Cache-Control", "no-store")
				res := svc.CancelOperation(r.Context(), p.AccountID, r.PathValue("operationId"))
				if res.Outcome != control.OutcomeOK {
					writeOutcomeError(resp, w, r, res)
					return
				}
				transport.ReportResult(r.Context(), transport.Succeeded)
				resp.OK(w, r, projectOperation(res.Value))
			}),
		},
	}

	for _, rt := range defs {
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func parseAfterSeq(r *http.Request) uint64 {
	if raw := strings.TrimSpace(r.Header.Get("Last-Event-ID")); raw != "" {
		if n, err := strconv.ParseUint(raw, 10, 64); err == nil {
			return n
		}
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("afterSeq")); raw != "" {
		if n, err := strconv.ParseUint(raw, 10, 64); err == nil {
			return n
		}
	}
	return 0
}

func writeSSEFrame(w http.ResponseWriter, flusher http.Flusher, canFlush bool, ev control.OperationStreamEvent) bool {
	var rcPtr *phaseReceiptPayload
	if ev.Receipt != nil {
		p := projectReceipt(*ev.Receipt)
		rcPtr = &p
	}
	frame := streamFramePayload{
		Seq:       ev.Seq,
		Event:     string(ev.Type),
		Operation: projectOperation(ev.Operation),
		Receipt:   rcPtr,
	}
	raw, err := json.Marshal(frame)
	if err != nil {
		return false
	}
	var sb strings.Builder
	if ev.Type == control.StreamEventHandoverRestarting {
		sb.WriteString("retry: 1500\n")
	}
	if ev.Seq > 0 {
		sb.WriteString(fmt.Sprintf("id: %d\n", ev.Seq))
	}
	sb.WriteString("event: ")
	sb.WriteString(string(ev.Type))
	sb.WriteString("\ndata: ")
	sb.Write(raw)
	sb.WriteString("\n\n")

	if _, err := io.WriteString(w, sb.String()); err != nil {
		return false
	}
	if canFlush {
		flusher.Flush()
	}
	return true
}

func projectSource(v control.SourceView) sourcePayload {
	out := sourcePayload{
		NodeID:         v.NodeID,
		Mode:           v.Mode,
		EffectiveURL:   v.EffectiveURL,
		CustomFeedURL:  v.CustomFeedURL,
		Channel:        v.Channel,
		AuthMode:       v.AuthMode,
		SecretResource: v.SecretResource,
		HasCredentials: v.HasCredentials,
		TrustedKeyIDs:  v.TrustedKeyIDs,
		LastSequence:   v.LastSequence,
	}
	if v.UpdatedAt != nil {
		out.UpdatedAt = v.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return out
}

func projectTarget(tv control.TargetView) targetPayload {
	cached := tv.CachedVersions
	if cached == nil {
		cached = []string{}
	}
	var rem *remoteWebhookPayload
	if tv.Remote != nil {
		rem = &remoteWebhookPayload{
			ApplyWebhookURL:    tv.Remote.ApplyWebhookURL,
			RollbackWebhookURL: tv.Remote.RollbackWebhookURL,
			StatusProbeURL:     tv.Remote.StatusProbeURL,
			VersionProbeURL:    tv.Remote.VersionProbeURL,
			VersionJSONPath:    tv.Remote.VersionJSONPath,
			AuthMode:           tv.Remote.AuthMode,
			SecretResource:     tv.Remote.SecretResource,
			HasHMACSecret:      tv.Remote.HasHMACSecret,
		}
	}
	out := targetPayload{
		TargetID:           tv.TargetID,
		DisplayName:        tv.DisplayName,
		Component:          tv.Component,
		Driver:             string(tv.Driver),
		BatchOrder:         tv.BatchOrder,
		CurrentVersion:     tv.CurrentVersion,
		PreviousVersion:    tv.PreviousVersion,
		CachedVersions:     cached,
		Persisted:          tv.Persisted,
		MatchProfile:       tv.MatchProfile,
		MatchOS:            tv.MatchOS,
		MatchArch:          tv.MatchArch,
		MatchLabels:        tv.MatchLabels,
		ManagedDaemons:     tv.ManagedDaemons,
		ServeStatic:        tv.ServeStatic,
		SpaFallback:        tv.SpaFallback,
		ReloadHint:         tv.ReloadHint,
		RetainGenerations:  tv.RetainGenerations,
		Remote:             rem,
		Hooks:              tv.Hooks,
		UpdatedByAccountID: tv.UpdatedByAccountID,
	}
	if !tv.UpdatedAt.IsZero() {
		out.UpdatedAt = tv.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return out
}

func projectReceipt(rc release.PhaseReceipt) phaseReceiptPayload {
	return phaseReceiptPayload{
		OperationID:      rc.OperationID,
		TargetID:         rc.TargetID,
		Component:        rc.Component,
		Driver:           string(rc.Driver),
		Seq:              rc.Seq,
		Phase:            string(rc.Phase),
		Status:           string(rc.Status),
		Percent:          rc.Percent,
		DownloadedBytes:  rc.DownloadedBytes,
		TotalBytes:       rc.TotalBytes,
		SpeedBytesPerSec: rc.SpeedBytesPerSec,
		StepCurrent:      rc.StepCurrent,
		StepTotal:        rc.StepTotal,
		ActiveURL:        rc.ActiveURL,
		ExitCode:         rc.ExitCode,
		ProbeStreak:      rc.ProbeStreak,
		ObservedVersion:  rc.ObservedVersion,
		ReasonCode:       rc.ReasonCode,
		Summary:          rc.Summary,
		LeaseSeconds:     rc.LeaseSeconds,
		Timestamp:        rc.Timestamp.UTC().Format(time.RFC3339),
		DurationMs:       rc.DurationMs,
	}
}

func projectOperation(op control.OperationRecord) operationPayload {
	targets := make([]targetProgressPayload, 0, len(op.Targets))
	for _, t := range op.Targets {
		tp := targetProgressPayload{
			TargetID:         t.TargetID,
			Component:        t.Component,
			Driver:           string(t.Driver),
			BatchIndex:       t.BatchIndex,
			FromVersion:      t.FromVersion,
			TargetVersion:    t.TargetVersion,
			ResourceID:       t.ResourceID,
			Phase:            string(t.Phase),
			Status:           t.Status,
			Percent:          t.Percent,
			DownloadedBytes:  t.DownloadedBytes,
			TotalBytes:       t.TotalBytes,
			SpeedBytesPerSec: t.SpeedBytesPerSec,
			ActiveURL:        t.ActiveURL,
			ObservedVersion:  t.ObservedVersion,
			ReasonCode:       t.ReasonCode,
			Summary:          t.Summary,
			UpdatedAt:        t.UpdatedAt.UTC().Format(time.RFC3339),
		}
		if t.LeaseExpiresAt != nil && !t.LeaseExpiresAt.IsZero() {
			tp.LeaseExpiresAt = t.LeaseExpiresAt.UTC().Format(time.RFC3339)
		}
		targets = append(targets, tp)
	}
	receipts := make([]phaseReceiptPayload, 0, len(op.Receipts))
	for _, rc := range op.Receipts {
		receipts = append(receipts, projectReceipt(rc))
	}
	out := operationPayload{
		OperationID:     op.OperationID,
		Action:          op.Action,
		Channel:         op.Channel,
		FromVersion:     op.FromVersion,
		TargetVersion:   op.TargetVersion,
		Status:          op.Status,
		CurrentBatch:    op.CurrentBatch,
		TotalBatches:    op.TotalBatches,
		Percent:         op.Percent,
		CancelRequested: op.CancelRequested,
		LastReceiptSeq:  op.LastReceiptSeq,
		FailureReason:   op.FailureReason,
		ActorAccountID:  op.ActorAccountID,
		Targets:         targets,
		Receipts:        receipts,
		CreatedAt:       op.CreatedAt.UTC().Format(time.RFC3339),
	}
	if op.CompletedAt != nil {
		out.CompletedAt = op.CompletedAt.UTC().Format(time.RFC3339)
	}
	return out
}

func writeOutcomeError[T any](resp transport.Responder, w http.ResponseWriter, r *http.Request, res control.Result[T]) {
	cat := locales.Catalog()
	switch res.Outcome {
	case control.OutcomeUnauthorizedCallback:
		transport.WriteError(resp, w, r, cat, http.StatusUnauthorized, "systemupdate.unauthorized_callback", nil)
	case control.OutcomeInvalidSource:
		transport.WriteError(resp, w, r, cat, http.StatusUnprocessableEntity, "systemupdate.invalid_source", nil)
	case control.OutcomeInvalidVersion:
		transport.WriteError(resp, w, r, cat, http.StatusUnprocessableEntity, "systemupdate.invalid_version", nil)
	case control.OutcomeInvalidTarget:
		transport.WriteError(resp, w, r, cat, http.StatusUnprocessableEntity, "systemupdate.invalid_target", nil)
	case control.OutcomeScriptNotAllowed:
		transport.WriteError(resp, w, r, cat, http.StatusUnprocessableEntity, "systemupdate.script_not_allowed", nil)
	case control.OutcomeInvalidFeedback:
		transport.WriteError(resp, w, r, cat, http.StatusUnprocessableEntity, "systemupdate.invalid_feedback", nil)
	case control.OutcomeBlockedAddress:
		transport.WriteError(resp, w, r, cat, http.StatusUnprocessableEntity, "systemupdate.blocked_address", nil)
	case control.OutcomeAmbiguousResource:
		transport.WriteError(resp, w, r, cat, http.StatusUnprocessableEntity, "systemupdate.ambiguous_resource", nil)
	case control.OutcomeTargetMissing:
		transport.WriteError(resp, w, r, cat, http.StatusUnprocessableEntity, "systemupdate.target_missing", map[string]any{"target": res.TargetPlatform})
	case control.OutcomeVersionNotFound:
		transport.WriteError(resp, w, r, cat, http.StatusNotFound, "systemupdate.version_not_found", map[string]any{"version": res.Version})
	case control.OutcomeTargetNotFound:
		transport.WriteError(resp, w, r, cat, http.StatusNotFound, "systemupdate.target_not_found", nil)
	case control.OutcomeOperationNotFound:
		transport.WriteError(resp, w, r, cat, http.StatusNotFound, "systemupdate.operation_not_found", nil)
	case control.OutcomeBundleNotHosted:
		transport.WriteError(resp, w, r, cat, http.StatusNotFound, "systemupdate.bundle_not_hosted", nil)
	case control.OutcomeSourceNotConfigured:
		transport.WriteError(resp, w, r, cat, http.StatusConflict, "systemupdate.source_not_configured", nil)
	case control.OutcomeHostNotManaged:
		transport.WriteError(resp, w, r, cat, http.StatusConflict, "systemupdate.host_not_managed", nil)
	case control.OutcomeOperationBusy:
		transport.WriteError(resp, w, r, cat, http.StatusConflict, "systemupdate.operation_busy", nil)
	case control.OutcomeOperationNotCancellable:
		transport.WriteError(resp, w, r, cat, http.StatusConflict, "systemupdate.operation_not_cancellable", nil)
	case control.OutcomeAlreadyOnVersion:
		transport.WriteError(resp, w, r, cat, http.StatusConflict, "systemupdate.already_on_version", nil)
	case control.OutcomeActionDirectionMismatch:
		transport.WriteError(resp, w, r, cat, http.StatusConflict, "systemupdate.action_direction_mismatch", nil)
	case control.OutcomeUpgradeBaseTooOld:
		transport.WriteError(resp, w, r, cat, http.StatusConflict, "systemupdate.upgrade_base_too_old", map[string]any{"minVersion": res.MinUpgradeFrom})
	case control.OutcomeUpgradeBlockedSource:
		transport.WriteError(resp, w, r, cat, http.StatusConflict, "systemupdate.upgrade_blocked_source", nil)
	case control.OutcomeReleaseRetracted:
		transport.WriteError(resp, w, r, cat, http.StatusConflict, "systemupdate.release_retracted", nil)
	case control.OutcomeRolloutHold:
		transport.WriteError(resp, w, r, cat, http.StatusConflict, "systemupdate.rollout_hold", nil)
	case control.OutcomeIncompatiblePeer:
		transport.WriteError(resp, w, r, cat, http.StatusConflict, "systemupdate.incompatible_peer", map[string]any{
			"peer":       res.PeerComponent,
			"constraint": res.PeerConstraint,
		})
	case control.OutcomeRollbackBlockedBySchema:
		transport.WriteError(resp, w, r, cat, http.StatusConflict, "systemupdate.rollback_blocked_by_schema", map[string]any{"minRollbackVersion": res.MinRollbackVersion})
	case control.OutcomePreUpdateBackupFailed:
		if res.Err != nil {
			transport.ReportResult(r.Context(), transport.Failure(res.Err))
		}
		transport.WriteError(resp, w, r, cat, http.StatusConflict, "systemupdate.pre_update_backup_failed", nil)
	case control.OutcomeUntrustedSignature:
		transport.WriteError(resp, w, r, cat, http.StatusBadGateway, "systemupdate.untrusted_signature", nil)
	case control.OutcomeFeedExpired:
		transport.WriteError(resp, w, r, cat, http.StatusBadGateway, "systemupdate.feed_expired", nil)
	case control.OutcomeInvalidContract:
		transport.WriteError(resp, w, r, cat, http.StatusBadGateway, "systemupdate.invalid_contract", nil)
	case control.OutcomeScriptExecutionFailed:
		transport.WriteError(resp, w, r, cat, http.StatusBadGateway, "systemupdate.script_execution_failed", nil)
	case control.OutcomeFeedUnavailable:
		if res.Err != nil {
			transport.ReportResult(r.Context(), transport.Failure(res.Err))
		}
		transport.WriteError(resp, w, r, cat, http.StatusServiceUnavailable, "systemupdate.feed_unavailable", nil)
	default:
		if res.Err != nil {
			transport.ReportResult(r.Context(), transport.Failure(res.Err))
		}
		transport.WriteError(resp, w, r, cat, http.StatusServiceUnavailable, "systemupdate.service_unavailable", nil)
	}
}
