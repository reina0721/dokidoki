package store

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func decodeAll[T any](ctx context.Context, col *mongo.Collection, filter bson.M, dst *[]T) error {
	cur, err := col.Find(ctx, filter)
	if err != nil {
		return err
	}
	defer func() {
		// Cursor close failure after draining records does not invalidate decoded items.
		_ = cur.Close(ctx)
	}()
	return cur.All(ctx, dst)
}

// ExportAccountData collects an account's creator studio drafts, schedules, templates,
// blocked words, experiments, copyrights, exports, and DMCA claims for dataexport.sources@1.
func (s *StudioStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	accountID = strings.TrimSpace(accountID)
	db, err := s.database()
	if err != nil {
		return api.ExportBundle{}, err
	}
	bundle := api.ExportBundle{
		Drafts:             []api.Draft{},
		Schedules:          []api.Schedule{},
		SourceReplacements: []api.SourceReplacement{},
		CoverExperiments:   []api.CoverExperiment{},
		BlockedWords:       []string{},
		Copyrights:         []api.CopyrightDeclaration{},
		ReportExports:      []api.ReportExport{},
		DMCAClaims:         []api.DMCAClaim{},
	}

	var drafts []draftDoc
	if err := decodeAll(ctx, s.readCol(db, colDrafts), bson.M{"authorAccountId": accountID}, &drafts); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range drafts {
		bundle.Drafts = append(bundle.Drafts, toAPIDraft(d))
	}

	var scheds []scheduleDoc
	if err := decodeAll(ctx, s.readCol(db, colSchedules), bson.M{"authorAccountId": accountID}, &scheds); err != nil {
		return api.ExportBundle{}, err
	}
	for _, sc := range scheds {
		bundle.Schedules = append(bundle.Schedules, toAPISchedule(sc))
	}

	var reps []sourceReplacementDoc
	if err := decodeAll(ctx, s.readCol(db, colSourceReplacements), bson.M{"authorAccountId": accountID}, &reps); err != nil {
		return api.ExportBundle{}, err
	}
	for _, r := range reps {
		bundle.SourceReplacements = append(bundle.SourceReplacements, toAPISourceReplacement(r))
	}

	var exps []coverExperimentDoc
	if err := decodeAll(ctx, s.readCol(db, colCoverExperiments), bson.M{"authorAccountId": accountID}, &exps); err != nil {
		return api.ExportBundle{}, err
	}
	for _, e := range exps {
		bundle.CoverExperiments = append(bundle.CoverExperiments, toAPICoverExperiment(e))
	}

	if tpl, err := s.GetWatermarkTemplate(ctx, accountID); err == nil {
		bundle.WatermarkTemplate = &tpl
	}
	if bw, err := s.GetBlockedWords(ctx, accountID); err == nil {
		bundle.BlockedWords = bw.Words
	}

	var decls []copyrightDeclDoc
	if err := decodeAll(ctx, s.readCol(db, colCopyrightDeclarations), bson.M{"authorAccountId": accountID}, &decls); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range decls {
		bundle.Copyrights = append(bundle.Copyrights, toAPICopyrightDecl(d))
	}

	var exts []reportExportDoc
	if err := decodeAll(ctx, s.readCol(db, colReportExports), bson.M{"authorAccountId": accountID}, &exts); err != nil {
		return api.ExportBundle{}, err
	}
	for _, e := range exts {
		bundle.ReportExports = append(bundle.ReportExports, toAPIReportExport(e))
	}

	var claims []dmcaClaimDoc
	if err := decodeAll(ctx, s.readCol(db, colDMCAClaims), bson.M{"claimantAccountId": accountID}, &claims); err != nil {
		return api.ExportBundle{}, err
	}
	for _, c := range claims {
		bundle.DMCAClaims = append(bundle.DMCAClaims, toAPIDMCAClaim(c))
	}

	return bundle, nil
}

// CleanupAccountData deletes private studio drafts, schedules, templates, blocked words,
// and report exports during cooling-off account anonymization (accounts.cleanup@1).
func (s *StudioStore) CleanupAccountData(ctx context.Context, accountID string) error {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return nil
	}
	db, err := s.database()
	if err != nil {
		return err
	}
	for _, colName := range []string{
		colDrafts,
		colDraftVersions,
		colSchedules,
		colWatermarkTemplates,
		colBlockedWords,
		colInteractionItems,
		colReportExports,
		colCoverExperiments,
	} {
		if _, err := s.primaryCol(db, colName).DeleteMany(ctx, bson.M{"authorAccountId": accountID}); err != nil {
			return err
		}
	}
	if _, err := s.primaryCol(db, colCollisionAlerts).DeleteMany(ctx, bson.M{"ownerAccountId": accountID}); err != nil {
		return err
	}
	if s.blockedWordsCache != nil {
		s.blockedWordsCache.Delete(accountID)
	}
	return nil
}
