package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
)

func (s *StudioStore) CreateDraft(ctx context.Context, in api.SaveDraftInput) (api.Draft, error) {
	kind, ok := api.NormalizeDraftKind(in.Kind)
	if !ok || strings.TrimSpace(in.AuthorAccountID) == "" {
		return api.Draft{}, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return api.Draft{}, err
	}
	now := s.nowMillis(in.Now)
	draftID, err := s.newID(now)
	if err != nil {
		return api.Draft{}, err
	}
	verID, err := s.newID(now)
	if err != nil {
		return api.Draft{}, err
	}
	tags := sanitizeStringSlice(in.Tags)
	mediaKeys := sanitizeStringSlice(in.MediaKeys)
	vis := strings.TrimSpace(in.Visibility)
	if vis == "" {
		vis = "public"
	}
	doc := draftDoc{
		DraftID:         draftID,
		AuthorAccountID: strings.TrimSpace(in.AuthorAccountID),
		AuthorUID:       in.AuthorUID,
		Kind:            kind,
		Title:           strings.TrimSpace(in.Title),
		Summary:         strings.TrimSpace(in.Summary),
		Body:            in.Body,
		CoverAssetKey:   strings.TrimSpace(in.CoverAssetKey),
		Partition:       strings.TrimSpace(in.Partition),
		SubPartition:    strings.TrimSpace(in.SubPartition),
		Visibility:      vis,
		Tags:            tags,
		MediaKeys:       mediaKeys,
		Metadata:        in.Metadata,
		Status:          api.DraftStatusDraft,
		CurrentVersion:  1,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	ver := draftVersionDoc{
		VersionID:       verID,
		DraftID:         draftID,
		AuthorAccountID: doc.AuthorAccountID,
		VersionNumber:   1,
		Title:           doc.Title,
		Summary:         doc.Summary,
		Body:            doc.Body,
		CoverAssetKey:   doc.CoverAssetKey,
		Partition:       doc.Partition,
		SubPartition:    doc.SubPartition,
		Visibility:      doc.Visibility,
		Tags:            tags,
		MediaKeys:       mediaKeys,
		Metadata:        doc.Metadata,
		ChangeNote:      strings.TrimSpace(in.ChangeNote),
		CreatedAt:       now,
	}
	err = s.withTx(ctx, func(tx context.Context) error {
		if err := ds.Collection(colDrafts).InsertOne(tx, doc); err != nil {
			return err
		}
		return ds.Collection(colDraftVersions).InsertOne(tx, ver)
	})
	if err != nil {
		return api.Draft{}, err
	}
	return toAPIDraft(doc), nil
}

func (s *StudioStore) UpdateDraft(ctx context.Context, in api.SaveDraftInput) (api.Draft, error) {
	draftID := strings.TrimSpace(in.DraftID)
	authorID := strings.TrimSpace(in.AuthorAccountID)
	if draftID == "" || authorID == "" {
		return api.Draft{}, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return api.Draft{}, err
	}
	now := s.nowMillis(in.Now)
	verID, err := s.newID(now)
	if err != nil {
		return api.Draft{}, err
	}
	maxVersions := in.MaxVersions
	if maxVersions < 1 {
		maxVersions = 30
	}
	var updated draftDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := ds.Collection(colDrafts)
		var cur draftDoc
		if err := col.FindOne(tx, datastore.Eq("draftId", draftID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.AuthorAccountID != authorID {
			return api.ErrForbidden
		}
		kind := cur.Kind
		if strings.TrimSpace(in.Kind) != "" {
			normKind, ok := api.NormalizeDraftKind(in.Kind)
			if !ok {
				return api.ErrInvalidInput
			}
			kind = normKind
		}
		vis := strings.TrimSpace(in.Visibility)
		if vis == "" {
			vis = cur.Visibility
		}
		tags := sanitizeStringSlice(in.Tags)
		mediaKeys := sanitizeStringSlice(in.MediaKeys)
		nextVersion := cur.CurrentVersion + 1

		err := col.FindOneAndUpdate(
			tx,
			datastore.And(datastore.Eq("draftId", draftID), datastore.Eq("authorAccountId", authorID)),
			datastore.NewMutation().
				Set("kind", kind).
				Set("title", strings.TrimSpace(in.Title)).
				Set("summary", strings.TrimSpace(in.Summary)).
				Set("body", in.Body).
				Set("coverAssetKey", strings.TrimSpace(in.CoverAssetKey)).
				Set("partition", strings.TrimSpace(in.Partition)).
				Set("subPartition", strings.TrimSpace(in.SubPartition)).
				Set("visibility", vis).
				Set("tags", tags).
				Set("mediaKeys", mediaKeys).
				Set("metadata", in.Metadata).
				Set("currentVersion", nextVersion).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
		if err != nil {
			return err
		}

		verCol := ds.Collection(colDraftVersions)
		ver := draftVersionDoc{
			VersionID:       verID,
			DraftID:         draftID,
			AuthorAccountID: authorID,
			VersionNumber:   nextVersion,
			Title:           updated.Title,
			Summary:         updated.Summary,
			Body:            updated.Body,
			CoverAssetKey:   updated.CoverAssetKey,
			Partition:       updated.Partition,
			SubPartition:    updated.SubPartition,
			Visibility:      updated.Visibility,
			Tags:            tags,
			MediaKeys:       mediaKeys,
			Metadata:        updated.Metadata,
			ChangeNote:      strings.TrimSpace(in.ChangeNote),
			CreatedAt:       now,
		}
		if err := verCol.InsertOne(tx, ver); err != nil {
			return err
		}
		if nextVersion > maxVersions {
			cutoff := nextVersion - maxVersions
			if _, err := verCol.DeleteMany(tx, datastore.And(
				datastore.Eq("draftId", draftID),
				datastore.Lte("versionNumber", cutoff),
			)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return api.Draft{}, err
	}
	return toAPIDraft(updated), nil
}

func (s *StudioStore) GetDraft(ctx context.Context, draftID, authorAccountID string) (api.Draft, error) {
	ds, err := s.store()
	if err != nil {
		return api.Draft{}, err
	}
	var doc draftDoc
	err = ds.Collection(colDrafts).FindOne(ctx, datastore.Eq("draftId", strings.TrimSpace(draftID)), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Draft{}, api.ErrNotFound
	}
	if err != nil {
		return api.Draft{}, err
	}
	if doc.AuthorAccountID != strings.TrimSpace(authorAccountID) {
		return api.Draft{}, api.ErrForbidden
	}
	return toAPIDraft(doc), nil
}

func (s *StudioStore) ListDrafts(ctx context.Context, authorAccountID, kind, status string, page, pageSize int) ([]api.Draft, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	conds := []datastore.Filter{datastore.Eq("authorAccountId", strings.TrimSpace(authorAccountID))}
	if k, ok := api.NormalizeDraftKind(kind); ok {
		conds = append(conds, datastore.Eq("kind", k))
	}
	if st := strings.TrimSpace(status); st != "" && st != "all" {
		conds = append(conds, datastore.Eq("status", st))
	}
	filter := datastore.And(conds...)
	col := ds.Collection(colDrafts)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Draft{}, 0, nil
	}
	var docs []draftDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("updatedAt"), datastore.Desc("draftId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Draft, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIDraft(d))
	}
	return out, total, nil
}

func (s *StudioStore) DeleteDraft(ctx context.Context, draftID, authorAccountID string) error {
	draftID = strings.TrimSpace(draftID)
	authorAccountID = strings.TrimSpace(authorAccountID)
	ds, err := s.store()
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(tx context.Context) error {
		col := ds.Collection(colDrafts)
		var doc draftDoc
		if err := col.FindOne(tx, datastore.Eq("draftId", draftID), datastore.FindOneOptions{}, &doc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if doc.AuthorAccountID != authorAccountID {
			return api.ErrForbidden
		}
		if _, err := col.DeleteOne(tx, datastore.And(datastore.Eq("draftId", draftID), datastore.Eq("authorAccountId", authorAccountID))); err != nil {
			return err
		}
		_, err := ds.Collection(colDraftVersions).DeleteMany(tx, datastore.Eq("draftId", draftID))
		return err
	})
}

func (s *StudioStore) ListDraftVersions(ctx context.Context, draftID, authorAccountID string, page, pageSize int) ([]api.DraftVersion, int64, error) {
	if _, err := s.GetDraft(ctx, draftID, authorAccountID); err != nil {
		return nil, 0, err
	}
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	col := ds.Collection(colDraftVersions)
	filter := datastore.And(
		datastore.Eq("draftId", strings.TrimSpace(draftID)),
		datastore.Eq("authorAccountId", strings.TrimSpace(authorAccountID)),
	)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.DraftVersion{}, 0, nil
	}
	var docs []draftVersionDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("versionNumber")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.DraftVersion, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIDraftVersion(d))
	}
	return out, total, nil
}

func (s *StudioStore) RollbackDraft(ctx context.Context, draftID, authorAccountID string, targetVersion, maxVersions int, now int64) (api.Draft, error) {
	draftID = strings.TrimSpace(draftID)
	authorAccountID = strings.TrimSpace(authorAccountID)
	if draftID == "" || authorAccountID == "" || targetVersion < 1 {
		return api.Draft{}, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return api.Draft{}, err
	}
	now = s.nowMillis(now)
	verID, err := s.newID(now)
	if err != nil {
		return api.Draft{}, err
	}
	if maxVersions < 1 {
		maxVersions = 30
	}
	var updated draftDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := ds.Collection(colDrafts)
		verCol := ds.Collection(colDraftVersions)
		var cur draftDoc
		if err := col.FindOne(tx, datastore.Eq("draftId", draftID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.AuthorAccountID != authorAccountID {
			return api.ErrForbidden
		}
		var snap draftVersionDoc
		if err := verCol.FindOne(tx, datastore.And(datastore.Eq("draftId", draftID), datastore.Eq("versionNumber", targetVersion)), datastore.FindOneOptions{}, &snap); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		nextVersion := cur.CurrentVersion + 1
		if err := col.FindOneAndUpdate(
			tx,
			datastore.And(datastore.Eq("draftId", draftID), datastore.Eq("authorAccountId", authorAccountID)),
			datastore.NewMutation().
				Set("title", snap.Title).
				Set("summary", snap.Summary).
				Set("body", snap.Body).
				Set("coverAssetKey", snap.CoverAssetKey).
				Set("partition", snap.Partition).
				Set("subPartition", snap.SubPartition).
				Set("visibility", snap.Visibility).
				Set("tags", snap.Tags).
				Set("mediaKeys", snap.MediaKeys).
				Set("metadata", snap.Metadata).
				Set("currentVersion", nextVersion).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		); err != nil {
			return err
		}
		newSnap := draftVersionDoc{
			VersionID:           verID,
			DraftID:             draftID,
			AuthorAccountID:     authorAccountID,
			VersionNumber:       nextVersion,
			Title:               snap.Title,
			Summary:             snap.Summary,
			Body:                snap.Body,
			CoverAssetKey:       snap.CoverAssetKey,
			Partition:           snap.Partition,
			SubPartition:        snap.SubPartition,
			Visibility:          snap.Visibility,
			Tags:                snap.Tags,
			MediaKeys:           snap.MediaKeys,
			Metadata:            snap.Metadata,
			RestoredFromVersion: targetVersion,
			CreatedAt:           now,
		}
		if err := verCol.InsertOne(tx, newSnap); err != nil {
			return err
		}
		if nextVersion > maxVersions {
			cutoff := nextVersion - maxVersions
			if _, err := verCol.DeleteMany(tx, datastore.And(
				datastore.Eq("draftId", draftID),
				datastore.Lte("versionNumber", cutoff),
			)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return api.Draft{}, err
	}
	return toAPIDraft(updated), nil
}

func (s *StudioStore) MarkDraftPublished(ctx context.Context, draftID, authorAccountID string, now int64) error {
	draftID = strings.TrimSpace(draftID)
	if draftID == "" {
		return nil
	}
	ds, err := s.store()
	if err != nil {
		return err
	}
	_, err = ds.Collection(colDrafts).UpdateOne(
		ctx,
		datastore.And(datastore.Eq("draftId", draftID), datastore.Eq("authorAccountId", strings.TrimSpace(authorAccountID))),
		datastore.NewMutation().Set("status", api.DraftStatusPublished).Set("updatedAt", s.nowMillis(now)),
		false,
	)
	return err
}

func (s *StudioStore) CreateSchedule(ctx context.Context, in api.CreateScheduleInput) (api.Schedule, error) {
	kind, ok := api.NormalizeDraftKind(in.Kind)
	if !ok || strings.TrimSpace(in.AuthorAccountID) == "" {
		return api.Schedule{}, api.ErrInvalidInput
	}
	targetID := strings.TrimSpace(in.TargetID)
	draftID := strings.TrimSpace(in.DraftID)
	if targetID == "" && draftID == "" {
		return api.Schedule{}, api.ErrInvalidInput
	}
	now := s.nowMillis(in.Now)
	schedAt := TruncateToMinute(in.ScheduledAt)
	if schedAt <= 0 {
		return api.Schedule{}, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return api.Schedule{}, err
	}
	schedID, err := s.newID(now)
	if err != nil {
		return api.Schedule{}, err
	}
	doc := scheduleDoc{
		ScheduleID:      schedID,
		AuthorAccountID: strings.TrimSpace(in.AuthorAccountID),
		AuthorUID:       in.AuthorUID,
		Kind:            kind,
		TargetID:        targetID,
		DraftID:         draftID,
		Title:           strings.TrimSpace(in.Title),
		ScheduledAt:     schedAt,
		Status:          api.ScheduleStatusPending,
		Payload:         in.Payload,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	err = s.withTx(ctx, func(tx context.Context) error {
		if draftID != "" {
			var dr draftDoc
			if err := ds.Collection(colDrafts).FindOne(tx, datastore.Eq("draftId", draftID), datastore.FindOneOptions{}, &dr); err != nil {
				if errors.Is(err, datastore.ErrNotFound) {
					return api.ErrNotFound
				}
				return err
			}
			if dr.AuthorAccountID != doc.AuthorAccountID {
				return api.ErrForbidden
			}
			if doc.Title == "" {
				doc.Title = dr.Title
			}
			if _, err := ds.Collection(colDrafts).UpdateOne(
				tx,
				datastore.Eq("draftId", draftID),
				datastore.NewMutation().Set("status", api.DraftStatusScheduled).Set("updatedAt", now),
				false,
			); err != nil {
				return err
			}
		}
		return ds.Collection(colSchedules).InsertOne(tx, doc)
	})
	if err != nil {
		return api.Schedule{}, err
	}
	return toAPISchedule(doc), nil
}

func (s *StudioStore) ListSchedules(ctx context.Context, authorAccountID, status string, page, pageSize int) ([]api.Schedule, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	conds := []datastore.Filter{datastore.Eq("authorAccountId", strings.TrimSpace(authorAccountID))}
	if st := strings.TrimSpace(status); st != "" && st != "all" {
		conds = append(conds, datastore.Eq("status", st))
	}
	filter := datastore.And(conds...)
	col := ds.Collection(colSchedules)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Schedule{}, 0, nil
	}
	var docs []scheduleDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("scheduledAt"), datastore.Desc("scheduleId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Schedule, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPISchedule(d))
	}
	return out, total, nil
}

func (s *StudioStore) UpdateSchedule(ctx context.Context, in api.UpdateScheduleInput) (api.Schedule, error) {
	scheduleID := strings.TrimSpace(in.ScheduleID)
	authorID := strings.TrimSpace(in.AuthorAccountID)
	if scheduleID == "" || authorID == "" {
		return api.Schedule{}, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return api.Schedule{}, err
	}
	col := ds.Collection(colSchedules)
	var cur scheduleDoc
	if err := col.FindOne(ctx, datastore.Eq("scheduleId", scheduleID), datastore.FindOneOptions{}, &cur); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Schedule{}, api.ErrNotFound
		}
		return api.Schedule{}, err
	}
	if cur.AuthorAccountID != authorID {
		return api.Schedule{}, api.ErrForbidden
	}
	if cur.Status != api.ScheduleStatusPending {
		return api.Schedule{}, api.ErrInvalidState
	}
	mut := datastore.NewMutation().Set("updatedAt", s.nowMillis(in.Now))
	if in.ScheduledAt != nil {
		trunc := TruncateToMinute(*in.ScheduledAt)
		if trunc <= 0 {
			return api.Schedule{}, api.ErrInvalidInput
		}
		mut = mut.Set("scheduledAt", trunc)
	}
	if in.Title != nil {
		mut = mut.Set("title", strings.TrimSpace(*in.Title))
	}
	if in.HasPayload {
		mut = mut.Set("payload", in.Payload)
	}
	var updated scheduleDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("scheduleId", scheduleID),
			datastore.Eq("authorAccountId", authorID),
			datastore.Eq("status", api.ScheduleStatusPending),
		),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Schedule{}, api.ErrInvalidState
	}
	if err != nil {
		return api.Schedule{}, err
	}
	return toAPISchedule(updated), nil
}

