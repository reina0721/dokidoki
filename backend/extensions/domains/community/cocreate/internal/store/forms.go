package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
)

func (s *CocreateStore) CreateForm(ctx context.Context, in api.CreateFormInput) (api.Form, error) {
	ds, err := s.store()
	if err != nil {
		return api.Form{}, err
	}
	now := s.nowMillis(in.Now)
	formID, err := s.newUUID(now)
	if err != nil {
		return api.Form{}, err
	}
	onePerUser := in.OnePerUser || in.Kind == api.FormKindEventRegistration
	form := api.Form{
		FormID:          formID,
		OwnerAccountID:  in.OwnerAccountID,
		OwnerUID:        in.OwnerUID,
		Kind:            in.Kind,
		Title:           in.Title,
		Description:     in.Description,
		Questions:       in.Questions,
		MaxQuota:        in.MaxQuota,
		RegisteredCount: 0,
		SubmissionCount: 0,
		OnePerUser:      onePerUser,
		OpensAt:         in.OpensAt,
		ClosesAt:        in.ClosesAt,
		Status:          api.FormStatusOpen,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := ds.Collection(colForms).InsertOne(ctx, toFormDoc(form)); err != nil {
		return api.Form{}, err
	}
	return form, nil
}

func (s *CocreateStore) ListForms(ctx context.Context, q api.ListFormsQuery) ([]api.Form, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	var clauses []datastore.Filter
	if q.Kind != "" {
		clauses = append(clauses, datastore.Eq("kind", q.Kind))
	}
	if q.Status != "" {
		clauses = append(clauses, datastore.Eq("status", q.Status))
	}
	if q.OwnerUID > 0 {
		clauses = append(clauses, datastore.Eq("ownerUid", q.OwnerUID))
	}
	filter := datastore.And(clauses...)
	total, err := ds.Collection(colForms).Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize, 20, 100)
	var docs []formDoc
	if err := ds.Collection(colForms).Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("formId")},
			Skip:  int64((page - 1) * pageSize),
			Limit: int64(pageSize),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}
	out := make([]api.Form, len(docs))
	for i, d := range docs {
		out[i] = fromFormDoc(d)
	}
	return out, total, nil
}

func (s *CocreateStore) GetForm(ctx context.Context, formID string) (api.Form, error) {
	ds, err := s.store()
	if err != nil {
		return api.Form{}, err
	}
	var doc formDoc
	err = ds.Collection(colForms).FindOne(ctx, datastore.Eq("formId", formID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Form{}, api.ErrNotFound
	}
	if err != nil {
		return api.Form{}, err
	}
	return fromFormDoc(doc), nil
}

func (s *CocreateStore) BatchGetForms(ctx context.Context, formIDs []string) (map[string]api.Form, error) {
	out := make(map[string]api.Form, len(formIDs))
	if len(formIDs) == 0 {
		return out, nil
	}
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	var docs []formDoc
	if err := ds.Collection(colForms).Find(ctx, datastore.In("formId", formIDs), datastore.FindOptions{}, &docs); err != nil {
		return nil, err
	}
	for _, d := range docs {
		out[d.FormID] = fromFormDoc(d)
	}
	return out, nil
}

func (s *CocreateStore) PatchForm(ctx context.Context, in api.PatchFormInput) (api.Form, error) {
	ds, err := s.store()
	if err != nil {
		return api.Form{}, err
	}
	now := s.nowMillis(in.Now)
	var updated api.Form
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		var cur formDoc
		if fErr := ds.Collection(colForms).FindOne(txCtx, datastore.Eq("formId", in.FormID), datastore.FindOneOptions{}, &cur); fErr != nil {
			if errors.Is(fErr, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return fErr
		}
		if !in.IsAdmin && cur.OwnerAccountID != in.ActorAccountID {
			return api.ErrForbidden
		}
		mut := datastore.NewMutation().Set("updatedAt", now)
		if in.Title != nil {
			mut = mut.Set("title", *in.Title)
		}
		if in.Description != nil {
			mut = mut.Set("description", *in.Description)
		}
		if in.QuestionsSet {
			mut = mut.Set("questions", toFormQuestionDocs(in.Questions))
		}
		if in.MaxQuota != nil {
			if *in.MaxQuota < 0 || (*in.MaxQuota > 0 && *in.MaxQuota < cur.RegisteredCount) {
				return api.ErrInvalidInput
			}
			mut = mut.Set("maxQuota", *in.MaxQuota)
		}
		opensAt := cur.OpensAt
		closesAt := cur.ClosesAt
		if in.OpensAt != nil {
			opensAt = *in.OpensAt
			mut = mut.Set("opensAt", opensAt)
		}
		if in.ClosesAt != nil {
			closesAt = *in.ClosesAt
			mut = mut.Set("closesAt", closesAt)
		}
		if opensAt > 0 && closesAt > 0 && closesAt <= opensAt {
			return api.ErrInvalidInput
		}

		var after formDoc
		if updErr := ds.Collection(colForms).FindOneAndUpdate(
			txCtx,
			datastore.Eq("formId", in.FormID),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&after,
		); updErr != nil {
			return updErr
		}
		updated = fromFormDoc(after)
		return nil
	})
	if err != nil {
		return api.Form{}, err
	}
	return updated, nil
}

