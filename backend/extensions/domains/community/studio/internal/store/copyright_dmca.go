package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
)

func (s *StudioStore) GetCopyrightDeclaration(ctx context.Context, workKind, workRef string) (api.CopyrightDeclaration, bool, error) {
	kind, ok := api.NormalizeDraftKind(workKind)
	ref := strings.TrimSpace(workRef)
	if !ok || ref == "" {
		return api.CopyrightDeclaration{}, false, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return api.CopyrightDeclaration{}, false, err
	}
	var doc copyrightDeclDoc
	err = ds.Collection(colCopyrightDeclarations).FindOne(
		ctx,
		datastore.And(datastore.Eq("workKind", kind), datastore.Eq("workRef", ref)),
		datastore.FindOneOptions{},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.CopyrightDeclaration{}, false, nil
	}
	if err != nil {
		return api.CopyrightDeclaration{}, false, err
	}
	return toAPICopyrightDecl(doc), true, nil
}

func (s *StudioStore) UpsertCopyrightDeclaration(ctx context.Context, decl api.CopyrightDeclaration) (api.CopyrightDeclaration, error) {
	kind, ok := api.NormalizeDraftKind(decl.WorkKind)
	declKind, declOK := api.NormalizeCopyrightDeclaration(decl.Declaration)
	cc, ccOK := api.NormalizeCCLicense(decl.CCLicense)
	ref := strings.TrimSpace(decl.WorkRef)
	authorID := strings.TrimSpace(decl.AuthorAccountID)
	if !ok || !declOK || !ccOK || ref == "" || authorID == "" {
		return api.CopyrightDeclaration{}, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return api.CopyrightDeclaration{}, err
	}
	col := ds.Collection(colCopyrightDeclarations)
	filter := datastore.And(datastore.Eq("workKind", kind), datastore.Eq("workRef", ref))
	var existing copyrightDeclDoc
	if err := col.FindOne(ctx, filter, datastore.FindOneOptions{}, &existing); err == nil {
		if existing.AuthorAccountID != "" && existing.AuthorAccountID != authorID {
			return api.CopyrightDeclaration{}, api.ErrForbidden
		}
	} else if !errors.Is(err, datastore.ErrNotFound) {
		return api.CopyrightDeclaration{}, err
	}
	now := s.nowMillis(decl.UpdatedAt)
	doc := copyrightDeclDoc{
		AuthorAccountID: authorID,
		WorkKind:        kind,
		WorkRef:         ref,
		Declaration:     declKind,
		CCLicense:       cc,
		SourceAuthor:    strings.TrimSpace(decl.SourceAuthor),
		SourceURL:       strings.TrimSpace(decl.SourceURL),
		UpdatedAt:       now,
	}
	_, err = col.UpdateOne(
		ctx,
		filter,
		datastore.NewMutation().
			Set("authorAccountId", doc.AuthorAccountID).
			Set("workKind", doc.WorkKind).
			Set("workRef", doc.WorkRef).
			Set("declaration", doc.Declaration).
			Set("ccLicense", doc.CCLicense).
			Set("sourceAuthor", doc.SourceAuthor).
			Set("sourceUrl", doc.SourceURL).
			Set("updatedAt", doc.UpdatedAt),
		true,
	)
	if err != nil {
		return api.CopyrightDeclaration{}, err
	}
	return toAPICopyrightDecl(doc), nil
}

func (s *StudioStore) UpsertFingerprint(ctx context.Context, rec api.FingerprintRecord) (api.FingerprintRecord, error) {
	kind, ok := api.NormalizeDraftKind(rec.WorkKind)
	ref := strings.TrimSpace(rec.WorkRef)
	authorID := strings.TrimSpace(rec.AuthorAccountID)
	if !ok || ref == "" || authorID == "" || (len(rec.KeyframeHashes) == 0 && len(rec.AudioSignature) == 0) {
		return api.FingerprintRecord{}, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return api.FingerprintRecord{}, err
	}
	now := s.nowMillis(rec.UpdatedAt)
	fpID := strings.TrimSpace(rec.FingerprintID)
	if fpID == "" {
		fpID, err = s.newID(now)
		if err != nil {
			return api.FingerprintRecord{}, err
		}
	}
	var updated fingerprintDoc
	err = ds.Collection(colFingerprints).FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("workKind", kind), datastore.Eq("workRef", ref)),
		datastore.NewMutation().
			Set("authorAccountId", authorID).
			Set("keyframeHashes", rec.KeyframeHashes).
			Set("audioSignature", rec.AudioSignature).
			Set("updatedAt", now).
			SetOnInsert("fingerprintId", fpID).
			SetOnInsert("workKind", kind).
			SetOnInsert("workRef", ref).
			SetOnInsert("createdAt", now),
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&updated,
	)
	if err != nil {
		return api.FingerprintRecord{}, err
	}
	return toAPIFingerprint(updated), nil
}