func (s *StudioStore) DeleteSchedule(ctx context.Context, scheduleID, authorAccountID string, now int64) error {
	scheduleID = strings.TrimSpace(scheduleID)
	authorAccountID = strings.TrimSpace(authorAccountID)
	ds, err := s.store()
	if err != nil {
		return err
	}
	now = s.nowMillis(now)
	return s.withTx(ctx, func(tx context.Context) error {
		col := ds.Collection(colSchedules)
		var cur scheduleDoc
		if err := col.FindOne(tx, datastore.Eq("scheduleId", scheduleID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.AuthorAccountID != authorAccountID {
			return api.ErrForbidden
		}
		if cur.Status == api.ScheduleStatusPublished {
			return api.ErrInvalidState
		}
		if _, err := col.UpdateOne(
			tx,
			datastore.And(datastore.Eq("scheduleId", scheduleID), datastore.Eq("authorAccountId", authorAccountID)),
			datastore.NewMutation().Set("status", api.ScheduleStatusCanceled).Set("updatedAt", now),
			false,
		); err != nil {
			return err
		}
		if cur.DraftID != "" {
			_, _ = ds.Collection(colDrafts).UpdateOne(
				tx,
				datastore.And(datastore.Eq("draftId", cur.DraftID), datastore.Eq("status", api.DraftStatusScheduled)),
				datastore.NewMutation().Set("status", api.DraftStatusDraft).Set("updatedAt", now),
				false,
			)
		}
		return nil
	})
}

// ClaimDueSchedules atomically claims up to limit pending schedules whose scheduledAt <= now.
func (s *StudioStore) ClaimDueSchedules(ctx context.Context, now int64, limit int) ([]api.Schedule, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	now = s.nowMillis(now)
	if limit <= 0 {
		limit = 50
	}
	col := ds.Collection(colSchedules)
	claimed := make([]api.Schedule, 0, limit)
	for range limit {
		var doc scheduleDoc
		err := col.FindOneAndUpdate(
			ctx,
			datastore.And(
				datastore.Eq("status", api.ScheduleStatusPending),
				datastore.Lte("scheduledAt", now),
			),
			datastore.NewMutation().
				Set("status", api.ScheduleStatusRunning).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{
				Sort:        []datastore.SortField{datastore.Asc("scheduledAt"), datastore.Asc("scheduleId")},
				ReturnAfter: true,
			},
			&doc,
		)
		if errors.Is(err, datastore.ErrNotFound) {
			break
		}
		if err != nil {
			return claimed, err
		}
		claimed = append(claimed, toAPISchedule(doc))
	}
	return claimed, nil
}

func (s *StudioStore) CompleteSchedule(ctx context.Context, scheduleID, publishedID string, now int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	now = s.nowMillis(now)
	_, err = ds.Collection(colSchedules).UpdateOne(
		ctx,
		datastore.Eq("scheduleId", strings.TrimSpace(scheduleID)),
		datastore.NewMutation().
			Set("status", api.ScheduleStatusPublished).
			Set("publishedId", strings.TrimSpace(publishedID)).
			Set("publishedAt", now).
			Set("updatedAt", now).
			Unset("failureCode"),
		false,
	)
	return err
}

func (s *StudioStore) FailSchedule(ctx context.Context, scheduleID, failureCode string, now int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	_, err = ds.Collection(colSchedules).UpdateOne(
		ctx,
		datastore.Eq("scheduleId", strings.TrimSpace(scheduleID)),
		datastore.NewMutation().
			Set("status", api.ScheduleStatusFailed).
			Set("failureCode", strings.TrimSpace(failureCode)).
			Set("updatedAt", s.nowMillis(now)),
		false,
	)
	return err
}