func (s *CocreateStore) CloseForm(ctx context.Context, formID, actorAccountID string, isAdmin bool, now int64) (api.Form, error) {
	ds, err := s.store()
	if err != nil {
		return api.Form{}, err
	}
	ts := s.nowMillis(now)
	var cur formDoc
	err = ds.Collection(colForms).FindOne(ctx, datastore.Eq("formId", formID), datastore.FindOneOptions{}, &cur)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Form{}, api.ErrNotFound
	}
	if err != nil {
		return api.Form{}, err
	}
	if !isAdmin && cur.OwnerAccountID != actorAccountID {
		return api.Form{}, api.ErrForbidden
	}
	if cur.Status == api.FormStatusClosed {
		return api.Form{}, api.ErrFormClosed
	}
	var after formDoc
	err = ds.Collection(colForms).FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("formId", formID), datastore.Eq("status", api.FormStatusOpen)),
		datastore.NewMutation().
			Set("status", api.FormStatusClosed).
			Set("closedAt", ts).
			Set("updatedAt", ts),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&after,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Form{}, api.ErrFormClosed
	}
	if err != nil {
		return api.Form{}, err
	}
	return fromFormDoc(after), nil
}

func (s *CocreateStore) SubmitForm(ctx context.Context, in api.SubmitFormInput) (api.Form, api.FormSubmission, error) {
	ds, err := s.store()
	if err != nil {
		return api.Form{}, api.FormSubmission{}, err
	}
	now := s.nowMillis(in.Now)
	subID, err := s.newUUID(now)
	if err != nil {
		return api.Form{}, api.FormSubmission{}, err
	}

	var updatedForm api.Form
	var savedSub api.FormSubmission

	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		var fDoc formDoc
		if fErr := ds.Collection(colForms).FindOne(txCtx, datastore.Eq("formId", in.FormID), datastore.FindOneOptions{}, &fDoc); fErr != nil {
			if errors.Is(fErr, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return fErr
		}
		if fDoc.Status != api.FormStatusOpen {
			return api.ErrFormClosed
		}
		if fDoc.OpensAt > 0 && now < fDoc.OpensAt {
			return api.ErrFormNotOpenYet
		}
		if fDoc.ClosesAt > 0 && now >= fDoc.ClosesAt {
			return api.ErrFormClosed
		}

		// Conditional atomic quota reservation inside the single transaction.
		clauses := []datastore.Filter{
			datastore.Eq("formId", in.FormID),
			datastore.Eq("status", api.FormStatusOpen),
		}
		if fDoc.MaxQuota > 0 {
			clauses = append(clauses, datastore.Or(
				datastore.Eq("maxQuota", int64(0)),
				datastore.FieldCmp("registeredCount", datastore.OpLt, "maxQuota"),
			))
		}
		var afterForm formDoc
		updErr := ds.Collection(colForms).FindOneAndUpdate(
			txCtx,
			datastore.And(clauses...),
			datastore.NewMutation().
				Inc("registeredCount", int64(1)).
				Inc("submissionCount", int64(1)).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&afterForm,
		)
		if updErr != nil {
			if errors.Is(updErr, datastore.ErrNotFound) {
				if fDoc.MaxQuota > 0 {
					return api.ErrQuotaExhausted
				}
				return api.ErrFormClosed
			}
			return updErr
		}

		enforceOne := fDoc.OnePerUser || fDoc.Kind == api.FormKindEventRegistration
		var fileKeys []string
		for _, q := range fDoc.Questions {
			if q.Type == api.QuestionTypeFile {
				if k, ok := in.Answers[q.QuestionID].(string); ok && k != "" {
					fileKeys = append(fileKeys, k)
				}
			}
		}

		subDoc := formSubmissionDoc{
			SubmissionID:      subID,
			FormID:            in.FormID,
			AccountID:         in.AccountID,
			UID:               in.UID,
			Status:            api.SubmissionStatusSubmitted,
			EnforceOnePerUser: enforceOne,
			Answers:           in.Answers,
			FileKeys:          fileKeys,
			CreatedAt:         now,
			UpdatedAt:         now,
		}
		if insErr := ds.Collection(colFormSubmissions).InsertOne(txCtx, subDoc); insErr != nil {
			if errors.Is(insErr, datastore.ErrDuplicateKey) {
				return api.ErrFormAlreadySubmitted
			}
			return insErr
		}

		updatedForm = fromFormDoc(afterForm)
		savedSub = fromFormSubmissionDoc(subDoc)
		return nil
	})
	if err != nil {
		return api.Form{}, api.FormSubmission{}, err
	}
	return updatedForm, savedSub, nil
}

