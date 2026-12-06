package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (s *StudioStore) GetCopyrightDeclaration(ctx context.Context, workKind, workRef string) (api.CopyrightDeclaration, bool, error) {
	kind, ok := api.NormalizeDraftKind(workKind)
	ref := strings.TrimSpace(workRef)
	if !ok || ref == "" {
		return api.CopyrightDeclaration{}, false, api.ErrInvalidInput
	}
	db, err := s.database()
	if err != nil {
		return api.CopyrightDeclaration{}, false, err
	}
	var doc copyrightDeclDoc
	err = s.readCol(db, colCopyrightDeclarations).FindOne(ctx, bson.M{"workKind": kind, "workRef": ref}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return api.CopyrightDeclaration{}, err
	}
	col := s.primaryCol(db, colCopyrightDeclarations)
	var existing copyrightDeclDoc
	if err := col.FindOne(ctx, bson.M{"workKind": kind, "workRef": ref}).Decode(&existing); err == nil {
		if existing.AuthorAccountID != "" && existing.AuthorAccountID != authorID {
			return api.CopyrightDeclaration{}, api.ErrForbidden
		}
	} else if !errors.Is(err, mongo.ErrNoDocuments) {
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
		bson.M{"workKind": kind, "workRef": ref},
		bson.M{"$set": doc},
		options.UpdateOne().SetUpsert(true),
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
	db, err := s.database()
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
	err = s.primaryCol(db, colFingerprints).FindOneAndUpdate(
		ctx,
		bson.M{"workKind": kind, "workRef": ref},
		bson.M{
			"$set": bson.M{
				"authorAccountId": authorID,
				"keyframeHashes":  rec.KeyframeHashes,
				"audioSignature":  rec.AudioSignature,
				"updatedAt":       now,
			},
			"$setOnInsert": bson.M{
				"fingerprintId": fpID,
				"workKind":      kind,
				"workRef":       ref,
				"createdAt":     now,
			},
		},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&updated)
	if err != nil {
		return api.FingerprintRecord{}, err
	}
	return toAPIFingerprint(updated), nil
}

func (s *StudioStore) ListOtherFingerprints(ctx context.Context, excludeWorkKind, excludeWorkRef string, limit int) ([]api.FingerprintRecord, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	filter := bson.M{
		"$nor": bson.A{
			bson.M{"workKind": strings.ToLower(strings.TrimSpace(excludeWorkKind)), "workRef": strings.TrimSpace(excludeWorkRef)},
		},
	}
	cur, err := s.readCol(db, colFingerprints).Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "updatedAt", Value: -1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close failure after scanning fingerprints does not invalidate decoded records.
		_ = cur.Close(ctx)
	}()
	var docs []fingerprintDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.FingerprintRecord, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIFingerprint(d))
	}
	return out, nil
}

func (s *StudioStore) CreateCollisionAlert(ctx context.Context, alert api.CollisionAlert) (api.CollisionAlert, error) {
	db, err := s.database()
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
	if _, err := s.primaryCol(db, colCollisionAlerts).InsertOne(ctx, doc); err != nil {
		return api.CollisionAlert{}, err
	}
	return toAPICollisionAlert(doc), nil
}

func (s *StudioStore) ListCollisionAlerts(ctx context.Context, ownerAccountID string, page, pageSize int) ([]api.CollisionAlert, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := bson.M{"ownerAccountId": strings.TrimSpace(ownerAccountID)}
	col := s.primaryCol(db, colCollisionAlerts)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.CollisionAlert{}, 0, nil
	}
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "alertId", Value: -1}}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close failure after reading collision alerts does not affect decoded items.
		_ = cur.Close(ctx)
	}()
	var docs []collisionAlertDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	db, err := s.database()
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
	if _, err := s.primaryCol(db, colDMCAClaims).InsertOne(ctx, doc); err != nil {
		return api.DMCAClaim{}, err
	}
	return toAPIDMCAClaim(doc), nil
}

func (s *StudioStore) ListMyDMCAClaims(ctx context.Context, claimantAccountID string, page, pageSize int) ([]api.DMCAClaim, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := bson.M{"claimantAccountId": strings.TrimSpace(claimantAccountID)}
	col := s.primaryCol(db, colDMCAClaims)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.DMCAClaim{}, 0, nil
	}
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "claimId", Value: -1}}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close failure after listing user claims does not invalidate decoded items.
		_ = cur.Close(ctx)
	}()
	var docs []dmcaClaimDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.DMCAClaim, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIDMCAClaim(d))
	}
	return out, total, nil
}

func (s *StudioStore) ListAdminDMCAClaims(ctx context.Context, status string, page, pageSize int) ([]api.DMCAClaim, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := bson.M{}
	if st := strings.TrimSpace(status); st != "" && st != "all" {
		filter["status"] = st
	}
	col := s.primaryCol(db, colDMCAClaims)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.DMCAClaim{}, 0, nil
	}
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: 1}, {Key: "claimId", Value: 1}}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close failure after admin listing DMCA claims does not invalidate decoded rows.
		_ = cur.Close(ctx)
	}()
	var docs []dmcaClaimDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	switch status {
	case api.DMCAStatusUpheld, api.DMCAStatusRejected, api.DMCAStatusCounterNotice:
	default:
		return api.DMCAClaim{}, api.ErrInvalidInput
	}
	db, err := s.database()
	if err != nil {
		return api.DMCAClaim{}, err
	}
	now = s.nowMillis(now)
	col := s.primaryCol(db, colDMCAClaims)
	var updated dmcaClaimDoc
	err = col.FindOneAndUpdate(
		ctx,
		bson.M{"claimId": claimID, "status": api.DMCAStatusOpen},
		bson.M{"$set": bson.M{
			"status":         status,
			"resolutionNote": strings.TrimSpace(resolutionNote),
			"resolverId":     strings.TrimSpace(resolverID),
			"resolvedAt":     now,
		}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		var exists dmcaClaimDoc
		if gErr := col.FindOne(ctx, bson.M{"claimId": claimID}).Decode(&exists); errors.Is(gErr, mongo.ErrNoDocuments) {
			return api.DMCAClaim{}, api.ErrNotFound
		}
		return api.DMCAClaim{}, api.ErrInvalidState
	}
	if err != nil {
		return api.DMCAClaim{}, err
	}
	return toAPIDMCAClaim(updated), nil
}
