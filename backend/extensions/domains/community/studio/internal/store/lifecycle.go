package store

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
)

// ExportAccountData collects an account's creator studio drafts, schedules, templates,
// blocked words, experiments, copyrights, exports, and DMCA claims for dataexport.sources@1.
func (s *StudioStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	accountID = strings.TrimSpace(accountID)
	ds, err := s.store()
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

	authorFilter := datastore.Eq("authorAccountId", accountID)

	var drafts []draftDoc
	if err := ds.Collection(colDrafts).Find(ctx, authorFilter, datastore.FindOptions{}, &drafts); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range drafts {
		bundle.Drafts = append(bundle.Drafts, toAPIDraft(d))
	}

	var scheds []scheduleDoc
	if err := ds.Collection(colSchedules).Find(ctx, authorFilter, datastore.FindOptions{}, &scheds); err != nil {
		return api.ExportBundle{}, err
	}
	for _, sc := range scheds {
		bundle.Schedules = append(bundle.Schedules, toAPISchedule(sc))
	}

	var reps []sourceReplacementDoc
	if err := ds.Collection(colSourceReplacements).Find(ctx, authorFilter, datastore.FindOptions{}, &reps); err != nil {
		return api.ExportBundle{}, err
	}
	for _, r := range reps {
		bundle.SourceReplacements = append(bundle.SourceReplacements, toAPISourceReplacement(r))
	}

	var exps []coverExperimentDoc
	if err := ds.Collection(colCoverExperiments).Find(ctx, authorFilter, datastore.FindOptions{}, &exps); err != nil {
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
	if err := ds.Collection(colCopyrightDeclarations).Find(ctx, authorFilter, datastore.FindOptions{}, &decls); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range decls {
		bundle.Copyrights = append(bundle.Copyrights, toAPICopyrightDecl(d))
	}

	var exts []reportExportDoc
	if err := ds.Collection(colReportExports).Find(ctx, authorFilter, datastore.FindOptions{}, &exts); err != nil {
		return api.ExportBundle{}, err
	}
	for _, e := range exts {
		bundle.ReportExports = append(bundle.ReportExports, toAPIReportExport(e))
	}

	var claims []dmcaClaimDoc
	if err := ds.Collection(colDMCAClaims).Find(ctx, datastore.Eq("claimantAccountId", accountID), datastore.FindOptions{}, &claims); err != nil {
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
	ds, err := s.store()
	if err != nil {
		return err
	}
	authorFilter := datastore.Eq("authorAccountId", accountID)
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
		if _, err := ds.Collection(colName).DeleteMany(ctx, authorFilter); err != nil {
			return err
		}
	}
	if _, err := ds.Collection(colCollisionAlerts).DeleteMany(ctx, datastore.Eq("ownerAccountId", accountID)); err != nil {
		return err
	}
	if s.blockedWordsCache != nil {
		s.blockedWordsCache.Delete(accountID)
	}
	return nil
}