func (s *CocreateStore) GetActiveFormSubmission(ctx context.Context, formID, accountID string) (api.FormSubmission, bool, error) {
	if accountID == "" {
		return api.FormSubmission{}, false, nil
	}
	ds, err := s.store()
	if err != nil {
		return api.FormSubmission{}, false, err
	}
	var doc formSubmissionDoc
	err = ds.Collection(colFormSubmissions).FindOne(
		ctx,
		datastore.And(
			datastore.Eq("formId", formID),
			datastore.Eq("accountId", accountID),
			datastore.Eq("status", api.SubmissionStatusSubmitted),
		),
		datastore.FindOneOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.FormSubmission{}, false, nil
	}
	if err != nil {
		return api.FormSubmission{}, false, err
	}
	return fromFormSubmissionDoc(doc), true, nil
}

func (s *CocreateStore) ListFormSubmissions(ctx context.Context, formID, status string, page, pageSize int) ([]api.FormSubmission, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	clauses := []datastore.Filter{datastore.Eq("formId", formID)}
	if status != "" {
		clauses = append(clauses, datastore.Eq("status", status))
	}
	filter := datastore.And(clauses...)
	total, err := ds.Collection(colFormSubmissions).Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	p, ps := normalizePage(page, pageSize, 20, 100)
	var docs []formSubmissionDoc
	if err := ds.Collection(colFormSubmissions).Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("submissionId")},
			Skip:  int64((p - 1) * ps),
			Limit: int64(ps),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}
	out := make([]api.FormSubmission, len(docs))
	for i, d := range docs {
		out[i] = fromFormSubmissionDoc(d)
	}
	return out, total, nil
}

func (s *CocreateStore) ListFormSubmissionsForExport(ctx context.Context, formID string, limit int) ([]api.FormSubmission, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	if limit < 1 {
		limit = 50000
	}
	var docs []formSubmissionDoc
	if err := ds.Collection(colFormSubmissions).Find(
		ctx,
		datastore.And(
			datastore.Eq("formId", formID),
			datastore.Eq("status", api.SubmissionStatusSubmitted),
		),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Asc("createdAt"), datastore.Asc("submissionId")},
			Limit: int64(limit),
		},
		&docs,
	); err != nil {
		return nil, err
	}
	out := make([]api.FormSubmission, len(docs))
	for i, d := range docs {
		out[i] = fromFormSubmissionDoc(d)
	}
	return out, nil
}

func (s *CocreateStore) CancelFormSubmission(ctx context.Context, formID, accountID string, now int64) (api.Form, api.FormSubmission, error) {
	ds, err := s.store()
	if err != nil {
		return api.Form{}, api.FormSubmission{}, err
	}
	ts := s.nowMillis(now)
	var updatedForm api.Form
	var canceledSub api.FormSubmission

	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		var fDoc formDoc
		if fErr := ds.Collection(colForms).FindOne(txCtx, datastore.Eq("formId", formID), datastore.FindOneOptions{}, &fDoc); fErr != nil {
			if errors.Is(fErr, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return fErr
		}
		if fDoc.Status != api.FormStatusOpen || (fDoc.ClosesAt > 0 && ts >= fDoc.ClosesAt) {
			return api.ErrFormClosed
		}

		var subDoc formSubmissionDoc
		subErr := ds.Collection(colFormSubmissions).FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("formId", formID),
				datastore.Eq("accountId", accountID),
				datastore.Eq("status", api.SubmissionStatusSubmitted),
			),
			datastore.NewMutation().
				Set("status", api.SubmissionStatusCanceled).
				Set("canceledAt", ts).
				Set("updatedAt", ts),
			datastore.FindOneAndUpdateOptions{
				Sort:        []datastore.SortField{datastore.Desc("createdAt")},
				ReturnAfter: true,
			},
			&subDoc,
		)
		if subErr != nil {
			if errors.Is(subErr, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return subErr
		}

		var afterForm formDoc
		updErr := ds.Collection(colForms).FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("formId", formID),
				datastore.Gt("registeredCount", int64(0)),
			),
			datastore.NewMutation().
				Inc("registeredCount", int64(-1)).
				Set("updatedAt", ts),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&afterForm,
		)
		if updErr != nil {
			if errors.Is(updErr, datastore.ErrNotFound) {
				afterForm = fDoc
			} else {
				return updErr
			}
		}
		updatedForm = fromFormDoc(afterForm)
		canceledSub = fromFormSubmissionDoc(subDoc)
		return nil
	})
	if err != nil {
		return api.Form{}, api.FormSubmission{}, err
	}
	return updatedForm, canceledSub, nil
}