func (s *StudioStore) ListOtherFingerprints(ctx context.Context, excludeWorkKind, excludeWorkRef string, limit int) ([]api.FingerprintRecord, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	filter := datastore.Not(datastore.And(
		datastore.Eq("workKind", strings.ToLower(strings.TrimSpace(excludeWorkKind))),
		datastore.Eq("workRef", strings.TrimSpace(excludeWorkRef)),
	))
	var docs []fingerprintDoc
	if err := ds.Collection(colFingerprints).Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("updatedAt")},
		Limit: int64(limit),
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.FingerprintRecord, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIFingerprint(d))
	}
	return out, nil
}

func (s *StudioStore) CreateCollisionAlert(ctx context.Context, alert api.CollisionAlert) (api.CollisionAlert, error) {
	ds, err := s.store()
	if err != nil {
		return api.CollisionAlert{}, err
	}
	now := s.nowMillis(alert.CreatedAt)
	alertID, err := s.newID(now)
	if err != nil {
		return api.CollisionAlert{}, err
	}
	status := strings.TrimSpace(alert.Status)
	if status == "" {
		status = api.AlertStatusOpen
	}
	doc := collisionAlertDoc{
		AlertID:                alertID,
		OwnerAccountID:         strings.TrimSpace(alert.OwnerAccountID),
		SourceWorkKind:         strings.ToLower(strings.TrimSpace(alert.SourceWorkKind)),
		SourceWorkRef:          strings.TrimSpace(alert.SourceWorkRef),
		MatchedWorkKind:        strings.ToLower(strings.TrimSpace(alert.MatchedWorkKind)),
		MatchedWorkRef:         strings.TrimSpace(alert.MatchedWorkRef),
		MatchedAuthorAccountID: strings.TrimSpace(alert.MatchedAuthorAccountID),
		MinHammingDistance:     alert.MinHammingDistance,
		AudioSimilarity:        alert.AudioSimilarity,
		Status:                 status,
		CreatedAt:              now,
	}
	if err := ds.Collection(colCollisionAlerts).InsertOne(ctx, doc); err != nil {
		return api.CollisionAlert{}, err
	}
	return toAPICollisionAlert(doc), nil
}

func (s *StudioStore) ListCollisionAlerts(ctx context.Context, ownerAccountID string, page, pageSize int) ([]api.CollisionAlert, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := datastore.Eq("ownerAccountId", strings.TrimSpace(ownerAccountID))
	col := ds.Collection(colCollisionAlerts)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.CollisionAlert{}, 0, nil
	}
	var docs []collisionAlertDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("alertId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.CollisionAlert, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICollisionAlert(d))
	}
	return out, total, nil
}

func (s *StudioStore) CreateDMCAClaim(ctx context.Context, in api.CreateDMCAClaimInput) (api.DMCAClaim, error) {
	kind, ok := api.NormalizeDraftKind(in.TargetWorkKind)
	if !ok || strings.TrimSpace(in.ClaimantAccountID) == "" || strings.TrimSpace(in.TargetWorkRef) == "" ||
		strings.TrimSpace(in.ClaimantName) == "" || strings.TrimSpace(in.ClaimantContact) == "" ||
		strings.TrimSpace(in.ClaimBasis) == "" {
		return api.DMCAClaim{}, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return api.DMCAClaim{}, err
	}
	now := s.nowMillis(in.Now)
	claimID, err := s.newID(now)
	if err != nil {
		return api.DMCAClaim{}, err
	}
	doc := dmcaClaimDoc{
		ClaimID:               claimID,
		ClaimantAccountID:     strings.TrimSpace(in.ClaimantAccountID),
		ClaimantUID:           in.ClaimantUID,
		ClaimantName:          strings.TrimSpace(in.ClaimantName),
		ClaimantContact:       strings.TrimSpace(in.ClaimantContact),
		TargetWorkKind:        kind,
		TargetWorkRef:         strings.TrimSpace(in.TargetWorkRef),
		TargetAuthorAccountID: strings.TrimSpace(in.TargetAuthorAccountID),
		ClaimBasis:            strings.TrimSpace(in.ClaimBasis),
		EvidenceSnapshot:      strings.TrimSpace(in.EvidenceSnapshot),
		AttachmentKeys:        sanitizeStringSlice(in.AttachmentKeys),
		Status:                api.DMCAStatusOpen,
		CreatedAt:             now,
	}
	if err := ds.Collection(colDMCAClaims).InsertOne(ctx, doc); err != nil {
		return api.DMCAClaim{}, err
	}
	return toAPIDMCAClaim(doc), nil
}

