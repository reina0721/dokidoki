// Package contributions builds passive dataexport.sources@1 and accounts.cleanup@1
// hooks owned by domains.studio without JSON-tagged business structs.
package contributions

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
)

// NewExportSource builds the dataexport.sources@1 contributor for ID "studio".
func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "studio",
		Filename: "studio-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			if st == nil {
				return []byte(`{"drafts":[],"schedules":[],"sourceReplacements":[],"coverExperiments":[],"blockedWords":[],"copyrights":[],"reportExports":[],"dmcaClaims":[]}`), nil
			}
			bundle, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			return marshalExportBundle(bundle)
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 contributor for ID "studio".
func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "studio",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			if st == nil {
				return nil
			}
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}

func marshalExportBundle(b api.ExportBundle) ([]byte, error) {
	drafts := make([]map[string]any, 0, len(b.Drafts))
	for _, d := range b.Drafts {
		drafts = append(drafts, map[string]any{
			"draftId":        d.DraftID,
			"kind":           d.Kind,
			"title":          d.Title,
			"summary":        d.Summary,
			"body":           d.Body,
			"coverAssetKey":  d.CoverAssetKey,
			"partition":      d.Partition,
			"subPartition":   d.SubPartition,
			"visibility":     d.Visibility,
			"tags":           d.Tags,
			"mediaKeys":      d.MediaKeys,
			"status":         d.Status,
			"currentVersion": d.CurrentVersion,
			"createdAt":      d.CreatedAt,
			"updatedAt":      d.UpdatedAt,
		})
	}
	schedules := make([]map[string]any, 0, len(b.Schedules))
	for _, s := range b.Schedules {
		schedules = append(schedules, map[string]any{
			"scheduleId":  s.ScheduleID,
			"kind":        s.Kind,
			"targetId":    s.TargetID,
			"draftId":     s.DraftID,
			"title":       s.Title,
			"scheduledAt": s.ScheduledAt,
			"status":      s.Status,
			"publishedId": s.PublishedID,
			"createdAt":   s.CreatedAt,
			"updatedAt":   s.UpdatedAt,
			"publishedAt": s.PublishedAt,
		})
	}
	replacements := make([]map[string]any, 0, len(b.SourceReplacements))
	for _, r := range b.SourceReplacements {
		replacements = append(replacements, map[string]any{
			"replacementId": r.ReplacementID,
			"videoUuid":     r.VideoUUID,
			"videoId":       r.VideoID,
			"shortCode":     r.ShortCode,
			"changeSummary": r.ChangeSummary,
			"status":        r.Status,
			"createdAt":     r.CreatedAt,
			"reviewedAt":    r.ReviewedAt,
		})
	}
	experiments := make([]map[string]any, 0, len(b.CoverExperiments))
	for _, e := range b.CoverExperiments {
		experiments = append(experiments, map[string]any{
			"experimentId":     e.ExperimentID,
			"workKind":         e.WorkKind,
			"workRef":          e.WorkRef,
			"variantACoverKey": e.VariantACoverKey,
			"variantBCoverKey": e.VariantBCoverKey,
			"targetSampleSize": e.TargetSampleSize,
			"status":           e.Status,
			"exposuresA":       e.ExposuresA,
			"clicksA":          e.ClicksA,
			"exposuresB":       e.ExposuresB,
			"clicksB":          e.ClicksB,
			"winnerVariant":    e.WinnerVariant,
			"createdAt":        e.CreatedAt,
			"concludedAt":      e.ConcludedAt,
		})
	}
	var watermark map[string]any
	if b.WatermarkTemplate != nil {
		watermark = map[string]any{
			"enabled":       b.WatermarkTemplate.Enabled,
			"position":      b.WatermarkTemplate.Position,
			"text":          b.WatermarkTemplate.Text,
			"imageAssetKey": b.WatermarkTemplate.ImageAssetKey,
			"opacity":       b.WatermarkTemplate.Opacity,
			"scale":         b.WatermarkTemplate.Scale,
			"updatedAt":     b.WatermarkTemplate.UpdatedAt,
		}
	}
	copyrights := make([]map[string]any, 0, len(b.Copyrights))
	for _, c := range b.Copyrights {
		copyrights = append(copyrights, map[string]any{
			"workKind":     c.WorkKind,
			"workRef":      c.WorkRef,
			"declaration":  c.Declaration,
			"ccLicense":    c.CCLicense,
			"sourceAuthor": c.SourceAuthor,
			"sourceUrl":    c.SourceURL,
			"updatedAt":    c.UpdatedAt,
		})
	}
	exports := make([]map[string]any, 0, len(b.ReportExports))
	for _, x := range b.ReportExports {
		exports = append(exports, map[string]any{
			"exportId":    x.ExportID,
			"format":      x.Format,
			"range":       x.Range,
			"status":      x.Status,
			"sizeBytes":   x.SizeBytes,
			"createdAt":   x.CreatedAt,
			"completedAt": x.CompletedAt,
		})
	}
	claims := make([]map[string]any, 0, len(b.DMCAClaims))
	for _, c := range b.DMCAClaims {
		claims = append(claims, map[string]any{
			"claimId":          c.ClaimID,
			"targetWorkKind":   c.TargetWorkKind,
			"targetWorkRef":    c.TargetWorkRef,
			"claimBasis":       c.ClaimBasis,
			"evidenceSnapshot": c.EvidenceSnapshot,
			"attachmentKeys":   c.AttachmentKeys,
			"status":           c.Status,
			"createdAt":        c.CreatedAt,
			"resolvedAt":       c.ResolvedAt,
		})
	}
	payload := map[string]any{
		"drafts":             drafts,
		"schedules":          schedules,
		"sourceReplacements": replacements,
		"coverExperiments":   experiments,
		"watermarkTemplate":  watermark,
		"blockedWords":       b.BlockedWords,
		"copyrights":         copyrights,
		"reportExports":      exports,
		"dmcaClaims":         claims,
	}
	return json.MarshalIndent(payload, "", "  ")
}