func (s *CocreateStore) CreateFormExport(ctx context.Context, formID, ownerAccountID string, now int64) (api.FormExport, error) {
	ds, err := s.store()
	if err != nil {
		return api.FormExport{}, err
	}
	ts := s.nowMillis(now)
	exportID, err := s.newUUID(ts)
	if err != nil {
		return api.FormExport{}, err
	}
	doc := formExportDoc{
		ExportID:       exportID,
		FormID:         formID,
		OwnerAccountID: ownerAccountID,
		Status:         api.ExportStatusPending,
		CreatedAt:      ts,
		UpdatedAt:      ts,
	}
	if err := ds.Collection(colFormExports).InsertOne(ctx, doc); err != nil {
		return api.FormExport{}, err
	}
	return fromFormExportDoc(doc), nil
}

func (s *CocreateStore) SetFormExportJob(ctx context.Context, exportID, jobID string, now int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	_, err = ds.Collection(colFormExports).UpdateOne(
		ctx,
		datastore.Eq("exportId", exportID),
		datastore.NewMutation().Set("jobId", jobID).Set("updatedAt", ts),
		false,
	)
	return err
}

func (s *CocreateStore) GetFormExport(ctx context.Context, formID, exportID, ownerAccountID string) (api.FormExport, error) {
	ds, err := s.store()
	if err != nil {
		return api.FormExport{}, err
	}
	var doc formExportDoc
	err = ds.Collection(colFormExports).FindOne(
		ctx,
		datastore.And(
			datastore.Eq("formId", formID),
			datastore.Eq("exportId", exportID),
			datastore.Eq("ownerAccountId", ownerAccountID),
		),
		datastore.FindOneOptions{},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.FormExport{}, api.ErrNotFound
	}
	if err != nil {
		return api.FormExport{}, err
	}
	return fromFormExportDoc(doc), nil
}

func (s *CocreateStore) GetFormExportByID(ctx context.Context, exportID string) (api.FormExport, error) {
	ds, err := s.store()
	if err != nil {
		return api.FormExport{}, err
	}
	var doc formExportDoc
	err = ds.Collection(colFormExports).FindOne(ctx, datastore.Eq("exportId", exportID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.FormExport{}, api.ErrNotFound
	}
	if err != nil {
		return api.FormExport{}, err
	}
	return fromFormExportDoc(doc), nil
}

func (s *CocreateStore) MarkFormExportRunning(ctx context.Context, exportID string, now int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	_, err = ds.Collection(colFormExports).UpdateOne(
		ctx,
		datastore.Eq("exportId", exportID),
		datastore.NewMutation().Set("status", api.ExportStatusRunning).Set("updatedAt", ts),
		false,
	)
	return err
}

func (s *CocreateStore) CompleteFormExport(ctx context.Context, exportID, objectKey, contentType string, rowCount, sizeBytes, now int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	_, err = ds.Collection(colFormExports).UpdateOne(
		ctx,
		datastore.Eq("exportId", exportID),
		datastore.NewMutation().
			Set("status", api.ExportStatusCompleted).
			Set("objectKey", objectKey).
			Set("contentType", contentType).
			Set("rowCount", rowCount).
			Set("sizeBytes", sizeBytes).
			Set("errorReason", "").
			Set("updatedAt", ts).
			Set("completedAt", ts),
		false,
	)
	return err
}

func (s *CocreateStore) FailFormExport(ctx context.Context, exportID, reason string, now int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	_, err = ds.Collection(colFormExports).UpdateOne(
		ctx,
		datastore.Eq("exportId", exportID),
		datastore.NewMutation().
			Set("status", api.ExportStatusFailed).
			Set("errorReason", reason).
			Set("updatedAt", ts),
		false,
	)
	return err
}
