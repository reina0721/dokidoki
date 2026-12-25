package factorhttp

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
)

type AccountSummary = domain.AccountSummary

type AccountDirectory interface {
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
}

type GovernanceGuard interface {
	CheckTargetAction(ctx context.Context, actorAccountID string, targetUID int64, action string) (string, error)
}

type AdminFactorOperations interface {
	AdminForceDisable2FA(ctx context.Context, actorAccountID, targetAccountID string) error
}

type AdminDeps struct {
	Accounts   AccountDirectory
	Governance GovernanceGuard
	Statements api.ReceiptReview
	Audit      audit.Recorder
	Clock      clock.Source
	AdminOps   AdminFactorOperations
}

type AdminTwoFactorStatusData struct {
	AccountID string `json:"accountId"`
	UID       int64  `json:"uid"`
	Enabled   bool   `json:"enabled"`
	Method    string `json:"method"`
	CreatedAt string `json:"createdAt,omitempty"`
}

type DeliveryReceiptData struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Outcome     string `json:"outcome"`
	Restoration string `json:"restoration"`
	ReservedAt  string `json:"reservedAt"`
	Revision    int64  `json:"revision"`
}

type DeliveryReceiptsListData struct {
	Before    string                `json:"before"`
	Items     []DeliveryReceiptData `json:"items"`
	NextAfter string                `json:"nextAfter,omitempty"`
}

type AckDeliveryRequest struct {
	Before   string `json:"before"`
	Revision int64  `json:"revision"`
}

type AckDeliveryData struct {
	ID           string `json:"id"`
	Acknowledged bool   `json:"acknowledged"`
}

