package engine

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
)

// Static owner-declared audit actions (compile-time literals required by arch guard).
var (
	auditWordCreate        = audit.Define("moderation.sensitive_word.create")
	auditWordImport        = audit.Define("moderation.sensitive_word.import")
	auditWordUpdate        = audit.Define("moderation.sensitive_word.update")
	auditWordDelete        = audit.Define("moderation.sensitive_word.delete")
	auditCaseClaim         = audit.Define("moderation.case.claim")
	auditCaseRelease       = audit.Define("moderation.case.release")
	auditCaseResolve       = audit.Define("moderation.case.resolve")
	auditCaseReopen        = audit.Define("moderation.case.reopen")
	auditQADraw            = audit.Define("moderation.qa_sample.draw")
	auditQAReview          = audit.Define("moderation.qa_sample.review")
	auditCapabilitySet     = audit.Define("moderation.capability.set")
	auditCapabilityRevoke  = audit.Define("moderation.capability.revoke")
	auditCreditAdjust      = audit.Define("moderation.credit.adjust")
	auditAppealResolve     = audit.Define("moderation.appeal.resolve")
	auditJuryCaseCreate    = audit.Define("moderation.jury_case.create")
	auditJuryCaseSettle    = audit.Define("moderation.jury_case.settle")
	auditJuryCaseOverride  = audit.Define("moderation.jury_case.override")
	auditNoteOverride      = audit.Define("moderation.community_note.override")
)

// targetAuditRef converts a runtime targetKind into a statically typed audit.Ref literal.
func targetAuditRef(targetKind, targetID string) audit.Reference {
	if targetID == "" {
		return audit.Reference{}
	}
	switch strings.ToLower(strings.TrimSpace(targetKind)) {
	case "video":
		return audit.Ref("video", targetID)
	case "moment":
		return audit.Ref("moment", targetID)
	case "article":
		return audit.Ref("article", targetID)
	case "comment":
		return audit.Ref("comment", targetID)
	case "danmaku":
		return audit.Ref("danmaku", targetID)
	case "post":
		return audit.Ref("post", targetID)
	case "favorite":
		return audit.Ref("favorite", targetID)
	case "user":
		return audit.Ref("user", targetID)
	default:
		return audit.Ref("target", targetID)
	}
}

func (s *Service) emitAudit(ctx context.Context, action audit.Action, actorID string, object audit.Reference, outcome audit.Outcome) {
	if s == nil || s.audit == nil {
		return
	}
	var actor audit.Reference
	if actorID != "" {
		actor = audit.UUID(actorID)
	}
	// Audit emission failure must not roll back an already committed moderation decision.
	_ = audit.Emit(ctx, s.audit, audit.Event{
		Action:  action,
		Actor:   actor,
		Object:  object,
		Outcome: outcome,
	})
}
