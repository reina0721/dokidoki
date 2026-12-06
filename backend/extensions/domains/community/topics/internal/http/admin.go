package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/api"
)

func (h Handlers) adminAssignHost(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	topic, ok := h.requireTopic(w, r)
	if !ok {
		return
	}
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_uid")
		return
	}

	event := audit.Event{
		Action:  audit.Define("topics.host.assign"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("topic", topic.TopicID),
		Outcome: audit.Succeeded,
	}

	if h.Accounts == nil {
		event.Outcome = audit.Failed
		// Audit emission is non-fatal when account directory is unavailable during host assignment.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "topics.service_unavailable")
		return
	}
	target, found, accErr := h.Accounts.ByUID(r.Context(), uid)
	if accErr != nil {
		event.Outcome = audit.Failed
		// Audit emission is non-fatal when account lookup fails during host assignment.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "topics.service_unavailable")
		return
	}
	if !found || target.AccountID == "" {
		event.Outcome = audit.Denied
		// Audit emission is non-fatal when host assignment targets a missing account.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "topics.account_not_found")
		return
	}

	cfg := h.settings(r.Context())
	saved, changed, err := h.Store.AssignHost(r.Context(), api.AssignHostInput{
		TopicID:             topic.TopicID,
		AccountID:           target.AccountID,
		UID:                 target.UID,
		AssignedByAccountID: p.AccountID,
		MaxHosts:            cfg.MaxHostsPerTopic,
		Now:                 h.nowMillis(),
	})
	switch {
	case err == nil:
		if !changed {
			event.Outcome = audit.Unchanged
		}
		// Audit emission is non-fatal after host assignment commit succeeds.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, h.buildTopicDetail(r.Context(), saved, &p, nil))
	case errors.Is(err, api.ErrTopicNotFound):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for missing topic host assignment attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "topics.not_found")
	case errors.Is(err, api.ErrHostLimitReached):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal when topic host quota blocks assignment.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "topics.host_limit_reached")
	default:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on host assignment storage failures.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "topics.service_unavailable")
	}
}

func (h Handlers) adminRevokeHost(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	topic, ok := h.requireTopic(w, r)
	if !ok {
		return
	}
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_uid")
		return
	}

	saved, err := h.Store.RevokeHost(r.Context(), topic.TopicID, uid, h.nowMillis())
	event := audit.Event{
		Action:  audit.Define("topics.host.revoke"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("topic", topic.TopicID),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		// Audit emission is non-fatal after host revocation commit succeeds.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, h.buildTopicDetail(r.Context(), saved, &p, nil))
	case errors.Is(err, api.ErrTopicNotFound):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for missing topic host revocation attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "topics.not_found")
	case errors.Is(err, api.ErrHostNotFound):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal when revoking a user who is not a host.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "topics.host_not_found")
	default:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on host revocation storage failures.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "topics.service_unavailable")
	}
}