func AddAdmin(out transport.Routes, guard Guard, resp transport.Responder, state State, deps AdminDeps) error {
	addPermRoute := func(method, path, permission string, h http.HandlerFunc) error {
		id := method + " " + path
		return out.AddRoute(transport.Route{
			ID:             id,
			Method:         method,
			Path:           path,
			Permission:     permission,
			OperationOwner: "verification",
			OperationName:  id,
			Handle:         h,
		})
	}

	if err := addPermRoute(http.MethodGet, "/api/v1/admin/users/{uid}/2fa", "admin.users.read",
		guard.RequirePermission("admin.users.read", func(w http.ResponseWriter, r *http.Request, _ access.Principal) {
			w.Header().Set("Cache-Control", "no-store")
			uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
			if err != nil || uid <= 0 {
				writeError(resp, w, r, http.StatusUnprocessableEntity, "verification.invalid_input")
				return
			}
			if deps.Accounts == nil || state == nil {
				writeError(resp, w, r, http.StatusServiceUnavailable, "verification.service_unavailable")
				return
			}
			acc, found, err := deps.Accounts.ByUID(r.Context(), uid)
			if err != nil {
				writeError(resp, w, r, http.StatusServiceUnavailable, "verification.service_unavailable")
				return
			}
			if !found {
				writeError(resp, w, r, http.StatusNotFound, "verification.account_not_found")
				return
			}
			st := state.StateBySession(r.Context(), acc.AccountID, "")
			outData := AdminTwoFactorStatusData{
				AccountID: acc.AccountID,
				UID:       acc.UID,
				Enabled:   false,
				Method:    "none",
			}
			switch st.Condition {
			case api.FactorDisabled:
			case api.FactorEmailEnabled:
				outData.Enabled = true
				outData.Method = "email"
			case api.FactorTOTPEnabled:
				outData.Enabled = true
				outData.Method = "totp"
				if st.Created != nil && *st.Created > 0 {
					outData.CreatedAt = time.UnixMilli(*st.Created).UTC().Format(time.RFC3339)
				}
			case api.FactorAccountUnavailable, api.FactorSessionUnavailable:
				writeError(resp, w, r, http.StatusNotFound, "verification.account_not_found")
				return
			default:
				writeError(resp, w, r, http.StatusServiceUnavailable, "verification.service_unavailable")
				return
			}
			resp.OK(w, r, outData)
		}),
	); err != nil {
		return err
	}

	if err := addPermRoute(http.MethodDelete, "/api/v1/admin/users/{uid}/2fa", "admin.accounts.moderate",
		guard.RequireBearerOnly("admin.accounts.moderate", func(w http.ResponseWriter, r *http.Request, p access.Principal) {
			w.Header().Set("Cache-Control", "no-store")
			uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
			if err != nil || uid <= 0 {
				writeError(resp, w, r, http.StatusUnprocessableEntity, "verification.invalid_input")
				return
			}
			if deps.Accounts == nil || deps.AdminOps == nil {
				writeError(resp, w, r, http.StatusServiceUnavailable, "verification.service_unavailable")
				return
			}
			if deps.Governance != nil {
				violation, gErr := deps.Governance.CheckTargetAction(r.Context(), p.AccountID, uid, "factor_unbind")
				if gErr != nil {
					writeError(resp, w, r, http.StatusServiceUnavailable, "verification.service_unavailable")
					return
				}
				if violation != "" {
					status := http.StatusConflict
					if violation == "privilege_hierarchy_denied" {
						status = http.StatusForbidden
					}
					writeError(resp, w, r, status, "verification.origin_denied")
					return
				}
			}
			acc, found, err := deps.Accounts.ByUID(r.Context(), uid)
			if err != nil {
				writeError(resp, w, r, http.StatusServiceUnavailable, "verification.service_unavailable")
				return
			}
			if !found {
				writeError(resp, w, r, http.StatusNotFound, "verification.account_not_found")
				return
			}
			if err := deps.AdminOps.AdminForceDisable2FA(r.Context(), p.AccountID, acc.AccountID); err != nil {
				writeError(resp, w, r, http.StatusServiceUnavailable, "verification.service_unavailable")
				return
			}
			resp.NoContent(w, r)
		}),
	); err != nil {
		return err
	}

	if err := addPermRoute(http.MethodGet, "/api/v1/admin/mail-deliveries", "admin.operations.manage",
		guard.RequirePermission("admin.operations.manage", func(w http.ResponseWriter, r *http.Request, _ access.Principal) {
			w.Header().Set("Cache-Control", "no-store")
			if deps.Statements == nil {
				writeError(resp, w, r, http.StatusServiceUnavailable, "verification.service_unavailable")
				return
			}
			now := clock.Now(deps.Clock).UTC()
			cutoff := now
			if rawBefore := strings.TrimSpace(r.URL.Query().Get("before")); rawBefore != "" {
				parsed, err := time.Parse(time.RFC3339Nano, rawBefore)
				if err != nil || parsed.IsZero() {
					writeError(resp, w, r, http.StatusUnprocessableEntity, "verification.invalid_input")
					return
				}
				cutoff = parsed.UTC()
			}
			afterID := strings.TrimSpace(r.URL.Query().Get("afterId"))
			rows, err := deps.Statements.Pending(r.Context(), cutoff, afterID)
			if err != nil {
				writeError(resp, w, r, http.StatusServiceUnavailable, "verification.service_unavailable")
				return
			}
			const maxPage = 32
			var nextAfter string
			if len(rows) > maxPage {
				rows = rows[:maxPage]
				nextAfter = rows[maxPage-1].ID
			}
			items := make([]DeliveryReceiptData, 0, len(rows))
			for _, row := range rows {
				items = append(items, DeliveryReceiptData{
					ID:          row.ID,
					Kind:        row.Kind,
					Outcome:     row.Outcome,
					Restoration: row.Restoration,
					ReservedAt:  row.ReservedAt.UTC().Format(time.RFC3339Nano),
					Revision:    row.Revision,
				})
			}
			resp.OK(w, r, DeliveryReceiptsListData{
				Before:    cutoff.Format(time.RFC3339Nano),
				Items:     items,
				NextAfter: nextAfter,
			})
		}),
	); err != nil {
		return err
	}

	return addPermRoute(http.MethodPost, "/api/v1/admin/mail-deliveries/{deliveryId}/ack", "admin.operations.manage",
		guard.RequirePermission("admin.operations.manage", func(w http.ResponseWriter, r *http.Request, p access.Principal) {
			w.Header().Set("Cache-Control", "no-store")
			deliveryID := strings.TrimSpace(r.PathValue("deliveryId"))
			if deliveryID == "" {
				writeError(resp, w, r, http.StatusUnprocessableEntity, "verification.invalid_input")
				return
			}
			if deps.Statements == nil {
				writeError(resp, w, r, http.StatusServiceUnavailable, "verification.service_unavailable")
				return
			}
			var in AckDeliveryRequest
			if !resp.Decode(w, r, &in) {
				return
			}
			if in.Revision < 1 {
				writeError(resp, w, r, http.StatusUnprocessableEntity, "verification.invalid_input")
				return
			}
			cutoff := clock.Now(deps.Clock).UTC()
			if strings.TrimSpace(in.Before) != "" {
				parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(in.Before))
				if err != nil || parsed.IsZero() {
					writeError(resp, w, r, http.StatusUnprocessableEntity, "verification.invalid_input")
					return
				}
				cutoff = parsed.UTC()
			}
			acked, err := deps.Statements.Acknowledge(r.Context(), deliveryID, cutoff, in.Revision)
			event := audit.Event{
				Action:  audit.Define("verification.admin.mail_delivery.ack"),
				Actor:   audit.UUID(p.AccountID),
				Object:  audit.Ref("mail_delivery", deliveryID),
				Outcome: audit.Succeeded,
			}
			if err != nil {
				event.Outcome = audit.WriteFailure(err)
				_ = audit.Emit(r.Context(), deps.Audit, event)
				writeError(resp, w, r, http.StatusServiceUnavailable, "verification.service_unavailable")
				return
			}
			if !acked {
				event.Outcome = audit.Denied
				_ = audit.Emit(r.Context(), deps.Audit, event)
				writeError(resp, w, r, http.StatusConflict, "verification.invalid_input")
				return
			}
			_ = audit.Emit(r.Context(), deps.Audit, event)
			resp.OK(w, r, AckDeliveryData{ID: deliveryID, Acknowledged: true})
		}),
	)
}