func (s *StudioStore) ListMyDMCAClaims(ctx context.Context, claimantAccountID string, page, pageSize int) ([]api.DMCAClaim, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := datastore.Eq("claimantAccountId", strings.TrimSpace(claimantAccountID))
	col := ds.Collection(colDMCAClaims)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.DMCAClaim{}, 0, nil
	}
	var docs []dmcaClaimDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("claimId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.DMCAClaim, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIDMCAClaim(d))
	}
	return out, total, nil
}

func (s *StudioStore) ListAdminDMCAClaims(ctx context.Context, status string, page, pageSize int) ([]api.DMCAClaim, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := datastore.All()
	if st := strings.TrimSpace(status); st != "" && st != "all" {
		filter = datastore.Eq("status", st)
	}
	col := ds.Collection(colDMCAClaims)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.DMCAClaim{}, 0, nil
	}
	var docs []dmcaClaimDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Asc("createdAt"), datastore.Asc("claimId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.DMCAClaim, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIDMCAClaim(d))
	}
	return out, total, nil
}

func (s *StudioStore) ResolveDMCAClaim(ctx context.Context, claimID, status, resolutionNote, resolverID string, now int64) (api.DMCAClaim, error) {
	claimID = strings.TrimSpace(claimID)
	status = strings.ToLower(strings.TrimSpace(status))
	var allowedFrom []string
	switch status {
	case api.DMCAStatusUpheld:
		allowedFrom = []string{api.DMCAStatusOpen}
	case api.DMCAStatusRejected:
		allowedFrom = []string{api.DMCAStatusOpen}
	case api.DMCAStatusCounterNotice:
		allowedFrom = []string{api.DMCAStatusOpen, api.DMCAStatusUpheld}
	case api.DMCAStatusRestored:
		allowedFrom = []string{api.DMCAStatusUpheld, api.DMCAStatusCounterNotice}
	case api.DMCAStatusUpheldFinal:
		allowedFrom = []string{api.DMCAStatusCounterNotice}
	default:
		return api.DMCAClaim{}, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return api.DMCAClaim{}, err
	}
	now = s.nowMillis(now)
	col := ds.Collection(colDMCAClaims)
	var updated dmcaClaimDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("claimId", claimID), datastore.In("status", allowedFrom)),
		datastore.NewMutation().
			Set("status", status).
			Set("resolutionNote", strings.TrimSpace(resolutionNote)).
			Set("resolverId", strings.TrimSpace(resolverID)).
			Set("resolvedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		var exists dmcaClaimDoc
		if gErr := col.FindOne(ctx, datastore.Eq("claimId", claimID), datastore.FindOneOptions{}, &exists); errors.Is(gErr, datastore.ErrNotFound) {
			return api.DMCAClaim{}, api.ErrNotFound
		}
		return api.DMCAClaim{}, api.ErrInvalidState
	}
	if err != nil {
		return api.DMCAClaim{}, err
	}
	return toAPIDMCAClaim(updated), nil
}

func (s *StudioStore) ListAdminCollisionAlerts(ctx context.Context, status string, page, pageSize int) ([]api.CollisionAlert, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := datastore.All()
	if st := strings.ToLower(strings.TrimSpace(status)); st != "" && st != "all" {
		switch st {
		case api.AlertStatusOpen, api.AlertStatusAcknowledged, api.AlertStatusDismissed:
			filter = datastore.Eq("status", st)
		default:
			return nil, 0, api.ErrInvalidInput
		}
	}
	col := ds.Collection(colCollisionAlerts)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.CollisionAlert{}, 0, nil
	}
	var docs []collisionAlertDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("alertId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.CollisionAlert, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICollisionAlert(d))
	}
	return out, total, nil
}

func (s *StudioStore) UpdateCollisionAlertStatus(ctx context.Context, alertID, status string) (api.CollisionAlert, error) {
	alertID = strings.TrimSpace(alertID)
	status = strings.ToLower(strings.TrimSpace(status))
	switch status {
	case api.AlertStatusOpen, api.AlertStatusAcknowledged, api.AlertStatusDismissed:
	default:
		return api.CollisionAlert{}, api.ErrInvalidInput
	}
	if alertID == "" {
		return api.CollisionAlert{}, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return api.CollisionAlert{}, err
	}
	var updated collisionAlertDoc
	err = ds.Collection(colCollisionAlerts).FindOneAndUpdate(
		ctx,
		datastore.Eq("alertId", alertID),
		datastore.NewMutation().Set("status", status),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.CollisionAlert{}, api.ErrNotFound
	}
	if err != nil {
		return api.CollisionAlert{}, err
	}
	return toAPICollisionAlert(updated), nil
}
